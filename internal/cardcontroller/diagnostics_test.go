package cardcontroller

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestConnectionUsesObservedChainAndOnlyPublicFields(t *testing.T) {
	var f connectionTracker
	err := json.Unmarshal([]byte(`{"id":"flow","metadata":{"sourceIP":"::ffff:192.0.2.2","sniffHost":"example.com","destinationIP":"192.0.2.1","destinationPort":"443","network":"tcp","inboundUser":"private"},"chains":["DIRECT","RuleGroup"],"rule":"IPCIDR","rulePayload":"192.0.2.0/24"}`), &f)
	if err != nil {
		t.Fatal(err)
	}
	row := f.project(map[string]string{"DIRECT": "Напрямую"})
	if row.Host != "example.com" || row.Device != "192.0.2.2" || row.Port != "443" || row.Rule != "IPCIDR 192.0.2.0/24" || !reflect.DeepEqual(row.Route, []string{"RuleGroup", "Напрямую"}) {
		t.Fatalf("%+v", row)
	}
	f.Metadata.Host = "https://example.com/path?token=test"
	f.Metadata.SniffHost = ""
	f.Chains = nil
	row = f.project(nil)
	if row.Host != "192.0.2.1" || len(row.Route) != 0 {
		t.Fatalf("%+v", row)
	}
	for tag, id := range map[string]string{"ChatGPT": "openai", cardPrefix + "openai-inherited": "openai", dedicatedGroup("claude"): "claude", "Other": ""} {
		f.Chains = []string{"DIRECT", tag}
		if got := f.project(nil).ServiceID; got != id {
			t.Errorf("tag %q: %q", tag, got)
		}
	}
	f.Chains = []string{"DIRECT"}
	for domain, want := range map[string]string{"API.Anthropic.com.": "claude", "chatgpt.com": "openai", "notchatgpt.com": "", "chatgpt.com.example": ""} {
		f.Metadata.Host = domain
		row = f.project(nil)
		if row.ServiceID != want || !reflect.DeepEqual(row.Route, []string{"DIRECT"}) {
			t.Errorf("incorrect service icon or route for %q", domain)
		}
	}
	f.Chains = []string{"US", cardPrefix + "google"}
	for host, want := range map[string]string{"i.ytimg.com": "youtube", "yt3.googleusercontent.com": "youtube", "youtubei.googleapis.com": "youtube", "play.googleapis.com": "google", "ytimg.com.other.test": "google"} {
		f.Metadata.Host = host
		row := f.project(map[string]string{cardPrefix + "google": "Google"})
		if row.ServiceID != want || !reflect.DeepEqual(row.Route, []string{"Google", "US"}) {
			t.Errorf("wrong service or observed route for %s: %+v", host, row)
		}
	}
}

// Every connection shows the server it actually runs through: the core
// records it as the first hop of the flow's chain, also inside a pool. A
// pool switch never rewrites what an open connection reports, and nothing is
// invented for an endpoint the panel cannot name.
func TestConnectionRowsShowEachFlowsOwnServer(t *testing.T) {
	de := poolServer("provider-1", "DE", "10001")
	de.Name, de.SourceName = "🇩🇪 Berlin", "⭐ Provider"
	nl := poolServer("provider-2", "NL", "10002")
	nl.CountryOverride = "BE"
	composite := models.Server{Name: "Auto provider", RawProfile: json.RawMessage(`{"outbounds":[{"protocol":"freedom","tag":"direct"}]}`)}
	servers := []models.Server{de, nl, composite}
	c := &Controller{catalog: func() []models.Server { return servers }}
	group := nodePrefix + allPoolID
	a, b := nodePrefix+xkeen.ServiceTargetID(de), nodePrefix+xkeen.ServiceTargetID(nl)
	p := profile{doc: map[string]interface{}{
		"proxies": []interface{}{
			map[string]interface{}{"name": a, "type": "vless"}, map[string]interface{}{"name": b, "type": "vless"},
			map[string]interface{}{"name": "🇳🇱 native", "type": "vless"},
		},
		"proxy-groups": []interface{}{map[string]interface{}{"name": group, "type": "select", "proxies": []string{a, b}}},
	}}
	flows := []connectionTracker{
		{ID: "a", Chains: []string{a, group, cardPrefix + defaultID}},
		{ID: "b", Chains: []string{b, group, cardPrefix + "youtube"}},
		{ID: "d", Chains: []string{a, cardPrefix + "github"}},
		{ID: "e", Chains: []string{"DIRECT", cardPrefix + defaultID}},
		{ID: "f", Chains: []string{"REJECT-DROP"}},
		{ID: "g", Chains: []string{nodePrefix + xkeen.ServiceTargetID(composite)}},
		{ID: "h", Chains: []string{"🇳🇱 native", "auto"}},
		{ID: "i", Chains: []string{nodePrefix + strings.Repeat("f", 64), group}},
	}
	rows := c.connectionRows(context.Background(), p, flows)
	byID := map[string]Connection{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	berlin := ConnectionExit{Kind: "server", Name: de.Name, Source: de.SourceName, Country: "DE"}
	pooled := berlin
	pooled.ViaPool = true
	if byID["a"].Exit != pooled || byID["a"].PoolCurrent != nil {
		t.Fatalf("a pool flow must show its own server: %+v", byID["a"])
	}
	if got := byID["b"].Exit; got.Kind != "server" || got.Country != "BE" || !got.ViaPool {
		t.Fatalf("two flows of one pool on different servers: %+v", got)
	}
	if byID["d"].Exit != berlin {
		t.Fatalf("a server chosen alone is not a pool: %+v", byID["d"].Exit)
	}
	if byID["e"].Exit.Kind != "direct" || byID["f"].Exit.Kind != "reject" || byID["g"].Exit.Kind != "unresolved" ||
		byID["h"].Exit.Name != "🇳🇱 native" || byID["h"].Exit.Kind != "server" || byID["i"].Exit.Kind != "unresolved" {
		t.Fatalf("unexpected projected exits: %+v", rows)
	}
}

func TestDiagnosticCatalogProtectsConflictingAliases(t *testing.T) {
	first := poolServer("A", "DE", "10001")
	first.SourceName = "First"
	alias := first
	alias.SourceName, alias.CountryOverride, alias.Name = "Second", "AU", "Other name"
	a := diagnosticCatalog([]models.Server{first, alias})[xkeen.ServiceTargetID(first)]
	b := diagnosticCatalog([]models.Server{alias, first})[xkeen.ServiceTargetID(first)]
	if a != b || a.Country != "" || a.Source != "" || a.Name == alias.Name || a.Name == first.Name || a.Kind != "server" {
		t.Fatalf("ambiguous aliases exposed a source or location: %+v, %+v", a, b)
	}
}
