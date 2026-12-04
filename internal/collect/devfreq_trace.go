package collect

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// devfreqTrace reads devfreq busy-load from the devfreq_monitor ftrace
// tracepoint. Mainline panthor kernels (e.g. 6.12 rockchip) do not expose
// /sys/class/devfreq/<name>/load — that file is a Rockchip BSP/Radxa
// extension — so the devfreq_monitor tracepoint is the only source of real
// Mali GPU utilization on mainline. Enabling it requires root.
//
// Tracepoint print fmt (verified on 6.12.0-rockchip):
//
//	dev_name=%-30s freq=%-12lu polling_ms=%-3u load=%-2lu
//
// where load is already a 0..100 busy percentage and freq is the current
// frequency in Hz (accurate even when the cur_freq sysfs node is pinned at
// the max).
//
// The tracepoint only fires while the devfreq governor polls — i.e. during
// and briefly after GPU activity — so a stale event in the (persistent)
// ring buffer does NOT mean the GPU is busy. We pin the trace clock to mono
// and only trust an event whose timestamp is within traceStale of
// CLOCK_MONOTONIC, so an idle GPU reads as 0% even when the buffer still
// holds events from a prior burst.
type devfreqTrace struct {
	tracingDir string
	enabled    bool
	origClock  string
}

// traceStale bounds how old the newest event may be and still count as the
// current GPU load. The governor polls every ~50ms, so a busy GPU refreshes
// well inside this window; once it goes quiet the newest event ages past it.
const traceStaleSeconds = 1.0

var tracingCandidates = []string{
	"/sys/kernel/tracing",
	"/sys/fs/tracing",
	"/debug/tracing",
}

func newDevfreqTrace() *devfreqTrace {
	return &devfreqTrace{tracingDir: resolveTracingDir()}
}

func resolveTracingDir() string {
	for _, d := range tracingCandidates {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			return d
		}
	}
	return ""
}

// enable turns on the devfreq_monitor tracepoint once. It pins trace_clock
// to mono (restoring the prior clock on disable) so event timestamps can be
// compared against CLOCK_MONOTONIC. Returns false when tracing is unavailable
// or permission is denied (non-root).
func (t *devfreqTrace) enable() bool {
	if t.enabled || t.tracingDir == "" {
		return t.enabled
	}
	if raw, err := readFile(filepath.Join(t.tracingDir, "trace_clock")); err == nil {
		t.origClock = currentTraceClock(raw)
	}
	clock := filepath.Join(t.tracingDir, "trace_clock")
	if err := os.WriteFile(clock, []byte("mono"), 0); err != nil {
		t.restoreClock()
		return false
	}
	// Drop events timestamped under the old clock so only mono-clock samples
	// remain in the ring buffer.
	_ = os.WriteFile(filepath.Join(t.tracingDir, "trace"), []byte("0"), 0)
	// Global gate: enabled tracepoints only record when tracing is on.
	_ = os.WriteFile(filepath.Join(t.tracingDir, "tracing_on"), []byte("1"), 0)
	if err := os.WriteFile(
		filepath.Join(t.tracingDir, "events", "devfreq", "devfreq_monitor", "enable"),
		[]byte("1"), 0); err != nil {
		t.restoreClock()
		return false
	}
	t.enabled = true
	return true
}

// disable turns the tracepoint back off and restores the prior trace clock.
// tracing_on is left as-is so we don't disturb other tracers.
func (t *devfreqTrace) disable() {
	if !t.enabled {
		return
	}
	_ = os.WriteFile(
		filepath.Join(t.tracingDir, "events", "devfreq", "devfreq_monitor", "enable"),
		[]byte("0"), 0)
	t.enabled = false
	t.restoreClock()
}

func (t *devfreqTrace) restoreClock() {
	if t.origClock != "" {
		_ = os.WriteFile(filepath.Join(t.tracingDir, "trace_clock"), []byte(t.origClock), 0)
		t.origClock = ""
	}
}

// sample returns the current devfreq busy % and frequency for devName (the
// /sys/class/devfreq basename, e.g. "fb000000.gpu"). ok is false when tracing
// is unavailable, there is no permission, or the newest event is too old to
// be the GPU's current load (i.e. the GPU is idle).
func (t *devfreqTrace) sample(devName string) (loadPct int, freqHz uint64, ok bool) {
	if !t.enable() {
		return 0, 0, false
	}
	raw, err := readFile(filepath.Join(t.tracingDir, "trace"))
	if err != nil {
		return 0, 0, false
	}
	match := "dev_name=" + devName
	found := false
	var tsSec float64
	for _, line := range strings.Split(raw, "\n") {
		if !strings.Contains(line, match) || !strings.Contains(line, "load=") {
			continue
		}
		loadPct, freqHz, tsSec = parseDevfreqMonitorLine(line)
		found = true
	}
	if !found {
		return 0, 0, false
	}
	if tsSec > 0 && monoSeconds()-tsSec > traceStaleSeconds {
		return 0, 0, false
	}
	return loadPct, freqHz, true
}

// currentTraceClock returns the currently selected trace clock (the token
// wrapped in brackets) from the contents of trace_clock.
func currentTraceClock(raw string) string {
	lb := strings.IndexByte(raw, '[')
	rb := strings.IndexByte(raw, ']')
	if lb < 0 || rb <= lb {
		return ""
	}
	return raw[lb+1 : rb]
}

// monoSeconds returns CLOCK_MONOTONIC in seconds.
func monoSeconds() float64 {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return 0
	}
	return float64(ts.Sec) + float64(ts.Nsec)/1e9
}

// parseDevfreqMonitorLine extracts load%, freq (Hz), and the event timestamp
// (seconds) from a devfreq_monitor trace line. Example:
//
//	devfreq_monitor: dev_name=fb000000.gpu  freq=1000000000  polling_ms=50  load=100
func parseDevfreqMonitorLine(line string) (loadPct int, freqHz uint64, tsSec float64) {
	if i := strings.Index(line, "load="); i >= 0 {
		loadPct = clampPct(parseLeadingInt(line[i+len("load="):]))
	}
	if i := strings.Index(line, "freq="); i >= 0 {
		freqHz = parseLeadingUint(line[i+len("freq="):])
	}
	if i := strings.LastIndex(line, ": devfreq_monitor"); i > 0 {
		tsSec = parseFloatAfterLastSpace(line[:i])
	}
	return loadPct, freqHz, tsSec
}

// parseFloatAfterLastSpace parses the last whitespace-delimited token of s as
// a float (used to read the trace event timestamp that precedes the colon).
func parseFloatAfterLastSpace(s string) float64 {
	i := strings.LastIndexAny(s, " \t")
	if i < 0 || i+1 >= len(s) {
		return 0
	}
	f, _ := strconv.ParseFloat(s[i+1:], 64)
	return f
}

// parseLeadingInt reads the decimal integer at the start of s.
func parseLeadingInt(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	n, _ := strconv.Atoi(s[:i])
	return n
}

// parseLeadingUint reads the decimal unsigned integer at the start of s.
func parseLeadingUint(s string) uint64 {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	n, _ := strconv.ParseUint(s[:i], 10, 64)
	return n
}
