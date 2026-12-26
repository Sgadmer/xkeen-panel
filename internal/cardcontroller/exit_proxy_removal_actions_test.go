package cardcontroller

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func exitRemovalFixture(t *testing.T, strict bool) (*Controller, profile, ExitProxyCard) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	server := poolServer("fixture", "DE", "9989")
	old := ISPSettings{
		Host: "192.0.2.18", Protocol: "socks5", Port: 10000, Generation: strings.Repeat("1", 32),
		Username: "fixture-old", Password: "fixture-old-password", KillSwitch: strict,
		Services: map[string]bool{"claude": true},
	}
	doc := map[string]any{
		"mode": "rule", "external-controller": "127.0.0.1:19111", "secret": "fixture-controller",
		"rules": []string{"MATCH,DIRECT"}, ispKey: old,
		stateKey: map[string]string{"claude": xkeen.ServiceTargetID(server), "openai": directTarget},
	}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	rt := xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}
	c := New(path, dir, rt, func() []models.Server { return []models.Server{server} })
	c.http.Transport = exitLookupTransport(func(r *http.Request) (*http.Response, error) {
		t.Errorf("unexpected core request before confirmation and preflight: %s %s", r.Method, r.URL.Path)
		return nil, errExitProxyUnreachable
	})
	c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
		t.Error("unexpected replacement probe")
		return ExitProxyObservation{}, errExitProxyUnreachable
	}
	next, err := c.AddExitProxyCard(ExitProxyEndpoint{
		Host: "198.51.100.22", Protocol: "http", Port: 8080,
		Username: "fixture-next", Password: "fixture-next-password",
	})
	if err != nil {
		t.Fatal(err)
	}
	obs := ExitProxyObservation{IP: "192.0.2.72", CheckedAt: "2024-06-09T00:00:00Z"}
	if err = c.recordExitObservationLocked(old.Generation, obs); err != nil {
		t.Fatal(err)
	}
	before, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	return c, before, next
}

func removalLibraryBytes(t *testing.T, c *Controller) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(c.stateDir, exitCardsFilename))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestExitRemovalRejectsInvalidConfirmation(t *testing.T) {
	c, before, next := exitRemovalFixture(t, true)
	old := before.isp.Generation
	library := removalLibraryBytes(t, c)
	for _, tc := range []struct {
		name, id, state string
		strict, all     bool
		action, target  string
	}{
		{"same_card", old, "active", true, false, "swap", old},
		{"missing_card", old, "active", true, false, "swap", strings.Repeat("9", 32)},
		{"empty_target", old, "active", true, false, "swap", ""},
		{"unexpected_wait_target", old, "active", true, false, "wait", next.ID},
		{"unexpected_vpn_target", old, "active", true, false, "vpn", next.ID},
		{"unknown_action", old, "active", true, false, "unknown", ""},
		{"saved_with_action", next.ID, "saved", true, false, "swap", old},
		{"stale_selection", old, "saved", true, false, "", ""},
		{"stale_transition", old, "pending", true, false, "swap", next.ID},
		{"stale_kill_switch", old, "active", false, false, "swap", next.ID},
		{"stale_scope", old, "active", true, true, "swap", next.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.DeleteExitProxyCardWithAction(t.Context(), tc.id, tc.state, tc.strict, tc.all, tc.action, tc.target)
			if err == nil {
				t.Fatal("accepted an invalid or stale confirmation")
			}
			after, err := c.read()
			if err != nil || !bytes.Equal(after.raw, before.raw) || !bytes.Equal(removalLibraryBytes(t, c), library) {
				t.Fatal("rejected confirmation changed the profile or library", err)
			}
		})
	}
	view, err := c.DeleteExitProxyCardWithAction(t.Context(), next.ID, "saved", true, false, "", "")
	if err != nil || view.ActiveID != old || len(view.Cards) != 1 || view.Cards[0].LastCheck == nil {
		t.Fatal("removing a saved card disturbed the active card", err)
	}
}

func TestExitRemovalFailedSwapRetainsSelection(t *testing.T) {
	// Strict routing: a "VPN reserve" profile can no longer exist.
	for _, strict := range []bool{true} {
		t.Run(map[bool]string{true: "strict", false: "vpn_reserve"}[strict], func(t *testing.T) {
			c, before, next := exitRemovalFixture(t, strict)
			library := removalLibraryBytes(t, c)
			probed := false
			c.probeSwitch = func(_ context.Context, _ profile, candidate ISPSettings) (ExitProxyObservation, error) {
				probed = true
				if candidate.Generation != next.ID || candidate.Host != next.Host {
					t.Fatal("wrong replacement checked")
				}
				return ExitProxyObservation{}, errExitProxyUnreachable
			}
			_, err := c.DeleteExitProxyCardWithAction(t.Context(), before.isp.Generation, "active", strict, false, "swap", next.ID)
			if err == nil || !probed {
				t.Fatal("failed replacement check did not abort removal", err)
			}
			// Reading through the normal library API can silently reconstruct
			// a missing active card from YAML, so check both files directly.
			after, err := c.read()
			if err != nil || !bytes.Equal(before.raw, after.raw) || !bytes.Equal(library, removalLibraryBytes(t, c)) {
				t.Fatal("failed check changed saved routes, credentials or observations", err)
			}
			if after.switching != nil || !reflect.DeepEqual(after.assigned, before.assigned) || !reflect.DeepEqual(after.isp, before.isp) {
				t.Fatal("failed replacement changed the selected card or scope")
			}
		})
	}
}

// Reflect the published YAML through the controller API without opening a
// socket, starting a worker or requiring an installed Mihomo binary.
func mockRemovalCore(t *testing.T, c *Controller) {
	t.Helper()
	c.validate = func(context.Context, string) error { return nil }
	c.prepare = func(xkeen.Runtime, string, models.Server) (xkeen.CardProxy, error) {
		return xkeen.CardProxy{Port: 59999, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", ServerName: "example.invalid", Fingerprint: strings.Repeat("a", 64)}, nil
	}
	c.http.Transport = exitLookupTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer r.Body.Close()
		}
		p, err := c.read()
		if err != nil {
			return nil, err
		}
		body := map[string]any{}
		switch r.Method + " " + r.URL.Path {
		case "GET /configs", "PUT /configs":
			body["mode"] = "rule"
		case "GET /connections":
			body["connections"] = []connectionTracker{}
		case "GET /providers/proxies":
			body["providers"] = map[string]any{}
		case "GET /proxies":
			groups := map[string]selector{}
			for _, raw := range list(p.doc["proxy-groups"]) {
				group := object(raw)
				s := selector{Type: str(group["type"])}
				if s.Type == "select" {
					s.Type = "Selector"
				}
				for _, item := range list(group["proxies"]) {
					s.All = append(s.All, str(item))
				}
				if len(s.All) > 0 {
					s.Now = s.All[0]
				}
				groups[str(group["name"])] = s
			}
			body["proxies"] = groups
		case "GET /rules":
			var rules []liveRule
			for _, raw := range list(p.doc["rules"]) {
				parts, end := targetPart(str(raw))
				rules = append(rules, liveRule{Type: parts[0], Payload: parts[1], Proxy: parts[end]})
			}
			body["rules"] = rules
		default:
			t.Errorf("unexpected mock request: %s %s", r.Method, r.URL.Path)
			return nil, errExitProxyUnreachable
		}
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
}

func TestExitRemovalSwapPreservesRoutes(t *testing.T) {
	c, before, next := exitRemovalFixture(t, true)
	mockRemovalCore(t, c)
	probed := false
	c.probeSwitch = func(_ context.Context, _ profile, candidate ISPSettings) (ExitProxyObservation, error) {
		if candidate.Generation != next.ID || candidate.Host != next.Host {
			t.Fatal("wrong replacement checked")
		}
		probed = true
		return ExitProxyObservation{IP: "203.0.113.35"}, nil
	}
	view, err := c.DeleteExitProxyCardWithAction(t.Context(), before.isp.Generation, "active", true, false, "swap", next.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !probed || view.ActiveID != next.ID || view.PendingID != "" || view.Vacant || view.WaitingForProxy ||
		len(view.Cards) != 1 || view.Cards[0].ID != next.ID || !view.Cards[0].Active {
		t.Fatal("replacement was not verified and selected exclusively")
	}
	reopened := New(c.path, c.stateDir, c.rt, c.catalog)
	p, err := reopened.read()
	if err != nil {
		t.Fatal(err)
	}
	if p.switching != nil || p.isp.Generation != next.ID || p.isp.Host != next.Host || p.isp.Password != "fixture-next-password" ||
		!p.isp.KillSwitch || p.isp.AllTraffic || p.isp.DefaultServices || !reflect.DeepEqual(p.isp.Services, before.isp.Services) ||
		!reflect.DeepEqual(p.assigned, before.assigned) {
		t.Fatal("replacement changed service scope or manual route selections")
	}
	if bytes.Contains(p.raw, []byte(before.isp.Password)) || bytes.Contains(removalLibraryBytes(t, reopened), []byte(before.isp.Password)) {
		t.Fatal("deleted credentials remain in active profile or library")
	}
	again, err := reopened.ExitProxyCards()
	if err != nil || !reflect.DeepEqual(again, view) {
		t.Fatal("selection did not survive reopening", err)
	}
}

// The probe goes through the server in use now. If that one does not suit the
// new proxy but another was found for it, the replacement goes on.
func TestExitRemovalSwapUsesServerFoundForNewProxy(t *testing.T) {
	c, before, next := exitRemovalFixture(t, true)
	mockRemovalCore(t, c)
	c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
		return ExitProxyObservation{}, errExitProxyUnreachable
	}
	c.exitCandidate = poolExitSnapshot{
		endpoint: xkeen.PoolExit{Protocol: "http", Host: "198.51.100.22", Port: 8080, Username: "fixture-next", Password: "fixture-next-password"},
		cache:    map[string]exitVerdict{strings.Repeat("a", 64): {at: time.Now(), ok: true}},
	}
	view, err := c.DeleteExitProxyCardWithAction(t.Context(), before.isp.Generation, "active", true, false, "swap", next.ID)
	if err != nil || view.ActiveID != next.ID || len(view.Cards) != 1 || view.Cards[0].LastCheck != nil {
		t.Fatalf("replacement with a found server: %+v %v", view, err)
	}
}
