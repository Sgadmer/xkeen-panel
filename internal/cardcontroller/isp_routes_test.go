package cardcontroller

import (
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

func TestISPCardRoutingAndNativeGuards(t *testing.T) {
	key := strings.Repeat("a", 64)
	vpn := nodePrefix + key
	peer := map[string]cardEndpoint{key: {name: vpn, CardProxy: xkeen.CardProxy{Port: 12345}}}
	cards := []xkeen.ServiceRouteView{}
	for _, id := range []string{"claude", "openai", "steam", "analytics"} {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + id + ".example"}}})
	}
	testProfile := func() profile {
		return profile{
			assigned: map[string]string{"claude": key, "openai": key, "steam": directTarget, "analytics": key},
			isp: ISPSettings{Protocol: "socks5", Host: "192.0.2.15", Port: 10000, Generation: strings.Repeat("f", 32),
				Username: "synthetic-user", Password: "synthetic-password", KillSwitch: true, Services: map[string]bool{"claude": true, "steam": true}},
			doc: map[string]interface{}{
				"proxies":     []interface{}{map[string]interface{}{"name": "NativeVPN", "type": "vless"}},
				"rules":       []interface{}{"DOMAIN,home.example,DIRECT", "DOMAIN,stop.example,REJECT", "MATCH,NativeVPN"},
				"listeners":   []interface{}{map[string]interface{}{"name": serviceInbound("claude"), "proxy": dedicatedGroup("claude")}},
				killSwitchKey: map[string]interface{}{"enabled": false, "services": map[string]interface{}{"claude": "off"}},
			},
		}
	}
	p := testProfile()
	want, err := render(&p, cards, peer, true)
	if err != nil {
		t.Fatal(err)
	}
	isp := want[cardPrefix+"claude"]
	if !strings.HasPrefix(isp, ispNodePrefix) || p.firstHop(isp) != vpn || want[dedicatedGroup("claude")] != isp {
		t.Fatalf("incorrect Claude chain: %#v", want)
	}
	if want[cardPrefix+"openai"] != vpn || want[cardPrefix+"steam"] != "DIRECT" {
		t.Fatal("an unrelated card or owner DIRECT moved")
	}
	rules := namesOf(p.doc["rules"])
	i := slices.Index(rules, "DOMAIN-SUFFIX,claude.example,"+cardPrefix+"claude")
	if i < 0 || rules[i+1] != "DOMAIN-SUFFIX,claude.example,"+cardPrefix+"reject" {
		t.Fatal("a failed or unsupported protocol can escape the ISP")
	}
	if !slices.Contains(rules, "DOMAIN,home.example,DIRECT") || !slices.Contains(rules, "DOMAIN,stop.example,REJECT") {
		t.Fatal("owner exception or block disappeared")
	}
	p = testProfile()
	p.isp.KillSwitch = false
	want, err = render(&p, cards, peer, true)
	if err != nil {
		t.Fatal(err)
	}
	// Strict routing: even a legacy "kill switch off" exit never gets a
	// "proxy, then VPN only" reserve group; the card uses the proxy chain only.
	if got := want[cardPrefix+"claude"]; got != isp {
		t.Fatalf("VPN + proxy card got a reserve: %q", got)
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		if strings.HasPrefix(str(g["name"]), ispFallbackPrefix) || str(g["type"]) == "fallback" {
			t.Fatalf("reserve or fallback group generated: %v", g)
		}
	}
	p = testProfile()
	p.isp.AllTraffic = true
	want, err = render(&p, cards, peer, true)
	if err != nil {
		t.Fatal(err)
	}
	native := str(p.ispAdapter("NativeVPN")["name"])
	if want[ispTag(ispNativePrefix, "NativeVPN", native)] != native || want[cardPrefix+"analytics"] != isp || want[cardPrefix+"steam"] != "DIRECT" {
		t.Fatalf("global scope mismatch: %v", want)
	}
	p = testProfile()
	p.isp.AllTraffic = true
	p.doc["proxy-groups"] = []interface{}{map[string]interface{}{"name": "Mixed", "type": "select", "proxies": []string{"NativeVPN", "DIRECT"}}}
	p.doc["rules"] = []interface{}{"MATCH,Mixed"}
	if _, err := render(&p, cards, peer, true); err == nil {
		t.Fatal("native selector can open a bare path to the ISP")
	}
}
