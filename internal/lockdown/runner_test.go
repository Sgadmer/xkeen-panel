package lockdown

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The helper modes let the test binary play XKeen: "restart" leaves behind a
// long-lived child holding our stdout (like mihomo) and exits at once.
func TestMain(m *testing.M) {
	switch os.Getenv("XKP_RUNNER_HELPER") {
	case "restart":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "XKP_RUNNER_HELPER=core")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString("restarted\n")
		os.Exit(0)
	case "core":
		time.Sleep(8 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRunnerDoesNotWaitForAnInheritingCore(t *testing.T) {
	t.Setenv("XKP_RUNNER_HELPER", "restart")
	start := time.Now()
	out, err := ExecRunner{}.Run(context.Background(), os.Args[0])
	if err != nil {
		t.Fatalf("run: %v (%s)", err, out)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Fatalf("the runner waited %s for the core that inherited its output", took)
	}
	if !strings.Contains(out, "restarted") {
		t.Fatalf("output lost: %q", out)
	}
}
