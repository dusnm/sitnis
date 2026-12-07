package httpclient

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	defaultCacheTTL         = 10 * time.Minute
	defaultCacheNegativeTTL = time.Minute
	defaultCacheStaleTTL    = time.Hour
	defaultCacheMaxEntries  = 1024
	defaultCacheMaxBytes    = 32 << 20 // 32 MiB

	// keySeparator can't appear in a header name, so different header
	// sets can't produce the same key material.
	keySeparator = "\x00"

	cacheHit      = "hit"
	cacheMiss     = "miss"
	cacheStale    = "stale"
	cacheNegative = "negative-hit"
)

type (
	// CacheConfig holds the cache's lifetimes and size limits;
	// DefaultCacheConfig gives sane values.
	CacheConfig struct {
		// TTL is how long a successful response is served from the cache.
		TTL time.Duration
		// NegativeTTL is how long a 404 or 410 is remembered, so a wrong
		// ID doesn't call the third party on every request.
		NegativeTTL time.Duration
		// StaleTTL is how long after its TTL a successful response may
		// still be served while the third party is unavailable.
		StaleTTL time.Duration
		// MaxEntries caps the number of cached responses.
		MaxEntries int
		// MaxBytes caps the total size of cached response bodies.
		MaxBytes int
	}

	// Cached decorates a Client with an in-process cache of GET
	// responses. Other methods pass straight through.
	//
	// Responses are kept as raw JSON and decoded into each caller's own
	// value, so callers never share (and can't mutate) cached data.
	// Concurrent misses for the same request share one call to the third
	// party. When the third party is unavailable, an expired response is
	// served for up to StaleTTL. The least recently used entries are
	// evicted first once MaxEntries or MaxBytes is reached.
	Cached struct {
		next   Client
		cfg    CacheConfig
		logger *slog.Logger
		now    func() time.Time
		group  singleflight.Group

		mu      sync.Mutex
		entries map[string]*list.Element
		lru     *list.List // front is the most recently used
		bytes   int
	}

	cacheEntry struct {
		key string
		// body is the response; nil for a remembered 404 or 410.
		body json.RawMessage
		// notFound is the remembered 404 or 410.
		notFound   *StatusError
		expires    time.Time
		staleUntil time.Time
	}

	// fetchResult is what one shared call to the third party yields.
	fetchResult struct {
		body  json.RawMessage
		state string
	}
)

var _ Client = (*Cached)(nil)

// DefaultCacheConfig returns lifetimes suited to slowly changing
// third-party data such as reviews.
func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		TTL:         defaultCacheTTL,
		NegativeTTL: defaultCacheNegativeTTL,
		StaleTTL:    defaultCacheStaleTTL,
		MaxEntries:  defaultCacheMaxEntries,
		MaxBytes:    defaultCacheMaxBytes,
	}
}

// NewCached wraps next with a cache.
func NewCached(next Client, cfg CacheConfig, logger *slog.Logger) *Cached {
	return &Cached{
		next:    next,
		cfg:     cfg,
		logger:  logger.With("component", "httpcache"),
		now:     time.Now,
		entries: make(map[string]*list.Element),
		lru:     list.New(),
	}
}

// Close releases the wrapped client's resources.
func (c *Cached) Close() {
	c.next.Close()
}

// GetJSON is DoJSON with a GET request, so it's cached too.
func (c *Cached) GetJSON(ctx context.Context, url string, header http.Header, out any) error {
	return c.DoJSON(ctx, Request{Method: http.MethodGet, URL: url, Header: header}, out)
}

// DoJSON answers GET requests from the cache when it can and passes
// every other method to the wrapped client.
//
// A miss is fetched without the caller's cancellation, since other
// callers may be waiting on the same fetch; the wrapped client's own
// timeouts bound it. The caller still returns as soon as its ctx is done.
func (c *Cached) DoJSON(ctx context.Context, req Request, out any) error {
	if req.Method != http.MethodGet {
		return c.next.DoJSON(ctx, req, out)
	}

	key := cacheKey(req)
	if body, err, ok := c.lookup(key); ok {
		state := cacheHit
		if err != nil {
			state = cacheNegative
		}

		c.log(ctx, req, state)

		if err != nil {
			return err
		}

		return decode(body, out)
	}

	shared := context.WithoutCancel(ctx)
	results := c.group.DoChan(key, func() (any, error) {
		return c.fetch(shared, key, req)
	})

	select {
	case <-ctx.Done():
		return ctx.Err()
	case r := <-results:
		if r.Err != nil {
			c.log(ctx, req, cacheMiss)
			return r.Err
		}

		result := r.Val.(fetchResult)
		c.log(ctx, req, result.state)

		return decode(result.body, out)
	}
}

// Forget drops the cached response to a GET of url with header, if any,
// so the next request asks the third party again: for an answer that
// isn't final yet, such as a receipt whose items haven't arrived.
func (c *Cached) Forget(url string, header http.Header) {
	key := cacheKey(Request{Method: http.MethodGet, URL: url, Header: header})

	c.mu.Lock()
	defer c.mu.Unlock()

	if element, ok := c.entries[key]; ok {
		c.remove(element)
	}
}

// fetch calls the third party and records the outcome.
func (c *Cached) fetch(ctx context.Context, key string, req Request) (fetchResult, error) {
	var body json.RawMessage
	err := c.next.DoJSON(ctx, req, &body)
	if err == nil {
		c.store(key, body, nil)
		return fetchResult{body: body, state: cacheMiss}, nil
	}

	var statusErr *StatusError
	isStatus := errors.As(err, &statusErr)

	if isStatus && (statusErr.StatusCode == http.StatusNotFound || statusErr.StatusCode == http.StatusGone) {
		c.store(key, nil, statusErr)
		return fetchResult{}, err
	}

	if errors.Is(err, ErrUnavailable) || (isStatus && statusErr.StatusCode >= http.StatusInternalServerError) {
		if stale, ok := c.lookupStale(key); ok {
			return fetchResult{body: stale, state: cacheStale}, nil
		}
	}

	return fetchResult{}, err
}

// lookup returns a fresh entry: its body, or its remembered 404 or 410.
func (c *Cached) lookup(key string) (json.RawMessage, error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	element, ok := c.entries[key]
	if !ok {
		return nil, nil, false
	}

	entry := element.Value.(*cacheEntry)
	now := c.now()
	if now.After(entry.staleUntil) {
		c.remove(element)
		return nil, nil, false
	}

	if now.After(entry.expires) {
		return nil, nil, false
	}

	c.lru.MoveToFront(element)
	if entry.notFound != nil {
		return nil, entry.notFound, true
	}

	return entry.body, nil, true
}

// lookupStale returns an expired successful response that may still be
// served because the third party is unavailable.
func (c *Cached) lookupStale(key string) (json.RawMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	element, ok := c.entries[key]
	if !ok {
		return nil, false
	}

	entry := element.Value.(*cacheEntry)
	if entry.body == nil || c.now().After(entry.staleUntil) {
		return nil, false
	}

	return entry.body, true
}

func (c *Cached) store(key string, body json.RawMessage, notFound *StatusError) {
	size := len(key) + len(body)
	if size > c.cfg.MaxBytes {
		return
	}

	now := c.now()
	entry := &cacheEntry{
		key:        key,
		body:       body,
		notFound:   notFound,
		expires:    now.Add(c.cfg.TTL),
		staleUntil: now.Add(c.cfg.TTL + c.cfg.StaleTTL),
	}

	if notFound != nil {
		entry.expires = now.Add(c.cfg.NegativeTTL)
		entry.staleUntil = entry.expires
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if old, ok := c.entries[key]; ok {
		c.remove(old)
	}

	c.entries[key] = c.lru.PushFront(entry)
	c.bytes += size

	for c.lru.Len() > c.cfg.MaxEntries || c.bytes > c.cfg.MaxBytes {
		c.remove(c.lru.Back())
	}
}

// remove deletes an entry; the caller holds mu.
func (c *Cached) remove(element *list.Element) {
	entry := c.lru.Remove(element).(*cacheEntry)
	delete(c.entries, entry.key)
	c.bytes -= len(entry.key) + len(entry.body)
}

// log records the cache's answer without the query string or headers,
// which may carry credentials.
func (c *Cached) log(ctx context.Context, req Request, state string) {
	logAttrs := []slog.Attr{slog.String("cache", state)}

	if u, err := url.Parse(req.URL); err == nil {
		logAttrs = append(logAttrs, slog.String("host", u.Host))
		logAttrs = append(logAttrs, slog.String("path", u.Path))
	}

	c.logger.LogAttrs(ctx, slog.LevelDebug, "third-party cache", logAttrs...)
}

// cacheKey identifies a request by its URL and headers, since different
// credentials may see different data. It's hashed so credentials aren't
// kept in the cache's keys.
func cacheKey(req Request) string {
	hash := sha256.New()
	hash.Write([]byte(req.URL))

	// Names are used as stored: Header.Values would miss a name that
	// was set without canonicalizing it.
	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		hash.Write([]byte(keySeparator + name))
		for _, value := range req.Header[name] {
			hash.Write([]byte(keySeparator + value))
		}
	}

	return hex.EncodeToString(hash.Sum(nil))
}

func decode(body json.RawMessage, out any) error {
	if out == nil {
		return nil
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decoding the third-party response: %w", err)
	}

	return nil
}
