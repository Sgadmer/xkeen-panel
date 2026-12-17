package xkeen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPruneIdlePoolsBeforeFirstCommit(t *testing.T) {
	dir := t.TempDir()
	rt := Runtime{Core: CoreXray, CoreBin: filepath.Join(dir, "xray"), XrayConfDir: filepath.Join(dir, "configs")}
	root, err := serviceWorkerRoot(rt)
	if err != nil {
		t.Fatal(err)
	}
	protected := strings.Repeat("1", 64)
	for _, row := range []struct {
		id, identity string
		keep         bool
	}{
		{"1", `{"APIPort":2345}`, true},
		{"2", `{"APIPort":2346}`, false},
		{"3", `{"Port":2347}`, true},
		{"4", "bad", true},
	} {
		worker := filepath.Join(root, strings.Repeat(row.id, 64), strings.Repeat("a", 64))
		if err = os.MkdirAll(worker, 0700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(worker, "identity")
		if err = os.WriteFile(file, []byte(row.identity), 0600); err != nil {
			t.Fatal(err)
		}
		if err = pruneServiceProfiles(rt, map[string]bool{protected: true}, true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(file); (err == nil) != row.keep {
			t.Fatalf("worker %s, expected retained=%v, err=%v", row.id, row.keep, err)
		}
	}
}
