package logfile

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// RequestMessage is the message of sienna's request log records.
const RequestMessage = "http request"

// Query selects records.
type Query struct {
	// Name is the log to read (App when empty).
	Name string
	// Level is the least level shown.
	Level slog.Level
	// Text, when set, must appear (case ignored) in the record's line.
	Text string
	// Requests includes the request log (RequestMessage), which is most
	// of the log; it is left out otherwise.
	Requests bool
	// Before, when set, selects records strictly older: the last record
	// of the previous page, for the next.
	Before time.Time
	// Limit is how many records at most; 1 to MaxLimit.
	Limit int
	// Match, when set, must also accept the record (e.g. the audit log's
	// action and outcome).
	Match func(Record) bool
}

// MaxLimit caps a page.
const MaxLimit = 200

// Record is one log record.
type Record struct {
	Time    time.Time
	Level   string
	Message string
	// Attrs are the record's other fields, with secrets blanked.
	Attrs map[string]any
}

// Page is a page of records, newest first.
type Page struct {
	Records []Record
	// More is true when older records may match.
	More bool
}

// Read returns the records in dir matching q, newest first. A directory
// without logs gives an empty page.
func Read(dir string, q Query) (Page, error) {
	q.Limit = min(max(q.Limit, 1), MaxLimit)
	text := strings.ToLower(q.Text)

	names, err := files(dir, nameOr(q.Name))
	if err != nil {
		return Page{}, err
	}

	var page Page
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue // rotated away meanwhile
			}

			return Page{}, err
		}

		// Newest last in a file: walk its lines backwards.
		for end := len(data); end > 0; {
			start := bytes.LastIndexByte(data[:end], '\n')
			line := data[start+1 : end]
			end = max(start, 0)
			if start < 0 {
				end = 0
			}

			r, ok := parse(line)
			if !ok || !q.Before.IsZero() && !r.Time.Before(q.Before) || !matches(r, line, q, text) {
				continue
			}

			if len(page.Records) == q.Limit {
				page.More = true
				return page, nil
			}

			page.Records = append(page.Records, r)
		}
	}

	return page, nil
}

func matches(r Record, line []byte, q Query, text string) bool {
	if !q.Requests && r.Message == RequestMessage {
		return false
	}

	var level slog.Level
	if level.UnmarshalText([]byte(r.Level)) == nil && level < q.Level {
		return false
	}

	if text != "" && !strings.Contains(strings.ToLower(string(line)), text) {
		return false
	}

	return q.Match == nil || q.Match(r)
}

// parse reads a JSONHandler record; false for a line that isn't one.
func parse(line []byte) (Record, bool) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] != '{' {
		return Record{}, false
	}

	var m map[string]any
	if json.Unmarshal(line, &m) != nil {
		return Record{}, false
	}

	r := Record{Attrs: map[string]any{}}
	if s, ok := m[slog.TimeKey].(string); ok {
		r.Time, _ = time.Parse(time.RFC3339Nano, s)
	}

	r.Level, _ = m[slog.LevelKey].(string)
	r.Message, _ = m[slog.MessageKey].(string)
	if r.Time.IsZero() {
		return Record{}, false
	}

	for k, v := range m {
		switch k {
		case slog.TimeKey, slog.LevelKey, slog.MessageKey:
		default:
			r.Attrs[k] = redact(k, v)
		}
	}

	return r, true
}

// secret matches the names of fields whose values must never be shown,
// should one ever be logged.
var secret = regexp.MustCompile(`(?i)pass(word)?|secret|token|authorization|cookie|api[_-]?key|private|signing|totp|otp`)

// Redacted replaces a secret field's value.
const Redacted = "[skriveno]"

// redact blanks the value of a secret field, in nested groups too.
func redact(key string, v any) any {
	if secret.MatchString(key) {
		return Redacted
	}

	if g, ok := v.(map[string]any); ok {
		for k, gv := range g {
			g[k] = redact(k, gv)
		}
	}

	return v
}
