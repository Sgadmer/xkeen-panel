package installer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func previousHook(t *testing.T, iface, mark string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/lan-dns-redirect.previous.sh")
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte("@BRIDGE@"), []byte(iface))
	return bytes.ReplaceAll(raw, []byte("@MARK@"), []byte(mark))
}

func hookFixture(t *testing.T, content []byte) (path string, siblings func() []string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "netfilter.d")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "zz-xkp-lan-dns.sh")
	if err := os.WriteFile(path, content, 0755); err != nil {
		t.Fatal(err)
	}
	return path, func() []string {
		var names []string
		for _, d := range []string{dir, filepath.Dir(dir)} {
			entries, _ := os.ReadDir(d)
			for _, e := range entries {
				names = append(names, e.Name())
			}
		}
		slices.Sort(names)
		return names
	}
}

func TestOnlyUntouchedPreviousHookIsRecognized(t *testing.T) {
	old := previousHook(t, "br0", "0xffffaab")
	if previousLANMark(old, "br0") != "0xffffaab" {
		t.Fatal("the installed earlier hook is not recognized")
	}
	last, err := os.ReadFile("testdata/lan-dns-redirect.v4.1.0.sh")
	if err != nil {
		t.Fatal(err)
	}
	last = bytes.ReplaceAll(bytes.ReplaceAll(last, []byte("@BRIDGE@"), []byte("br0")), []byte("@MARK@"), []byte("0xffffaab"))
	if previousLANMark(last, "br0") != "0xffffaab" {
		t.Fatal("the hook of v4.1.0 is not recognized")
	}
	for name, raw := range map[string][]byte{
		"another bridge":  previousHook(t, "br1", "0xffffaab"),
		"edited":          append(bytes.Clone(old), "# mine\n"...),
		"changed rule":    bytes.Replace(old, []byte("-j DROP"), []byte("-j ACCEPT"), 1),
		"current version": renderLANHook("br0", "0xffffaab"),
		"template":        lanDNSTemplate,
		"empty":           nil,
	} {
		if previousLANMark(raw, "br0") != "" {
			t.Errorf("%s was taken for the earlier hook", name)
		}
	}
	if lanDNSMark(renderLANHook("br0", "0xffffaab"), "br0") != "0xffffaab" {
		t.Error("the panel would not recognize its own new hook")
	}
}

func TestUpgradeLANHook(t *testing.T) {
	old, next := previousHook(t, "br0", "0xffffaab"), renderLANHook("br0", "0xffffaab")
	failure := errors.New("refused")
	for _, tc := range []struct {
		name    string
		content []byte
		fail    func(action string, new bool, call int) bool
		changed bool
		failed  bool
		want    []byte
	}{
		{"upgrade", old, nil, true, false, next},
		{"firewall busy once", old, func(a string, _ bool, n int) bool { return a == "check" && n == 1 }, true, false, next},
		{"shell rejects the file", old, func(a string, _ bool, _ int) bool { return a == "" }, false, true, old},
		{"rules never confirmed", old, func(a string, new bool, _ int) bool { return a == "check" && new }, false, true, old},
		{"rules never applied", old, func(a string, new bool, _ int) bool { return a == "apply" && new }, false, true, old},
		{"already current", next, nil, false, false, next},
		{"operator's own edit", append(bytes.Clone(old), '#'), nil, false, false, append(bytes.Clone(old), '#')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, siblings := hookFixture(t, tc.content)
			calls := map[string]int{}
			var last string
			run := func(_ context.Context, file, action string) error {
				raw, err := os.ReadFile(file)
				if err != nil {
					t.Fatal("a hook that does not exist was run", err)
				}
				if (action == "") == (file == path) {
					t.Errorf("%q was run on %s", action, file)
				}
				if action != "" && filepath.Dir(file) != filepath.Dir(path) {
					t.Error("a hook ran outside its directory")
				}
				calls[action]++
				last = action + " " + map[bool]string{true: "new", false: "old"}[bytes.Equal(raw, next)]
				if tc.fail != nil && tc.fail(action, bytes.Equal(raw, next), calls[action]) {
					return failure
				}
				return nil
			}
			changed, err := upgradeLANHook(t.Context(), path, "br0", run, time.Millisecond)
			if changed != tc.changed || (err != nil) != tc.failed {
				t.Fatalf("changed %v, error %v", changed, err)
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil || !bytes.Equal(raw, tc.want) {
				t.Fatal("wrong hook left in place", readErr)
			}
			if got := siblings(); len(got) != 2 || !strings.HasSuffix(got[1], ".sh") {
				t.Errorf("files left behind: %v", got)
			}
			if tc.failed && calls["apply"] > 0 && last != "apply old" {
				t.Errorf("the earlier rules were not put back, last call %q", last)
			}
			if !tc.changed && !tc.failed && len(calls) != 0 {
				t.Errorf("an untouched hook was run: %v", calls)
			}
		})
	}
}

// A panel stopped in the middle leaves the earlier hook and its rules.
func TestUpgradeLANHookInterrupted(t *testing.T) {
	old := previousHook(t, "br0", "0xffffaab")
	path, _ := hookFixture(t, old)
	ctx, cancel := context.WithCancel(t.Context())
	restored := false
	_, err := upgradeLANHook(ctx, path, "br0", func(ctx context.Context, _, action string) error {
		if action == "apply" && ctx.Err() == nil && !restored {
			raw, _ := os.ReadFile(path)
			if bytes.Equal(raw, old) {
				restored = true
				return nil
			}
		}
		if action == "apply" {
			cancel()
			return context.Canceled
		}
		return ctx.Err()
	}, time.Millisecond)
	raw, _ := os.ReadFile(path)
	if err == nil || !restored || !bytes.Equal(raw, old) {
		t.Fatalf("interrupted upgrade: %v, restored %v", err, restored)
	}
}
