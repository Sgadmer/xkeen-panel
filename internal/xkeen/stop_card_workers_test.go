package xkeen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStopCardWorkersHelperProcess(t *testing.T) {
	if os.Getenv("XKP_WORKER_HELPER") != "1" {
		t.Skip("helper process")
	}
	time.Sleep(time.Minute)
}

// Plan 2.7: once Mihomo carries every route, the older panel's helper cores
// stop, and every file they need to start again stays.
func TestStopCardWorkersKeepsFiles(t *testing.T) {
	base := t.TempDir()
	rt := Runtime{XrayConfDir: filepath.Join(base, "configs")}
	if err := StopCardWorkers(rt); err != nil {
		t.Fatal("no workers at all:", err)
	}
	if _, err := os.Stat(filepath.Join(base, "xkeen-panel-cards")); !os.IsNotExist(err) {
		t.Fatal("stopping created the workers' directory")
	}
	dir := filepath.Join(base, "xkeen-panel-cards", "xkeen-panel-service-workers", strings.Repeat("a", 64), strings.Repeat("b", 64))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.json", "identity", "pid"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStopCardWorkersHelperProcess$")
	cmd.Env = append(os.Environ(), "XKP_WORKER_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-exited })
	workers.Lock()
	workers.children[dir] = cmd.Process
	workers.Unlock()
	if err := StopCardWorkers(rt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker still runs")
	}
	for _, name := range []string{"config.json", "identity", "pid"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was removed: %v", name, err)
		}
	}
	workers.Lock()
	_, still := workers.children[dir]
	workers.Unlock()
	if still {
		t.Fatal("the stopped worker is still registered")
	}
}
