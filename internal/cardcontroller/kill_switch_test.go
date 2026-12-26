package cardcontroller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestKillSwitchRealMihomoPolicy(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	port := func() *net.TCPAddr {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := listener.Addr().(*net.TCPAddr)
		listener.Close()
		return addr
	}
	var hits atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "received-direct")
	}))
	defer dest.Close()
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer health.Close()
	api, client, dead := port(), port(), port()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg := map[string]interface{}{
		"mode": "rule", "mixed-port": client.Port, "external-controller": api.String(), "secret": "fixture-password",
		"proxies": []interface{}{map[string]interface{}{"type": "http", "name": "Dead", "server": "127.0.0.1", "port": dead.Port}},
		"proxy-groups": []interface{}{
			map[string]interface{}{"type": "fallback", "name": "Inner", "proxies": []string{"Dead", "DIRECT"}, "url": health.URL, "interval": 60, "lazy": false},
			map[string]interface{}{"type": "url-test", "name": "Outer", "proxies": []string{"Inner"}, "url": health.URL, "interval": 60},
			map[string]interface{}{"type": "select", "name": "ChatGPT", "proxies": []string{"Outer", "DIRECT"}},
		},
		"rules": []string{"DST-PORT," + portOf(dest.Listener.Addr()) + ",ChatGPT", "MATCH,DIRECT"},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreMihomo}, func() []models.Server { return nil })
	c.probeURL = health.URL
	c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", path).Run()
	}
	p, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	for !p.api.ruleMode(ctx) {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(20 * time.Millisecond)
	}
	proxy, _ := url.Parse("http://" + client.String())
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	hc := &http.Client{Transport: tr, Timeout: time.Second}
	received := func() bool {
		response, err := hc.Get(dest.URL)
		if err != nil {
			return false
		}
		defer response.Body.Close()
		raw, _ := io.ReadAll(response.Body)
		return string(raw) == "received-direct"
	}
	desired := true
	set := func(flag *bool, id, mode string) {
		t.Helper()
		if _, err := c.SetKillSwitch(ctx, flag, id, mode); err != nil {
			t.Fatal(err)
		}
	}
	waitDirect := func() {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for !received() {
			if time.Now().After(deadline) {
				t.Fatal("direct fallback did not deliver")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	reject := func() {
		t.Helper()
		before := hits.Load()
		if received() || hits.Load() != before {
			t.Fatal("protected request reached the direct destination")
		}
	}
	// Strict routing against a real core: protection can not be switched off,
	// globally or for the card, and the dead VPN never leads to DIRECT.
	// The fixture starts as the owner's unmanaged profile; let the panel
	// render it once, then try to weaken it.
	set(&desired, "", "")
	reject()
	desired = false
	if _, err := c.SetKillSwitch(ctx, &desired, "", ""); !errors.Is(err, errProtectionAlwaysOn) {
		t.Fatal("global protection was switched off", err)
	}
	reject()
	initial, err := c.KillSwitch()
	if err != nil || !initial.Enabled || !initial.Protects("openai") {
		t.Fatalf("initial card policy: %+v, %v", initial, err)
	}
	desired = true
	set(&desired, "", "")
	live, err := p.api.selectors(ctx)
	if err != nil || strings.Join(live["Inner"].All, ",") != "Dead" {
		t.Fatalf("unsafe automatic members: %+v %v", live["Inner"], err)
	}
	reject()
	// The owner's own selector switched to DIRECT is the owner's route.
	if err := p.api.request(ctx, "PUT", "/proxies/ChatGPT", map[string]string{"name": "DIRECT"}, nil); err != nil {
		t.Fatal(err)
	}
	waitDirect()
	if err := p.api.request(ctx, "PUT", "/proxies/ChatGPT", map[string]string{"name": "Outer"}, nil); err != nil {
		t.Fatal(err)
	}
	reject()
	if _, err := c.SetKillSwitch(ctx, nil, "openai", "off"); !errors.Is(err, errProtectionAlwaysOn) {
		t.Fatal("card protection was switched off", err)
	}
	reject()
	set(nil, "openai", "inherit")
	reject()
	if c.CheckCoreInterruption() == nil {
		t.Fatal("protection allowed removal of interception")
	}
	policy, err := c.KillSwitch()
	if err != nil || !policy.Protects("openai") || !policy.Protects("claude") {
		t.Fatalf("protection weakened: %+v, %v", policy, err)
	}
}

func TestKillSwitchRefilterConditionalRuleIsAccepted(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	hash := strings.Repeat("a", 64)
	doc := map[string]interface{}{
		"mode":         "rule",
		"proxies":      []interface{}{map[string]interface{}{"name": "FixtureVPN", "type": "http", "server": "127.0.0.1", "port": 1}},
		"rules":        []interface{}{"IP-CIDR,203.0.113.0/25,ChatGPT,no-resolve", "MATCH,FixtureVPN"},
		"proxy-groups": []interface{}{map[string]interface{}{"name": "ChatGPT", "type": "select", "proxies": []string{"FixtureVPN"}}},
		refilterKey:    map[string]interface{}{"enabled": true, "domain_behavior": "domain", "site_hash": hash, "ip_hash": hash, "domains": 1, "prefixes": 1},
		killSwitchKey:  map[string]interface{}{"enabled": true, "services": map[string]interface{}{"openai": "off"}},
	}
	p := profile{doc: doc, assigned: map[string]string{}}
	card := xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: "openai", Domains: []string{"domain:example.invalid"}}}
	if _, err := render(&p, []xkeen.ServiceRouteView{card}, nil, true); err != nil {
		t.Fatal(err)
	}
	// Strict routing: a legacy per-card "off" no longer creates a conditional
	// override; the unassigned card simply follows Re:filter like the others.
	rules := namesOf(doc["rules"])
	for _, rule := range rules {
		if strings.Contains(rule, cardPrefix+"openai-inherited") {
			t.Fatalf("legacy kill switch override still rendered: %q", rule)
		}
	}
	if !slices.Contains(rules, "DOMAIN-REGEX,.+,"+cardPrefix+"direct") {
		t.Fatal("Re:filter named-direct boundary disappeared")
	}
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, contents := range map[string]string{refilterSites: "+.example.invalid\n", refilterIPs: "203.0.113.0/24\n"} {
		if err := os.WriteFile(filepath.Join(dir, refilterPath(name, hash)), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(core, "-t", "-d", dir, "-f", path).CombinedOutput()
	if err != nil || bytes.Contains(output, []byte("error")) {
		t.Fatalf("conditional routing rule rejected: %s", output)
	}
}

func TestKillSwitchCardDefaultsKeepOwnerDestinations(t *testing.T) {
	card := func(id, domain string) xkeen.ServiceRouteView {
		return xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + domain}}}
	}
	services := []xkeen.ServiceRouteView{card("youtube", "video.example"), card("google", "example"), card("openai", "chat.test")}
	owner := []interface{}{"DOMAIN,other.test,VPN1", "DOMAIN,local.example,DIRECT", "DOMAIN,blocked.example,REJECT", "DOMAIN-SUFFIX,example,VPN2", "MATCH,VPN1"}
	doc := map[string]interface{}{
		"mode": "rule", "rules": owner,
		"proxies": []interface{}{
			map[string]interface{}{"name": "VPN1", "type": "http", "server": "127.0.0.1", "port": 1},
			map[string]interface{}{"name": "VPN2", "type": "http", "server": "127.0.0.1", "port": 2},
		},
		killSwitchKey: map[string]interface{}{"enabled": false, "services": map[string]interface{}{"youtube": "inherit"}},
	}
	p := profile{doc: doc, assigned: map[string]string{}}
	expected, err := render(&p, services, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	// Strict routing: the stored legacy "off" is ignored. The owner's DIRECT
	// and REJECT keep their place, and every VPN rule of the owner is followed
	// by the managed reject terminal, so a failed VPN never reaches DIRECT.
	_ = expected
	rules := namesOf(doc["rules"])
	ownerDirect := slices.Index(rules, "DOMAIN,local.example,DIRECT")
	ownerBlock := slices.Index(rules, "DOMAIN,blocked.example,REJECT")
	vpn2 := slices.Index(rules, "DOMAIN-SUFFIX,example,VPN2")
	match := slices.Index(rules, "MATCH,VPN1")
	if ownerDirect < 0 || ownerBlock < ownerDirect || vpn2 <= ownerBlock || match <= vpn2 {
		t.Fatalf("owner destination or ordering changed: %v", rules)
	}
	if rules[vpn2+1] != "DOMAIN-SUFFIX,example,"+cardPrefix+"reject" || rules[match+1] != "MATCH,"+cardPrefix+"reject" {
		t.Fatalf("owner VPN rule can fall through to a later DIRECT: %v", rules)
	}
	for _, raw := range list(doc["proxy-groups"]) {
		g := object(raw)
		if str(g["type"]) == "fallback" || slices.Contains(namesOf(g["proxies"]), "DIRECT") && str(g["name"]) != cardPrefix+"direct" {
			t.Fatalf("a managed group can fall back to DIRECT: %v", g)
		}
	}
	// Repeated rendering must not duplicate managed rules or groups.
	raw, _ := json.Marshal(doc)
	var second map[string]interface{}
	if err := json.Unmarshal(raw, &second); err != nil {
		t.Fatal(err)
	}
	p.doc = second
	if _, err = render(&p, services, nil, true); err != nil {
		t.Fatal(err)
	}
	again, _ := json.Marshal(second)
	if !bytes.Equal(raw, again) {
		t.Fatal("second render changed stable policy")
	}
	if core := os.Getenv("MIHOMO_TEST_BINARY"); core != "" {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(core, "-t", "-d", dir, "-f", path).CombinedOutput(); err != nil || bytes.Contains(out, []byte("error")) {
			t.Fatalf("strict inline rules rejected: %s", out)
		}
	}
}

func TestKillSwitchLegacyFallbackSockets(t *testing.T) {
	fallback := failoverName("native", "VPN")
	var closed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			closed = append(closed, strings.TrimPrefix(r.URL.Path, "/connections/"))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fmt.Fprintf(w, `{"connections":[
			{"id":"leak","chains":["DIRECT","%s"],"metadata":{"host":"chatgpt.com"}},
			{"id":"relaxed","chains":["DIRECT","%s"],"metadata":{"host":"youtube.com"}},
			{"id":"ordinary","chains":["DIRECT","%s"],"metadata":{"host":"example.test"}},
			{"id":"udp-ip","chains":["DIRECT","XKP-card-direct"],"rule":"DstPort","rulePayload":"8443"},
			{"id":"udp-registered","chains":["DIRECT","XKP-card-direct"],"rule":"RuleSet","rulePayload":"XKP-refilter-domains","metadata":{"host":"chatgpt.com"}},
			{"id":"manual-direct","chains":["DIRECT"],"metadata":{"host":"chatgpt.com"}}]}`, fallback, fallback, fallback)
	}))
	defer srv.Close()
	doc := map[string]interface{}{
		killSwitchKey: map[string]interface{}{"enabled": false, "services": map[string]interface{}{"youtube": "inherit"}},
		"rules":       []string{"DST-PORT,8443,ChatGPT", "MATCH,DIRECT"},
	}
	api := coreAPI{base: srv.URL, client: srv.Client()}
	check := func(want ...string) {
		t.Helper()
		closed = nil
		if !(&Controller{}).drainObsoleteFallback(context.Background(), api, map[string]string{fallback: "VPN", cardPrefix + "direct": "DIRECT"}, doc) || !slices.Equal(closed, want) {
			t.Fatalf("unexpected closed sockets %v", closed)
		}
	}
	// Strict routing: the stored "off" is ignored, so a known service's
	// socket left on an old DIRECT fallback ("relaxed") is closed too.
	// Unidentified traffic and the owner's own DIRECT are not touched here.
	check("leak", "relaxed", "udp-ip", "udp-registered")
	doc[refilterKey] = map[string]interface{}{"enabled": true}
	check("leak", "relaxed", "udp-registered")
	doc["rules"] = []string{"RULE-SET," + refilterSites + ",DIRECT", "MATCH,DIRECT"}
	check("leak", "relaxed")
}
