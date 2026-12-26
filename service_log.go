package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"xkeen-panel/internal/monitor"
)

// serviceLog names the file the start script appends this process's output to,
// "" for anything else (a terminal, a pipe, a file opened without appending).
func serviceLog(proc string) string {
	info, err := os.ReadFile(proc + "/fdinfo/1")
	if err != nil {
		return ""
	}
	appending := false
	for line := range strings.Lines(string(info)) {
		if value, ok := strings.CutPrefix(line, "flags:"); ok {
			flags, err := strconv.ParseUint(strings.TrimSpace(value), 8, 64)
			appending = err == nil && flags&02000 != 0 // O_APPEND on Linux
		}
	}
	path, err := os.Readlink(proc + "/fd/1")
	if err != nil || !appending || !strings.HasPrefix(path, "/") || !strings.HasSuffix(path, ".log") {
		return ""
	}
	return path
}

func trimServiceLog(ctx context.Context) {
	path := serviceLog("/proc/self")
	if path == "" {
		return
	}
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	for {
		monitor.TrimServiceLog(path)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
