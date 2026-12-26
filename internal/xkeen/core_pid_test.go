package xkeen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The router's core is told apart from the panel's own temporary checks and
// workers, which run the same binaries.
func TestCorePIDSkipsPanelHelpers(t *testing.T) {
	proc := t.TempDir()
	for _, tc := range []struct {
		core string
		args []string
		want bool
	}{
		{CoreMihomo, []string{"/opt/sbin/mihomo", "-d", "/opt/etc/mihomo"}, true},
		{CoreMihomo, []string{"/opt/sbin/mihomo", "-d", "/opt/var/xkeen-panel/.node-probes-123", "-f", "/opt/var/xkeen-panel/.node-probes-123/probe.yaml"}, false},
		{CoreMihomo, []string{"/opt/var/xkeen-panel/.node-probes-123/xk-node-probe", "-d", "/opt/var/xkeen-panel/.node-probes-123"}, false},
		{CoreXray, []string{"/opt/sbin/xray", "run", "-confdir", "/opt/etc/xray/configs"}, true},
		{CoreXray, []string{"/opt/sbin/xray", "run", "-config", "/opt/etc/xray/xkeen-panel-cards/a/b/config.json"}, false},
		{CoreMihomo, []string{"/opt/sbin/xray", "run"}, false},
	} {
		pid := "100"
		dir := filepath.Join(proc, pid)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(tc.args, "\x00")+"\x00"), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := corePID(proc, pid, tc.core); err != nil || got != tc.want {
			t.Errorf("%s %v: got %v %v, want %v", tc.core, tc.args, got, err, tc.want)
		}
	}
}
