package admin

import (
	"io/fs"
	"testing"
	"time"
)

func TestParseVmRSS(t *testing.T) {
	status := "Name:\tsitnis\nVmPeak:\t  900000 kB\nVmRSS:\t   51234 kB\nThreads:\t12\n"
	if got := parseVmRSS([]byte(status)); got != 51234*1024 {
		t.Fatalf("VmRSS: got %d", got)
	}

	for _, s := range []string{"", "Name:\tsitnis\n", "VmRSS:\n", "VmRSS:\tlots kB\n"} {
		if got := parseVmRSS([]byte(s)); got != 0 {
			t.Errorf("%q: got %d, want 0", s, got)
		}
	}
}

func TestParseLimit(t *testing.T) {
	cases := map[string]uint64{
		"max\n":               0,
		"536870912\n":         512 << 20,
		"":                    0,
		"9223372036854771712": 0, // cgroup v1's "no limit"
		"not a number":        0,
		"  1073741824  \n":    1 << 30,
	}
	for in, want := range cases {
		if got := parseLimit([]byte(in)); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
}

// files fakes ReadFile with the given contents; others don't exist.
func files(m map[string]string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		if s, ok := m[name]; ok {
			return []byte(s), nil
		}

		return nil, fs.ErrNotExist
	}
}

func TestMemory(t *testing.T) {
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)

	s := New(Deps{Now: func() time.Time { return now }, ReadFile: files(map[string]string{
		procStatus:  "VmRSS:\t2048 kB\n",
		cgroupV2Max: "268435456\n",
	})})

	m := s.Memory()
	if !m.At.Equal(now) {
		t.Errorf("at: %v", m.At)
	}

	if m.RSS != 2048*1024 || m.Limit != 256<<20 {
		t.Errorf("system figures: rss %d, limit %d", m.RSS, m.Limit)
	}

	// The Go runtime's own figures are real; a running test has a heap,
	// goroutines and more held from the system than its heap alone.
	if m.Heap == 0 || m.Goroutines == 0 || m.Runtime < m.Heap {
		t.Errorf("runtime figures: heap %d, runtime %d, goroutines %d", m.Heap, m.Runtime, m.Goroutines)
	}

	// cgroup v1, and no /proc (not Linux).
	s = New(Deps{ReadFile: files(map[string]string{cgroupV1Limit: "134217728"})})
	if m := s.Memory(); m.RSS != 0 || m.Limit != 128<<20 {
		t.Errorf("v1: rss %d, limit %d", m.RSS, m.Limit)
	}
}
