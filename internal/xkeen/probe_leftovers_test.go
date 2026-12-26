package xkeen

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCleanStaleProbesTouchesOnlyItsOwn(t *testing.T) {
	proc, data, cards, foreign := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	mkdir := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first, second := mkdir(filepath.Join(data, ".node-probes-1")), mkdir(filepath.Join(cards, ".node-probes-2"))
	other := mkdir(filepath.Join(foreign, ".node-probes-3"))
	write(filepath.Join(first, "probe.yaml"), "secret")
	write(filepath.Join(data, "config.yaml"), "keep")
	process := func(pid int, args ...string) {
		write(filepath.Join(mkdir(filepath.Join(proc, strconv.Itoa(pid))), "cmdline"), strings.Join(args, "\x00")+"\x00")
	}
	process(100, filepath.Join(first, "xk-node-probe"), "-d", first)
	process(101, filepath.Join(second, "xk-node-probe"), "-d", second)
	process(200, "mihomo")                                             // the router's core
	process(201, "/opt/sbin/mihomo", "-d", first)                      // a core merely pointed at the directory
	process(202, filepath.Join(other, "xk-node-probe"))                // somebody else's data
	process(203, filepath.Join(data, "xk-node-probe"))                 // not in a check's directory
	process(1, filepath.Join(first, "xk-node-probe"))                  // never init
	process(204, "sh", "-c", filepath.Join(first, "xk-node-probe")+"") // a shell naming it
	var killed []int
	processes, dirs := cleanStaleProbes(proc, func(pid int) error { killed = append(killed, pid); return nil }, data, cards)
	slices.Sort(killed)
	if !slices.Equal(killed, []int{100, 101}) || processes != 2 || dirs != 2 {
		t.Fatalf("killed %v, counted %d processes and %d directories", killed, processes, dirs)
	}
	for _, gone := range []string{first, second} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Error("left", gone)
		}
	}
	for _, kept := range []string{other, filepath.Join(data, "config.yaml")} {
		if _, err := os.Stat(kept); err != nil {
			t.Error("removed", kept)
		}
	}
	if p, d := cleanStaleProbes(proc, func(int) error { t.Error("killed again"); return nil }, data, cards); p != 0 || d != 0 {
		t.Error("nothing was left to clean")
	}
}

func TestWaitProbes(t *testing.T) {
	if !WaitProbes(time.Second) {
		t.Fatal("waited without a running check")
	}
	running.begin()
	if WaitProbes(20 * time.Millisecond) {
		t.Fatal("did not wait for a running check")
	}
	running.end()
	if !WaitProbes(time.Second) {
		t.Fatal("a finished check still counts")
	}
}
