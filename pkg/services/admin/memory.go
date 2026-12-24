package admin

import (
	"bufio"
	"bytes"
	"math"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"
)

// Memory is what the server's process uses, read when asked. The Go
// figures come from runtime/metrics, which doesn't stop the program
// (runtime.ReadMemStats would), so the admin page can poll it.
type Memory struct {
	At time.Time
	// Heap is the heap's live objects and garbage not yet collected.
	Heap uint64
	// Runtime is what the Go runtime holds from the system: heap, stacks
	// and its own bookkeeping, less what it has given back.
	Runtime uint64
	// RSS is the process's resident memory, as the system counts it
	// (VmRSS in /proc/self/status); 0 where there's no /proc.
	RSS uint64
	// Limit is the memory the process may use: the container's cgroup
	// limit, or else GOMEMLIMIT; 0 when there is none.
	Limit      uint64
	Goroutines uint64
	// GCRuns counts the garbage collections since the server started.
	GCRuns uint64
}

// The runtime/metrics samples Memory reads.
const (
	metricHeap       = "/memory/classes/heap/objects:bytes"
	metricTotal      = "/memory/classes/total:bytes"
	metricReleased   = "/memory/classes/heap/released:bytes"
	metricGoroutines = "/sched/goroutines:goroutines"
	metricGC         = "/gc/cycles/total:gc-cycles"
)

// The files the system figures come from (Linux).
const (
	procStatus    = "/proc/self/status"
	cgroupV2Max   = "/sys/fs/cgroup/memory.max"
	cgroupV1Limit = "/sys/fs/cgroup/memory/memory.limit_in_bytes"
)

// Memory reads the process's memory now.
func (s *Service) Memory() Memory {
	samples := []metrics.Sample{
		{Name: metricHeap}, {Name: metricTotal}, {Name: metricReleased},
		{Name: metricGoroutines}, {Name: metricGC},
	}
	metrics.Read(samples)

	value := func(i int) uint64 {
		if samples[i].Value.Kind() != metrics.KindUint64 {
			return 0
		}

		return samples[i].Value.Uint64()
	}

	m := Memory{
		At:         s.d.Now(),
		Heap:       value(0),
		Goroutines: value(3),
		GCRuns:     value(4),
	}
	if total, released := value(1), value(2); total > released {
		m.Runtime = total - released
	}

	read := s.d.ReadFile
	if read == nil {
		read = os.ReadFile
	}

	if b, err := read(procStatus); err == nil {
		m.RSS = parseVmRSS(b)
	}

	m.Limit = cgroupLimit(read)
	if m.Limit == 0 {
		// GOMEMLIMIT, when set; a negative argument only reads it.
		if l := debug.SetMemoryLimit(-1); l > 0 && l < math.MaxInt64 {
			m.Limit = uint64(l)
		}
	}

	return m
}

// parseVmRSS finds the resident set in /proc/self/status ("VmRSS:
// 123456 kB"), in bytes; 0 when it isn't there.
func parseVmRSS(b []byte) uint64 {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		rest, ok := strings.CutPrefix(sc.Text(), "VmRSS:")
		if !ok {
			continue
		}

		f := strings.Fields(rest)
		if len(f) == 0 {
			return 0
		}

		n, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			return 0
		}

		if len(f) > 1 && strings.EqualFold(f[1], "kB") {
			n *= 1024
		}

		return n
	}

	return 0
}

// cgroupLimit is the container's memory limit in bytes, from cgroup v2
// (memory.max, "max" when there is none) or v1 (memory.limit_in_bytes,
// a value near 2^63 when there is none); 0 when there is none.
func cgroupLimit(read func(string) ([]byte, error)) uint64 {
	if b, err := read(cgroupV2Max); err == nil {
		return parseLimit(b)
	}

	if b, err := read(cgroupV1Limit); err == nil {
		return parseLimit(b)
	}

	return 0
}

// noLimitV1 is above any real cgroup v1 limit: v1 reports "no limit" as
// the largest page-aligned int64.
const noLimitV1 = 1 << 62

func parseLimit(b []byte) uint64 {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "max" {
		return 0
	}

	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n >= noLimitV1 {
		return 0
	}

	return n
}
