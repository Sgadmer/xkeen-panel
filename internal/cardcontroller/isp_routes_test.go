package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	reserve := want[cardPrefix+"claude"]
	if reserve != ispTag(ispFallbackPrefix, isp, vpn) || want[reserve] != isp {
		t.Fatalf("wrong reserve tag %q", reserve)
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		if str(g["name"]) == reserve && !slices.Equal(namesOf(g["proxies"]), []string{isp, vpn}) {
			t.Fatal("the reserve must be this card's VPN")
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

func TestISPRecoveryDrainsOnlyVPNReserveConnections(t *testing.T) {
	primary, first := ispNodePrefix+"sample", nodePrefix+"worker"
	reserve := ispTag(ispFallbackPrefix, primary, first)
	now := primary
	closed := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/proxies":
			json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]any{reserve: selector{Type: "Fallback", Now: now, All: []string{primary, first}}}})
		case r.Method == "DELETE":
			closed = append(closed, strings.TrimPrefix(r.URL.Path, "/connections/"))
			w.WriteHeader(http.StatusNoContent)
		default:
			json.NewEncoder(w).Encode(map[string]any{"connections": []map[string]any{
				{"id": "old", "chains": []string{first, reserve, cardPrefix + "claude"}},
				{"id": "new", "chains": []string{primary, reserve, cardPrefix + "claude"}},
				{"id": "other", "chains": []string{first, cardPrefix + "openai"}},
			}})
		}
	}))
	defer srv.Close()
	p := profile{isp: ISPSettings{Host: "192.0.2.8"}, api: coreAPI{base: srv.URL, client: srv.Client()}, doc: map[string]interface{}{"proxy-groups": []interface{}{map[string]interface{}{"name": reserve}}}}
	c := &Controller{pending: map[string]bool{}}
	c.drainRecoveredISP(context.Background(), p)
	if !slices.Equal(closed, []string{"old"}) {
		t.Fatalf("closed after recovery: %v", closed)
	}
	now = first
	c.drainRecoveredISP(context.Background(), p)
	if len(closed) != 1 {
		t.Fatalf("closed a valid reserve: %v", closed)
	}
}
