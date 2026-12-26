package cardcontroller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/xkeen"
)

func TestDomainPlanRenderedRoutes(t *testing.T) {
	dir := t.TempDir()
	for _, global := range []bool{false, true} {
		a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
		worker := func(key string, port int) cardEndpoint {
			return cardEndpoint{name: nodePrefix + key, CardProxy: xkeen.CardProxy{Port: port, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Fingerprint: strings.Repeat("c", 64)},
				listener: routeListener{Name: serviceListenerName(key), Node: nodePrefix + key, Port: port + 100, Password: fixtureEntrancePassword}}
		}
		p := profile{doc: map[string]any{
			protectedRoutingKey: protectedModeFixture(t), serviceListsKey: analyticsSnapshot(t, dir),
			"rules": []any{"DOMAIN,allowed.collector.fixture,DIRECT", "DOMAIN,elsewhere.test,DIRECT", "IP-CIDR,192.0.2.0/24,DIRECT,no-resolve", "MATCH,DIRECT"},
		}, assigned: map[string]string{defaultID: a, "analytics": b, "google": a, "youtube": b}, isp: ISPSettings{AllTraffic: global, IndividualModes: true, KillSwitch: true, Host: "192.0.2.1", Port: 1080, Protocol: "socks5", Generation: "test", Services: map[string]bool{"analytics": !global, "youtube": false}}}
		if _, err := render(&p, cardCatalogForTest(t), map[string]cardEndpoint{a: worker(a, 10001), b: worker(b, 10002)}, true); err != nil {
			t.Fatal(err)
		}
		plan, err := (&lanDNSAssets{}).compile(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		defer plan.close()
		for h, want := range map[string]string{"a.collector.fixture": cardPrefix + "analytics", "allowed.collector.fixture": dnsLocal, "elsewhere.test": dnsLocal, "unrelated.fixture": cardPrefix + defaultID, "youtube.com": cardPrefix + "youtube"} {
			if got := plan.target(h); got != want {
				t.Errorf("global %v %s %q want %q first=%v", global, h, got, want, plan.first(h).description)
			}
		}
		if (plan.paths[cardPrefix+"analytics"].kind == landns.Proxy) == global || plan.paths[cardPrefix+"youtube"].kind != landns.VPN {
			t.Fatal("wrong proxy selection")
		}
	}
}
func TestDomainTreeExcludesIPOnlyBranches(t *testing.T) {
	rules := []string{allOf("DOMAIN-SUFFIX,example.com", "NOT,((OR,((DOMAIN,skip.example.com),(IP-CIDR,192.0.2.0/24,no-resolve))))") + ",card", "DOMAIN,skip.example.com,REJECT", "DOMAIN-REGEX," + xkeen.PatternRegex("*.static.test") + ",DIRECT", "MATCH,general"}
	p := lanDNSPlan{fallback: "general", rules: domainIndex{}.project(rules, func(tag string) string { return tag })}
	for h, w := range map[string]string{"skip.example.com": "REJECT", "a.example.com": "card", "a.static.test": "DIRECT", "other.test": "general"} {
		if p.target(h) != w {
			t.Fatal(h, p.target(h))
		}
	}
	for _, bad := range []string{"AND,((DOMAIN,a.test)", "NOT,((DOMAIN,x),(DOMAIN,y))", "AND,()"} {
		if parseCondition(bad, 0).kind != "" {
			t.Fatal("accepted malformed predicate")
		}
	}
}
func TestInspectOnlyLiveLocalFlows(t *testing.T) {
	for _, bad := range []string{"http://a.test", "a.test:443", "x@y.com", "127.0.0.1", "a.test/path", ""} {
		if inspectName(bad) != "" {
			t.Fatal(bad)
		}
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"connections": []any{map[string]any{"chains": []string{"DIRECT"}, "start": time.Now(), "metadata": map[string]any{"sourceIP": "192.168.0.2", "host": "a.test"}}}})
	}))
	defer api.Close()
	path := filepath.Join(t.TempDir(), "policy")
	raw, _ := json.Marshal(map[string]any{"mode": "rule", "external-controller": strings.TrimPrefix(api.URL, "http://"), "secret": "fixture-only", "rules": []string{"DOMAIN,a.test,DIRECT", "MATCH,DIRECT"}})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, filepath.Dir(path), xkeen.Runtime{}, nil)
	for _, host := range []string{"a.test", "other.test"} {
		v, err := c.InspectRoute(t.Context(), host)
		if err != nil || (v.Observed != "") != (host == "a.test") {
			t.Fatal(err, v)
		}
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "192.168.") || strings.Contains(string(b), "fixture-only") {
			t.Fatal("sensitive data")
		}
	}
}

func TestLegacyDatagramTransitionIsNarrow(t *testing.T) {
	var v connectionTracker
	now := time.Now()
	v.Metadata.Network = "udp"
	v.Metadata.DestinationIP = "192.0.2.100"
	for _, port := range []string{"443", "8443", "3478", "53"} {
		v.Metadata.DestinationPort = port
		if obsoleteDatagram(v, now) != (port == "443" || port == "8443") {
			t.Fatal(port)
		}
	}
	v.Metadata.DestinationPort = "443"
	for _, ip := range []string{"127.0.0.1", "::1", "192.168.0.1", "fd00::1"} {
		v.Metadata.DestinationIP = ip
		if obsoleteDatagram(v, now) {
			t.Fatal(ip)
		}
	}
	v.Metadata.DestinationIP = "192.0.2.100"
	v.Metadata.Network = "tcp"
	if obsoleteDatagram(v, now) {
		t.Fatal("TCP")
	}
	v.Metadata.Network = "udp"
	v.Start = now.Add(time.Second)
	if obsoleteDatagram(v, now) {
		t.Fatal("new session")
	}
}
