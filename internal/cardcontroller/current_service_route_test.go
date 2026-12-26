package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// A card on a pool shows the pool and the server the core uses in it now,
// read from the pool group itself. Nothing is invented when the core has not
// chosen a member.
func TestServicePoolShowsLiveMember(t *testing.T) {
	group := nodePrefix + allPoolID
	first, second := poolServer("first", "DE", "10001"), poolServer("second", "SE", "10002")
	first.Name, first.SourceName = "Berlin", "First source"
	second.Name = "Stockholm"
	a, b := nodePrefix+xkeen.ServiceTargetID(first), nodePrefix+xkeen.ServiceTargetID(second)
	p := profile{doc: map[string]interface{}{
		"proxies":      []interface{}{map[string]interface{}{"name": a, "type": "vless"}, map[string]interface{}{"name": b, "type": "vless"}},
		"proxy-groups": []interface{}{map[string]interface{}{"name": group, "type": "select", "proxies": []string{a, b}}},
	}}
	live := func(now string) map[string]selector {
		return map[string]selector{
			cardPrefix + "youtube": {Type: "Selector", Now: group}, cardPrefix + defaultID: {Type: "Selector", Now: group},
			group: {Type: "Selector", Now: now, All: []string{a, b}}, a: {Type: "Vless"}, b: {Type: "Vless"},
			"by-flow": {Type: "LoadBalance", Now: "DIRECT"}, "cycle": {Type: "Selector", Now: "cycle"}, "secret://value": {Type: "HTTP"},
		}
	}
	missing := func(string) selector { return selector{} }
	w := newWorkerSnapshot(p, func() []models.Server { return []models.Server{first, second} })
	for _, card := range []string{cardPrefix + "youtube", cardPrefix + defaultID} {
		got := w.current(card, live(a), missing)
		if got.Pool != "Все локации" || got.Kind != "server" || got.Name != first.Name || got.Country != "DE" || got.Source != first.SourceName {
			t.Fatalf("%s: %+v", card, got)
		}
	}
	if got := w.current(cardPrefix+"youtube", live(b), missing); got.Name != second.Name || got.Country != "SE" || got.Pool != "Все локации" {
		t.Fatalf("old selection reused: %+v", got)
	}
	if got := w.current(cardPrefix+"youtube", live(""), missing); got.Pool == "" || got.Kind != "unknown" || got.Name != "" || got.Country != "" {
		t.Fatalf("fabricated observation: %+v", got)
	}
	for _, g := range []string{"by-flow", "cycle", "secret://value"} {
		if got := w.current(g, live(a), missing); got.Kind != "unknown" || got.Name != "" {
			t.Fatalf("%s: %+v", g, got)
		}
	}
}

func TestServicePoolCountryComesFromBuiltinIdentity(t *testing.T) {
	customID := strings.Repeat("c", 64)
	p := profile{pools: []MultiPool{{ID: customID, PoolSpec: PoolSpec{Name: "NL"}}}}
	w := newWorkerSnapshot(p, nil)
	for _, tt := range []struct{ id, country string }{{customID, ""}, {scopeHash("country:NL"), "NL"}} {
		tag := nodePrefix + tt.id
		live := map[string]selector{tag: {Type: "Selector"}}
		got := w.current(tag, live, nil)
		if got.Pool != "NL" || got.PoolCountry != tt.country {
			t.Fatalf("pool %s: got %+v, want country %q", tt.id, got, tt.country)
		}
	}
}

func TestConditionalCardsFollowActiveVPNBranch(t *testing.T) {
	endpoint := "Oslo"
	main := cardPrefix + defaultID
	own := cardPrefix + "openai-inherited"
	rules := []liveRule{{Type: "DomainSuffix", Payload: "fixture.test", Proxy: own}, {Type: "RuleSet", Payload: refilterSites, Proxy: main}, {Type: "Match", Proxy: "DIRECT"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proxies":
			json.NewEncoder(w).Encode(map[string]interface{}{"proxies": map[string]selector{main: {Type: "Selector", Now: "Fast"}, "Fast": {Type: "URLTest", Now: endpoint}, endpoint: {Type: "Vless"}, own: {Type: "Selector", Now: "DIRECT"}, "DIRECT": {Type: "Direct"}}})
		case "/configs":
			json.NewEncoder(w).Encode(map[string]string{"mode": "rule"})
		case "/rules":
			json.NewEncoder(w).Encode(map[string]interface{}{"rules": rules})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	hash := strings.Repeat("c", 64)
	body, err := json.Marshal(map[string]interface{}{"mode": "rule", "secret": "fixture", "external-controller": strings.TrimPrefix(server.URL, "http://"),
		stateKey: map[string]string{}, refilterKey: map[string]interface{}{"enabled": true, "domain_behavior": "domain", "site_hash": hash, "ip_hash": hash, "domains": 1, "prefixes": 1},
		"rules": []string{"DOMAIN-SUFFIX,fixture.test," + own, "RULE-SET," + refilterSites + "," + main, "MATCH,DIRECT"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return nil })
	for _, want := range []string{"Oslo", "Stockholm"} {
		endpoint = want
		view, err := c.View(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		matched := 0
		for _, s := range view.Services {
			switch s.ID {
			case "youtube":
				matched++
				if s.InheritedRoute.Kind != "conditional" || s.CurrentRoute == nil || s.CurrentRoute.Kind != "server" || s.CurrentRoute.Name != want || s.CurrentRoute.Pool != "Fast" {
					t.Fatalf("incorrect Re:filter VPN branch: %+v", s)
				}
			case "openai":
				matched++
				if s.InheritedRoute.Kind != "conditional" || s.CurrentRoute == nil || s.CurrentRoute.Kind != "direct" {
					t.Fatalf("conditional fallback ignored: %+v", s)
				}
			}
		}
		if matched != 2 {
			t.Fatal("missing fixture cards")
		}
	}
	rules[1].Extra.Disabled = true
	view, err := c.View(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range view.Services {
		if s.ID == "youtube" && s.CurrentRoute != nil {
			t.Fatal("disabled VPN rule reported as active")
		}
	}
}
