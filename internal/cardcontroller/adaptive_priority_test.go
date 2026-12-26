package cardcontroller

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

func TestLegacyQUICProtectedPriority(t *testing.T) {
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
	// The IPv6 refusal (default mode) comes first, then the QUIC rules.
	strict := build()
	if ipv6 := ipv6BlockRules(p.doc); !slices.Equal(strict[:len(ipv6)], ipv6) {
		t.Fatal(strict)
	} else {
		strict = strict[len(ipv6):]
	}
	local := localDatagramRules(p.doc, cardPrefix+"direct")
	guards := datagramGuards()
	if !slices.Equal(strict[:len(local)], local) || !slices.Equal(strict[len(local):len(local)+2], guards) {
		t.Fatal(strict)
	}
	p.doc[adaptiveQUICKey] = true
	object(object(p.doc["sniffer"])["sniff"])["QUIC"] = map[string]any{"ports": []any{443, 8443}}
	if !slices.Equal(build()[len(ipv6BlockRules(p.doc)):], strict) || p.doc[adaptiveQUICKey] != nil || object(object(p.doc["sniffer"])["sniff"])["QUIC"] != nil {
		t.Fatal("migration")
	}
	for _, rule := range []string{domain, subnet, "DOMAIN,service.test," + cardPrefix + "github", "GEOSITE,category-ru," + cardPrefix + "direct", "GEOIP,RU," + cardPrefix + "direct,no-resolve"} {
		if slices.Index(strict, rule) < len(local)+2 {
			t.Fatal(rule)
		}
	}
	if !slices.Equal(build()[len(ipv6BlockRules(p.doc)):], strict) {
		t.Fatal("idempotence")
	}
}

func TestUDPTransitionChecksRenderedAndDecodedRules(t *testing.T) {
	guards := datagramGuards()
	for _, rules := range []any{guards, []any{guards[0], guards[1]}} {
		doc := map[string]any{"rules": rules}
		live := []liveRule{{Proxy: quicGuardGroup}, {Proxy: quicGuardGroup}}
		if !activeRulesMatch(live, doc) {
			t.Errorf("rejected matching %T", rules)
		}
		live[1].Extra.Disabled = true
		if activeRulesMatch(live, doc) {
			t.Errorf("ignored disabled guard in %T", rules)
		}
		live[1].Extra.Disabled = false
		live[0].Proxy = "DIRECT"
		if activeRulesMatch(live, doc) || activeRulesMatch(live[:1], doc) {
			t.Errorf("ignored wrong target in %T", rules)
		}
	}
}
