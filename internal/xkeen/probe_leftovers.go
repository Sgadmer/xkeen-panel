package xkeen

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"
)

const probeDirPrefix = ".node-probes-"

// running counts the checks that own a temporary core. A panel that stops
// waits for them shortly, so that each one ends its core and removes its
// directory, which holds the settings of the checked servers.
var running activeProbes

// A plain counter: checks may start while a stopping panel waits, which a
// sync.WaitGroup does not allow.
type activeProbes struct{ n atomic.Int32 }

func (a *activeProbes) begin() { a.n.Add(1) }
func (a *activeProbes) end()   { a.n.Add(-1) }

// WaitProbes waits until the running checks have cleaned up after themselves.
func WaitProbes(limit time.Duration) bool {
	for until := time.Now().Add(limit); running.n.Load() > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			return false
		}
	}
	return true
}

// CleanStaleProbes ends the checks of an earlier panel that was cut off, and
// removes their directories. Called once at the start, before any check.
func CleanStaleProbes(bases ...string) (processes, dirs int) {
	return cleanStaleProbes("/proc", func(pid int) error {
		p, err := os.FindProcess(pid)
		if err == nil {
			err = p.Kill()
		}
		return err
	}, bases...)
}

func cleanStaleProbes(proc string, kill func(int) error, bases ...string) (processes, dirs int) {
	stale := map[string]bool{}
	for _, base := range bases {
		found, _ := filepath.Glob(filepath.Join(base, probeDirPrefix+"*"))
		for _, dir := range found {
			if st, err := os.Lstat(dir); err == nil && st.IsDir() {
				stale[dir] = true
			}
		}
	}
	if len(stale) == 0 {
		return 0, 0
	}
	entries, _ := os.ReadDir(proc)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 {
			continue
		}
		line, err := os.ReadFile(filepath.Join(proc, entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		// Only a core started from one of these very directories: never the
		// router's own core, whatever its arguments are.
		exe, _, _ := bytes.Cut(line, []byte{0})
		name := filepath.Clean(string(exe))
		if filepath.Base(name) == "xk-node-probe" && stale[filepath.Dir(name)] && kill(pid) == nil {
			processes++
		}
	}
	for dir := range stale {
		if os.RemoveAll(dir) == nil {
			dirs++
		}
	}
	return processes, dirs
}
