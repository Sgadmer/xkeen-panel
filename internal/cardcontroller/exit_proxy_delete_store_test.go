package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/xkeen"
)

func TestDeleteProxyCardsKeepsUnrelatedRoutesAndChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	policy, err := readISPSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	host, user, password := "192.0.2.12", "fixture-owner", "active-fixture-password"
	policy, err = policy.patched(ExitProxyPatch{Host: &host, Username: &user, Password: &password})
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"mode": "rule", "external-controller": "127.0.0.1:19111", "secret": "fixture-controller", ispKey: policy}
	baseline, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, baseline, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{}, nil)
	card, err := c.AddExitProxyCard(ExitProxyEndpoint{Protocol: "socks5", Host: "198.51.100.22", Port: 10000, Username: "fixture", Password: "saved-fixture-password"})
	if err != nil {
		t.Fatal(err)
	}
	obs := ExitProxyObservation{IP: "192.0.2.72", CheckedAt: "2024-06-09T00:00:00Z"}
	if err = c.recordExitObservationLocked(policy.Generation, obs); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err = c.DeleteExitProxyCard(ctx, card.ID, "active", true, false); err == nil {
		t.Fatal("accepted stale card selection")
	}
	if _, err = c.DeleteExitProxyCard(ctx, card.ID, "saved", false, false); err == nil {
		t.Fatal("accepted stale kill switch")
	}
	if _, err = c.DeleteExitProxyCard(ctx, policy.Generation, "saved", true, false); err == nil {
		t.Fatal("deleted a card that became selected")
	}
	if _, err = c.DeleteExitProxyCard(ctx, policy.Generation, "active", true, true); err == nil || !strings.Contains(err.Error(), "область действия") {
		t.Fatal("wrong confirmation of changed active traffic scope", err)
	}
	if _, err = c.DeleteExitProxyCard(ctx, "../", "saved", true, false); err == nil {
		t.Fatal("accepted an invalid card identifier")
	}
	v, err := c.DeleteExitProxyCard(ctx, card.ID, "saved", true, false)
	if err != nil || v.WaitingForProxy || v.ActiveID != policy.Generation || len(v.Cards) != 1 || v.Cards[0].LastCheck == nil || v.Cards[0].LastCheck.IP != obs.IP {
		t.Fatal("saved card removal disturbed the selected card", err)
	}
	config, err := os.ReadFile(path)
	if err != nil || string(config) != string(baseline) {
		t.Fatal("saved card removal changed active YAML")
	}
	b, err := os.ReadFile(filepath.Join(dir, exitCardsFilename))
	if err != nil || strings.Contains(string(b), card.ID) || strings.Contains(string(b), "saved-fixture-password") {
		t.Fatal("deleted credential remained in private library")
	}
	c = New(path, dir, xkeen.Runtime{}, nil)
	again, err := c.DeleteExitProxyCard(ctx, card.ID, "saved", true, false)
	if err != nil || !reflect.DeepEqual(v, again) {
		t.Fatal("repeated delete was not idempotent after restart", err)
	}
	if _, err = c.ExitProxyCardPassword(card.ID); err == nil {
		t.Fatal("could reveal deleted credential")
	}

	// Cancel during detachment; the active YAML is still authoritative and
	// its saved card and last check must survive even a failed reload.
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = c.DeleteExitProxyCard(stopped, policy.Generation, "active", true, false); err == nil {
		t.Fatal("reported successful removal while the core was unavailable")
	}
	reopened, err := c.ExitProxyCards()
	if err != nil || !reflect.DeepEqual(reopened, v) {
		t.Fatal("failed detach lost the selected card or its last check", err)
	}
}

func TestVacantProxyCardKeepsUserScopeOnReplacement(t *testing.T) {
	from := ISPSettings{Vacant: true, KillSwitch: true, AllTraffic: true, DefaultServices: false, Services: map[string]bool{"claude": true}}
	v := (exitCardsFile{}).public(profile{isp: from})
	if !v.Vacant || !v.WaitingForProxy || v.ActiveID != "" || v.PendingID != "" || len(v.Cards) != 0 {
		t.Fatal("wrong empty strict view")
	}
	from.KillSwitch = false
	v = (exitCardsFile{}).public(profile{isp: from})
	if !v.Vacant || v.WaitingForProxy {
		t.Fatal("reported blocking with the ISP kill switch disabled")
	}
	c := savedExitCard{ID: strings.Repeat("b", 32), Endpoint: ExitProxyEndpoint{Host: "192.0.2.34", Port: 7777, Protocol: "http"}}
	next, err := scopedISP(from, &c, "keep")
	if err != nil || next.Vacant || next.Generation != c.ID || !next.AllTraffic || next.DefaultServices || !reflect.DeepEqual(next.Services, from.Services) {
		t.Fatal("replacement overwrote the retained routing policy", err)
	}
}

func TestDeleteProxyRetryVerifiesFormerConnections(t *testing.T) {
	var closed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		connections := []connectionTracker{}
		if !closed.Load() {
			connections = append(connections, connectionTracker{ID: "original", Chains: []string{ispNodePrefix + "old"}})
		}
		json.NewEncoder(w).Encode(map[string]any{"connections": connections})
	}))
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	s, err := readISPSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Vacant = true
	doc := map[string]any{"mode": "rule", "external-controller": strings.TrimPrefix(server.URL, "http://"), "secret": "fixture-controller", ispKey: s}
	b, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{}, nil)
	id := strings.Repeat("a", 32)
	if _, err = c.DeleteExitProxyCard(context.Background(), id, "active", true, false); err == nil {
		t.Fatal("acknowledged deletion while the previous socket was still active")
	}
	closed.Store(true)
	view, err := c.DeleteExitProxyCard(context.Background(), id, "active", true, false)
	if err != nil || !view.WaitingForProxy || len(view.Cards) != 0 {
		t.Fatal("retry did not return the confirmed, empty strict state", err)
	}
}
