package cardcontroller

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

func TestFakeRoute(t *testing.T) {
	const own = "blackhole 198.18.0.0/15 "
	for _, tc := range []struct {
		name, before, after string
		readErr, addErr     error
		adds                int
		ok                  bool
	}{
		{name: "added", after: own + "\n", adds: 1, ok: true},
		{name: "already there", before: own + "\n", ok: true},
		{name: "somebody uses the range", before: "198.18.0.0/24 dev br1 scope link\n"},
		{name: "somebody uses it next to ours", before: own + "\n198.18.0.0/24 dev br1\n"},
		{name: "routes unreadable", readErr: errors.New("x")},
		{name: "refused by the router", addErr: errors.New("x"), adds: 1},
		{name: "accepted but missing", adds: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adds := 0
			err := fakeRouteReady(t.Context(), func(_ context.Context, args ...string) (string, error) {
				if slices.Contains(args, "add") {
					if adds++; !slices.Contains(args, "blackhole") {
						t.Fatal("a route that lets traffic out", args)
					}
					return "", tc.addErr
				}
				if !slices.Contains(args, "show") {
					t.Fatal("unexpected command", args)
				}
				if adds > 0 {
					return tc.after, tc.readErr
				}
				return tc.before, tc.readErr
			})
			if (err == nil) != tc.ok || adds != tc.adds {
				t.Fatal(err, adds)
			}
		})
	}
}

// Nothing is issued while the range is not closed on the router, nor before
// the strict first reload of a new version.
func TestFakeDNSWaitsForItsConditions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	profile := "mode: rule\nexternal-controller: 127.0.0.1:1\nsecret: s\nrules: ['MATCH,REJECT']\nx-xkeen-panel-lan-dns: {version: 1, interface: br0}\n"
	if err := os.WriteFile(path, []byte(profile), 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{}, nil)
	c.fakeRoute = func(context.Context) error { return errors.New("closed range") }
	c.fakeDNS.start(0)
	c.SetPanelVersion("v-new")
	if err := c.moveFakeDNS(t.Context()); !errors.Is(err, errFakeWait) || c.fakeDNS.live() {
		t.Fatal(err)
	}
	if err := c.markRendered(); err != nil {
		t.Fatal(err)
	}
	if err := c.moveFakeDNS(t.Context()); err == nil || !strings.Contains(err.Error(), "closed range") || c.fakeDNS.live() {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != profile {
		t.Fatal("the profile changed although the range is not closed")
	}
}
