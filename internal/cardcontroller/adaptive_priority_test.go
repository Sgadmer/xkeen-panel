package cardcontroller

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

func TestAdaptiveQUICProtectedPriority(t *testing.T) {
	const domain = "DOMAIN-SUFFIX,local.test,DIRECT"
	const subnet = "IP-CIDR,192.0.2.0/24,DIRECT,no-resolve"
	const broad = "IP-CIDR,0.0.0.0/0,DIRECT,no-resolve"
	key := strings.Repeat("b", 64)
	p := profile{assigned: map[string]string{defaultID: allPoolID, "github": key}, doc: map[string]any{
		protectedRoutingKey: protectedModeFixture(t),
		"rules":             []any{domain, subnet, broad, "DST-PORT,443,DIRECT", "GEOSITE,category-ru,DIRECT", "GEOIP,RU,DIRECT,no-resolve", "MATCH,DIRECT"},
	}}
	if err := configureDomainPolicy(p.doc, true); err != nil {
		t.Fatal(err)
	}
	cards := []xkeen.ServiceRouteView{{RoutingService: xkeen.RoutingService{ID: "github", Domains: []string{"full:service.test"}}}}
	peers := map[string]cardEndpoint{key: {name: nodePrefix + key}, allPoolID: {name: nodePrefix + allPoolID + "-worker"}}
	// Re-read the serialized profile between passes just as the controller does.
	build := func() []string {
		t.Helper()
		groups, err := render(&p, cards, peers, true)
		if err != nil {
			t.Fatal(err)
		}
		if groups[quicGuardGroup] != "REJECT" || groups[serviceGuardName(defaultID)] != "REJECT" ||
			groups[cardPrefix+"github"] != nodePrefix+key || groups[cardPrefix+defaultID] != peers[allPoolID].name ||
			groups[cardPrefix+"direct"] != "DIRECT" {
			t.Fatal("unexpected service, default or guard selection")
		}
		raw, err := json.Marshal(p.doc)
		if err != nil {
			t.Fatal(err)
		}
		p.doc = nil
		if err = json.Unmarshal(raw, &p.doc); err != nil {
			t.Fatal(err)
		}
		return namesOf(p.doc["rules"])
	}
	strict := build()
	if len(strict) < 2 || strict[0] != "AND,((NETWORK,udp),(DST-PORT,443)),"+quicGuardGroup || strict[1] != "AND,((NETWORK,udp),(DST-PORT,8443)),"+quicGuardGroup {
		t.Fatal("strict guards must precede every rule")
	}
	p.doc[adaptiveQUICKey] = true
	rules := build()
	match := slices.Index(rules, "MATCH,"+cardPrefix+defaultID)
	if match < 2 || match+1 >= len(rules) || rules[match+1] != "MATCH,"+serviceGuardName(defaultID) {
		t.Fatal("missing guarded VPN default")
	}
	for i, port := range []string{"443", "8443"} {
		guard := rules[match-2+i]
		pattern, start := strings.CutPrefix(guard, "AND,((NETWORK,udp),(DST-PORT,"+port+"),(NOT,((DOMAIN-REGEX,")
		pattern, end := strings.CutSuffix(pattern, ")))),"+quicGuardGroup)
		if !start || !end {
			t.Fatalf("unclassified UDP/%s missing its guard before MATCH: %s", port, guard)
		}
		host, err := regexp.Compile(pattern)
		if err != nil || host.MatchString("") || host.MatchString("198.51.100.9") || host.MatchString("2001:db8::9") || !host.MatchString("other.test") {
			t.Fatalf("unexpected classifier for UDP/%s: %s", port, pattern)
		}
	}
	// Removing just the two guards must yield the identical ordered rules.
	if !slices.Equal(slices.Delete(slices.Clone(rules), match-2, match), strict[2:]) {
		t.Fatal("adaptive mode reordered other rules")
	}
	for _, rule := range []string{domain, subnet, "DOMAIN,service.test," + cardPrefix + "github", "GEOSITE,category-ru," + cardPrefix + "direct", "GEOIP,RU," + cardPrefix + "direct,no-resolve"} {
		if i := slices.Index(rules, rule); i < 0 || i >= match-2 {
			t.Fatalf("lost an explicit decision before the guard: %s", rule)
		}
	}
	for _, rule := range []string{broad, "DST-PORT,443,DIRECT", "MATCH,DIRECT"} {
		if i := slices.Index(rules, rule); i <= match+1 {
			t.Fatalf("a broad direct rule could receive unidentified UDP: %s", rule)
		}
	}
	if !slices.Equal(build(), rules) {
		t.Fatal("reconciliation changed adaptive rules")
	}
	delete(p.doc, adaptiveQUICKey)
	if !slices.Equal(build(), strict) {
		t.Fatal("disabling adaptive mode did not restore strict rules")
	}
	p.doc[adaptiveQUICKey] = true
	object(object(object(p.doc["sniffer"])["sniff"])["QUIC"])["ports"] = []any{443}
	if !slices.Equal(build(), strict) {
		t.Fatal("incomplete QUIC sniffer did not restore strict protection")
	}
}
