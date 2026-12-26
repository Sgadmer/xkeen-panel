package monitor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xkeen-panel/internal/models"
)

func TestTrimServiceLogKeepsTailAndWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	line := strings.Repeat("x", 99) + "\n"
	if _, err = f.WriteString(strings.Repeat(line, 50000) + "last line\n"); err != nil {
		t.Fatal(err)
	}
	TrimServiceLog(path)
	if _, err = f.WriteString("after\n"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20+100 || !bytes.HasPrefix(raw, []byte("xxx")) || !bytes.HasSuffix(raw, []byte("last line\nafter\n")) {
		t.Fatalf("trimmed to %d bytes, err %v", len(raw), err)
	}
	TrimServiceLog(path)
	if again, _ := os.ReadFile(path); !bytes.Equal(again, raw) {
		t.Fatal("a small log was changed")
	}
}

// What is logged before the loop opens the file must reach it too.
func TestEarlyMessagesReachTheLogFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.log")
	w := &Watchdog{config: &models.Config{LogFile: path}}
	w.Log("before the start %d", 1)
	w.openLog()
	w.Log("after the start")
	raw, err := os.ReadFile(path)
	if err != nil || strings.Count(string(raw), "before the start 1\n") != 1 || !strings.HasSuffix(string(raw), "after the start\n") {
		t.Fatalf("log %q %v", raw, err)
	}
	w.logFile.Close()
}
