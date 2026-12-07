package httpclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	defaultDialTimeout           = 3 * time.Second
	defaultKeepAlive             = 30 * time.Second
	defaultTLSHandshakeTimeout   = 5 * time.Second
	defaultResponseHeaderTimeout = 10 * time.Second
	defaultRequestTimeout        = 15 * time.Second
	defaultIdleConnTimeout       = 90 * time.Second
	defaultMaxIdleConnsPerHost   = 10
	defaultMaxResponseBytes      = 1 << 20 // 1 MiB
	defaultMaxRetries            = 2
	defaultRetryBaseDelay        = 200 * time.Millisecond
	defaultUserAgent             = "sitnis"

	// maxErrorBodyBytes is how much of a non-2xx response body is kept
	// in a StatusError, enough for a provider's error message.
	maxErrorBodyBytes = 512

	// maxRetryAfter caps a third party's Retry-After, so a wrong or
	// hostile value can't stall callers for days.
	maxRetryAfter = time.Hour
	// maxInlineRetryAfter is the longest Retry-After DoJSON waits out
	// itself; a longer one is returned to the caller to schedule.
	maxInlineRetryAfter = 2 * time.Second

	mediaTypeJSON    = "application/json"
	jsonSuffix       = "+json"
	headerAccept     = "Accept"
	headerContent    = "Content-Type"
	headerUserAgent  = "User-Agent"
	headerRetryAfter = "Retry-After"
)

var (
	// ErrUnavailable means the third party couldn't be reached or didn't
	// answer in time. The underlying cause is wrapped too, so
	// errors.Is(err, context.DeadlineExceeded) still works.
	ErrUnavailable = errors.New("third-party service unavailable")

	// ErrResponseTooLarge means a successful response's body exceeded
	// Config.MaxResponseBytes.
	ErrResponseTooLarge = errors.New("third-party response too large")

	// ErrUnexpectedContentType means a successful response wasn't JSON.
	ErrUnexpectedContentType = errors.New("third-party response is not JSON")
)

type (
	// Config holds the client's limits; DefaultConfig gives sane values.
	Config struct {
		// DialTimeout limits establishing the TCP connection.
		DialTimeout time.Duration
		// KeepAlive is the TCP keep-alive period.
		KeepAlive time.Duration
		// TLSHandshakeTimeout limits the TLS handshake.
		TLSHandshakeTimeout time.Duration
		// ResponseHeaderTimeout limits waiting for the response headers
		// once the request has been written.
		ResponseHeaderTimeout time.Duration
		// RequestTimeout caps one attempt from dialing to the end of the
		// body. A shorter deadline on the caller's context wins.
		RequestTimeout time.Duration
		// IdleConnTimeout is how long an idle keep-alive connection is kept.
		IdleConnTimeout time.Duration
		// MaxIdleConnsPerHost is how many idle connections are kept per host.
		MaxIdleConnsPerHost int
		// MaxResponseBytes caps a successful response's body.
		MaxResponseBytes int64
		// MaxRetries is how many times an idempotent request is retried.
		MaxRetries int
		// RetryBaseDelay is the wait before the first retry; it doubles
		// with each further retry.
		RetryBaseDelay time.Duration
		// UserAgent is sent with every request.
		UserAgent string
	}

	// Request describes one call. A non-nil Body is sent as JSON.
	Request struct {
		Method string
		URL    string
		Header http.Header
		Body   any
		// DecodeStatuses are non-2xx statuses whose JSON body is a normal
		// answer to decode into out, e.g. a payment provider's 402 for a
		// declined charge. Other non-2xx statuses give a StatusError.
		DecodeStatuses []int
	}

	// StatusError is returned when the third party answers with a
	// non-2xx status (redirects included, as they're never followed).
	StatusError struct {
		StatusCode int
		// Body is the start of the response body, at most
		// maxErrorBodyBytes long.
		Body string
		// RetryAfter is the response's Retry-After (seconds or a date),
		// capped at an hour; zero when absent or unreadable.
		RetryAfter time.Duration
	}

	Service struct {
		client *http.Client
		cfg    Config
		logger *slog.Logger
	}
)

func (e *StatusError) Error() string {
	return fmt.Sprintf("third-party responded %d %s", e.StatusCode, http.StatusText(e.StatusCode))
}

// DefaultConfig returns limits suited to calling third-party APIs.
func DefaultConfig() Config {
	return Config{
		DialTimeout:           defaultDialTimeout,
		KeepAlive:             defaultKeepAlive,
		TLSHandshakeTimeout:   defaultTLSHandshakeTimeout,
		ResponseHeaderTimeout: defaultResponseHeaderTimeout,
		RequestTimeout:        defaultRequestTimeout,
		IdleConnTimeout:       defaultIdleConnTimeout,
		MaxIdleConnsPerHost:   defaultMaxIdleConnsPerHost,
		MaxResponseBytes:      defaultMaxResponseBytes,
		MaxRetries:            defaultMaxRetries,
		RetryBaseDelay:        defaultRetryBaseDelay,
		UserAgent:             defaultUserAgent,
	}
}

func New(cfg Config, logger *slog.Logger) *Service {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{
		Timeout:   cfg.DialTimeout,
		KeepAlive: cfg.KeepAlive,
	}).DialContext
	transport.TLSHandshakeTimeout = cfg.TLSHandshakeTimeout
	transport.ResponseHeaderTimeout = cfg.ResponseHeaderTimeout
	transport.IdleConnTimeout = cfg.IdleConnTimeout
	transport.MaxIdleConnsPerHost = cfg.MaxIdleConnsPerHost
	transport.ForceAttemptHTTP2 = true
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}

	return &Service{
		client: &http.Client{
			Transport: transport,
			Timeout:   cfg.RequestTimeout,
			// Redirects are never followed: a provider API has no reason
			// to redirect, and Go would forward custom auth headers (such
			// as an apikey header) to wherever it points.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		cfg:    cfg,
		logger: logger.With("component", "httpclient"),
	}
}

// Close releases idle keep-alive connections.
func (s *Service) Close() {
	s.client.CloseIdleConnections()
}

// GetJSON fetches url and decodes its JSON body into out.
func (s *Service) GetJSON(ctx context.Context, url string, header http.Header, out any) error {
	return s.DoJSON(ctx, Request{Method: http.MethodGet, URL: url, Header: header}, out)
}

// DoJSON sends req and decodes a successful JSON response into out,
// which may be nil to discard the body. Unknown fields are allowed, as
// providers add fields over time.
//
// Errors are ErrUnavailable (wrapping the cause), *StatusError,
// ErrResponseTooLarge or ErrUnexpectedContentType, or a plain error for
// a request that couldn't be built or a body that couldn't be decoded.
func (s *Service) DoJSON(ctx context.Context, req Request, out any) error {
	var payload []byte
	if req.Body != nil {
		var err error
		if payload, err = json.Marshal(req.Body); err != nil {
			return fmt.Errorf("encoding the request body: %w", err)
		}
	}

	attempts := 1
	if isIdempotent(req.Method) {
		attempts += s.cfg.MaxRetries
	}

	var err error
	for attempt := range attempts {
		if attempt > 0 {
			// A Retry-After longer than a short wait is the caller's to
			// schedule; a shorter one replaces a shorter backoff.
			wait, _ := RetryAfter(err)
			if wait > maxInlineRetryAfter {
				return err
			}

			if waitErr := s.backoff(ctx, attempt, wait); waitErr != nil {
				return errors.Join(err, waitErr)
			}
		}

		var retry bool
		retry, err = s.attempt(ctx, req, payload, attempt, out)
		if !retry {
			return err
		}
	}

	return err
}

// attempt sends req once and reports whether a failure may be retried.
func (s *Service) attempt(ctx context.Context, req Request, payload []byte, attempt int, out any) (bool, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return false, fmt.Errorf("building the request: %w", err)
	}

	maps.Copy(httpReq.Header, req.Header)

	httpReq.Header.Set(headerAccept, mediaTypeJSON)
	httpReq.Header.Set(headerUserAgent, s.cfg.UserAgent)
	if payload != nil {
		httpReq.Header.Set(headerContent, mediaTypeJSON)
	}

	start := time.Now()
	resp, err := s.client.Do(httpReq)

	logAttrs := []slog.Attr{
		slog.String("method", httpReq.Method),
		slog.String("host", httpReq.URL.Host),
		slog.String("path", httpReq.URL.Path),
		slog.Int("attempt", attempt+1),
		slog.Duration("duration", time.Since(start)),
	}

	if err != nil {
		logAttrs = append(logAttrs, slog.String("error", "unreachable"))
		s.logger.LogAttrs(ctx, slog.LevelDebug, "third-party request", logAttrs...)
		// A cancelled caller won't benefit from another try.
		return ctx.Err() == nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	logAttrs = append(logAttrs, slog.Int("status", resp.StatusCode))
	s.logger.LogAttrs(ctx, slog.LevelDebug, "third-party request", logAttrs...)

	defer func() {
		// Drain a bounded amount so the connection can be reused.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, s.cfg.MaxResponseBytes))
		_ = resp.Body.Close()
	}()

	expected := slices.Contains(req.DecodeStatuses, resp.StatusCode)
	if !expected && (resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices) {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))

		return isRetryableStatus(resp.StatusCode), &StatusError{
			StatusCode: resp.StatusCode,
			Body:       string(snippet),
			RetryAfter: parseRetryAfter(resp.Header.Get(headerRetryAfter), time.Now()),
		}
	}

	if out == nil {
		return false, nil
	}

	if !isJSON(resp.Header.Get(headerContent)) {
		return false, ErrUnexpectedContentType
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, s.cfg.MaxResponseBytes+1))
	if err != nil {
		return ctx.Err() == nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	if int64(len(data)) > s.cfg.MaxResponseBytes {
		return false, ErrResponseTooLarge
	}

	if err = json.Unmarshal(data, out); err != nil {
		return false, fmt.Errorf("decoding the third-party response: %w", err)
	}

	return false, nil
}

// backoff waits before retry number attempt (1-based), doubling the
// delay each time, or at least atLeast (a Retry-After), and gives up as
// soon as ctx is done.
func (s *Service) backoff(ctx context.Context, attempt int, atLeast time.Duration) error {
	timer := time.NewTimer(max(s.cfg.RetryBaseDelay<<(attempt-1), atLeast))
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// RetryAfter reports how long a third party asked to wait before the
// next request: err's Retry-After. ok is true for any 429 Too Many
// Requests, which asks for a pause even without a Retry-After (wait is
// then zero), and for another status that sent a Retry-After.
func RetryAfter(err error) (wait time.Duration, ok bool) {
	var status *StatusError
	if !errors.As(err, &status) {
		return 0, false
	}

	return status.RetryAfter, status.RetryAfter > 0 || status.StatusCode == http.StatusTooManyRequests
}

// parseRetryAfter reads a Retry-After value, delay-seconds or an HTTP
// date, as a wait from now, capped at maxRetryAfter; zero when it's
// absent, unreadable or past.
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}

	var wait time.Duration
	if secs, err := strconv.ParseInt(value, 10, 64); err == nil {
		if secs <= 0 {
			return 0
		}

		wait = time.Duration(min(secs, int64(maxRetryAfter/time.Second))) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}

	return min(max(wait, 0), maxRetryAfter)
}

// isIdempotent reports whether repeating the method is safe. POST and
// PATCH (e.g. charging a card) are never retried.
func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

// isRetryableStatus reports whether a status means a gateway or the
// service is temporarily unable to answer. 500 means the request
// itself broke something, and 4xx won't change on a retry.
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// isJSON accepts application/json and structured +json types such as
// application/problem+json.
func isJSON(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	return mediaType == mediaTypeJSON || strings.HasSuffix(mediaType, jsonSuffix)
}
