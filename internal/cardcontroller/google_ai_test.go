package cardcontroller

import (
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/xkeen"
)

func TestGoogleAIFirstRouteIsNeverWeakerThanGoogle(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	individual := func(services map[string]bool) ISPSettings {
		return ISPSettings{Host: "192.0.2.15", Protocol: "socks5", Port: 1080, IndividualModes: true, Services: services}
	}
	for _, tc := range []struct {
		name       string
		ai, google string
		isp        ISPSettings
		auto       bool
		want       string
		proxied    bool
	}{
		{"follows AI with its proxy", a, b, individual(map[string]bool{"ai": true}), true, a, true},
		{"follows AI, both VPN only", a, b, individual(map[string]bool{"ai": false, "google": false}), true, a, false},
		{"AI direct, Google VPN", directTarget, b, individual(map[string]bool{"google": false}), true, b, false},
		{"AI without the proxy, Google with it", a, b, individual(map[string]bool{"ai": false, "google": true}), true, b, true},
		{"AI VPN, Google direct", a, directTarget, individual(map[string]bool{"ai": true}), true, a, true},
		{"both direct stay direct", directTarget, directTarget, individual(nil), true, directTarget, false},
		{"no cards yet", "", "", individual(nil), true, allPoolID, false},
		{"owner's own rules", a, "", individual(nil), false, "", false},
		{"old common flag covers it", a, b, ISPSettings{Host: "192.0.2.15", DefaultServices: true}, true, a, true},
		{"old profile, AI excepted", a, b, ISPSettings{Host: "192.0.2.15", DefaultServices: true, Services: map[string]bool{"ai": false}}, true, b, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := profile{assigned: map[string]string{}, isp: tc.isp, doc: map[string]interface{}{ispKey: tc.isp}}
			if tc.auto {
				p.doc[serviceAutoKey] = true
			}
			for id, key := range map[string]string{"ai": tc.ai, "google": tc.google} {
				if key != "" {
					p.assigned[id] = key
				}
			}
			p.adoptGoogleAI()
			if p.assigned[googleAICard] != tc.want {
				t.Fatalf("route %q, want %q", p.assigned[googleAICard], tc.want)
			}
			stored := p.doc[ispKey].(ISPSettings)
			if tc.want != "" && tc.want != directTarget && (p.isp.usesProxy(googleAICard) != tc.proxied || stored.usesProxy(googleAICard) != tc.proxied) {
				t.Fatalf("proxy %v (stored %v), want %v", p.isp.usesProxy(googleAICard), stored.usesProxy(googleAICard), tc.proxied)
			}
			// Later the card is the owner's: nothing changes it again.
			p.assigned[googleAICard] = b
			p.adoptGoogleAI()
			if p.assigned[googleAICard] != b {
				t.Fatal("a chosen route was replaced")
			}
		})
	}
	switching := profile{assigned: map[string]string{"ai": a, "google": b}, switching: &exitTransition{}, doc: map[string]interface{}{serviceAutoKey: true}}
	if switching.adoptGoogleAI(); switching.assigned[googleAICard] != "" {
		t.Fatal("a route was given while the proxy is being replaced")
	}
}

func TestGoogleAIRulesPrecedeGoogle(t *testing.T) {
	services := cardCatalogForTest(t)
	ai, google := strings.Repeat("a", 64), strings.Repeat("b", 64)
	p := profile{assigned: map[string]string{}, doc: map[string]interface{}{
		serviceAutoKey: true,
		"proxies":      []interface{}{map[string]interface{}{"name": "Base", "type": "vless"}},
		"rules":        []interface{}{"DOMAIN-SUFFIX,habr.com,DIRECT", "GEOSITE,google,Google", "MATCH,Base"},
	}}
	for _, s := range services {
		p.assigned[s.ID] = google
	}
	p.assigned[googleAICard], p.assigned["steam"] = ai, directTarget
	expected, err := render(&p, services, map[string]cardEndpoint{ai: {name: nodePrefix + ai}, google: {name: nodePrefix + google}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if expected[cardPrefix+googleAICard] != nodePrefix+ai || expected[cardPrefix+"google"] != nodePrefix+google {
		t.Fatalf("routes %v", expected)
	}
	rules := namesOf(p.doc["rules"])
	broad := slices.IndexFunc(rules, func(r string) bool { return strings.HasSuffix(r, ","+cardPrefix+"google") })
	hosts := xkeen.ServiceSuffixes(googleAICard)
	if broad < 0 || len(hosts) == 0 {
		t.Fatal("no Google rules")
	}
	for _, host := range hosts {
		at := slices.Index(rules, "DOMAIN-SUFFIX,"+host+","+cardPrefix+googleAICard)
		if at < 0 || at >= broad {
			t.Fatalf("%s at %d must precede Google at %d", host, at, broad)
		}
		if at+1 >= len(rules) || rules[at+1] != "DOMAIN-SUFFIX,"+host+",REJECT" && !strings.HasPrefix(rules[at+1], "DOMAIN-SUFFIX,"+host+","+cardPrefix) {
			t.Fatalf("%s has no closing block after its route: %q", host, rules[at+1])
		}
		if xkeen.ServiceForHost(host) != googleAICard {
			t.Fatalf("%s is shown as %s", host, xkeen.ServiceForHost(host))
		}
	}
	for host, want := range map[string]string{"www.google.com": "google", "www.gstatic.com": "google", "gemini.google.com": "ai", "youtubei.googleapis.com": "youtube"} {
		if got := xkeen.ServiceForHost(host); got != want {
			t.Fatalf("%s belongs to %s, want %s", host, got, want)
		}
	}
}

// An update on a running core: the Google card goes through the VPN only, the
// AI card also through the proxy. Sign-in follows AI, the rest of Google stays,
// a connection opened by the old rules is closed, and with the proxy gone
// sign-in is blocked instead of leaving another way.
func TestGoogleAIUpgradeOnRunningCore(t *testing.T) {
	f := newDeviceFixture(t, func(key string) string { return key }, map[string]any{
		"protocol": "socks5", "host": "192.0.2.10", "port": 1080, "generation": strings.Repeat("1", 32), "all_traffic": false, "kill_switch": true,
		"default_services": false, "individual_modes": true, "services": map[string]any{"ai": true, "google": false},
	})
	const pc = "127.0.0.2"
	expect := func(host string, want ...string) {
		t.Helper()
		if got := f.open(pc, host, 443); !slices.Equal(got, want) {
			t.Fatalf("%s came out at %q, want %q", host, got, want)
		}
	}
	// The older panel knew no such card: only Google claims the address.
	if _, err := f.c.apply(f.ctx, "", "", func(p *profile) error {
		p.assigned["google"] = p.assigned[defaultID]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	expect("accounts.google.com", "VPN accounts.google.com")
	held, _ := f.dial(pc, 1, "accounts.google.com", 443)
	defer held.Close()
	_, _ = held.Write([]byte("hello"))
	if _, err := io.ReadFull(held, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	// The AI card appears, and with it the first route of the new card.
	if _, err := f.c.apply(f.ctx, "", "", func(p *profile) error {
		p.assigned["ai"] = p.assigned[defaultID]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.Copy(io.Discard, held); err != nil {
		t.Fatalf("the old sign-in connection kept its former exit: %v", err)
	}
	expect("accounts.google.com", "OWN accounts.google.com")
	expect("www.recaptcha.net", "OWN www.recaptcha.net")
	expect("www.google.com", "VPN www.google.com")
	f.stopProxy()
	expect("accounts.google.com")
	expect("www.google.com", "VPN www.google.com")
}
