package xkeen

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"xkeen-panel/internal/models"
)

const probeFixtureUUID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

func probeFixtureServer(name string, port int) models.Server {
	return models.Server{Name: name, RawURI: fmt.Sprintf("vless://%s@127.0.0.1:%d?type=tcp", probeFixtureUUID, port)}
}

func probeFreePort(t *testing.T) int {
	t.Helper()
	port, err := freeLoopbackPort()
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// The temporary core carries nothing but the check: entrances only on
// 127.0.0.1, each with its own password and its own server, everything else
// rejected, and nothing it would download by itself.
func TestProbeCoreConfigIsSealed(t *testing.T) {
	servers := []models.Server{probeFixtureServer("a", 10001), probeFixtureServer("b", 10002),
		{Name: "mode", RawProfile: json.RawMessage(`{"outbounds":[]}`)}}
	core, err := probeMihomo{bin: "/x/mihomo"}.config(servers)
	if err != nil || core.config == nil {
		t.Fatal(err)
	}
	c := core.config
	if c["allow-lan"] != false || c["bind-address"] != "127.0.0.1" || c["mode"] != "rule" ||
		!strings.HasPrefix(c["external-controller"].(string), "127.0.0.1:") || len(core.secret) < 32 || c["secret"] != core.secret {
		t.Fatalf("core not sealed: %v", c)
	}
	if rules := c["rules"].([]string); len(rules) != 1 || rules[0] != "MATCH,REJECT" {
		t.Fatalf("rules %v", rules)
	}
	for _, key := range []string{"proxy-providers", "rule-providers", "dns", "tun", "port", "socks-port", "mixed-port", "redir-port", "tproxy-port"} {
		if _, ok := c[key]; ok {
			t.Fatalf("unexpected %s", key)
		}
	}
	if c["geo-auto-update"] != false {
		t.Fatal("geodata may be downloaded")
	}
	listeners := c["listeners"].([]interface{})
	if len(listeners) != 2 || core.entrances[2].port != 0 {
		t.Fatalf("listeners %v, entrances %v", listeners, core.entrances)
	}
	seen := map[string]bool{}
	for i, raw := range listeners {
		l := raw.(map[string]interface{})
		users := l["users"].([]interface{})
		u := users[0].(map[string]interface{})
		pass := u["password"].(string)
		if l["listen"] != "127.0.0.1" || l["type"] != "http" || l["proxy"] != "probe-"+strconv.Itoa(i) ||
			len(users) != 1 || len(pass) < 32 || seen[pass] || l["port"] != core.entrances[i].port {
			t.Fatalf("entrance %d not sealed: %v", i, l)
		}
		seen[pass] = true
	}
}

// Real cores: each kind of server gets its own verdict, the number is the
// core's own check, and the check leaves nothing behind.
func TestCheckServersMihomoRealCores(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	page := strings.Repeat("x", 64<<10)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.ServeContent(w, r, "page.js", time.Time{}, strings.NewReader(page))
	}))
	defer site.Close()
	// A link that freezes after the first kilobytes, the way blocking hits it.
	staller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(page)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(page[:10<<10]))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(30 * time.Second):
		}
	}))
	defer staller.Close()
	sitePort := site.Listener.Addr().(*net.TCPAddr).Port
	prevCheck, prevTargets := probeCheckURL, probeTargets
	probeCheckURL = site.URL + "/check"
	probeTargets = []string{site.URL + "/page.js"}
	defer func() { probeCheckURL, probeTargets = prevCheck, prevTargets }()

	good, stall, dead := probeFreePort(t), probeFreePort(t), probeFreePort(t)
	type obj = map[string]any
	loopback := []any{obj{"action": "allow", "ip": []string{"127.0.0.0/8"}}}
	inbound := func(tag string, port int) obj {
		return obj{"tag": tag, "protocol": "vless", "listen": "127.0.0.1", "port": port,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": probeFixtureUUID}}}}
	}
	cfg := obj{
		"log":      obj{"loglevel": "warning"},
		"inbounds": []obj{inbound("good", good), inbound("stall", stall)},
		"outbounds": []obj{
			{"tag": "local", "protocol": "freedom", "settings": obj{"finalRules": loopback}},
			{"tag": "freeze", "protocol": "freedom", "settings": obj{"redirect": staller.Listener.Addr().String(), "finalRules": loopback}},
		},
		"routing": obj{"rules": []obj{
			{"type": "field", "inboundTag": []string{"stall"}, "outboundTag": "freeze"},
			{"type": "field", "inboundTag": []string{"good"}, "ip": []string{"127.0.0.1/32"}, "port": sitePort, "outboundTag": "local"},
		}},
	}
	dir := t.TempDir()
	raw, _ := json.Marshal(cfg)
	path := filepath.Join(dir, "servers.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	proc := exec.CommandContext(ctx, xray, "run", "-config", path)
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Process.Kill(); _ = proc.Wait() })
	for _, port := range []int{good, stall} {
		deadline := time.Now().Add(10 * time.Second)
		for {
			if c, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond); err == nil {
				c.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("fixture server did not start")
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	servers := []models.Server{
		probeFixtureServer("good", good),
		probeFixtureServer("stall", stall),
		probeFixtureServer("dead", dead),
		{Name: "mode", RawProfile: json.RawMessage(`{"outbounds":[{"protocol":"freedom"}]}`)},
		{Name: "odd", RawURI: "vless://" + probeFixtureUUID + "@127.0.0.1:1?type=kcp"},
	}
	state := t.TempDir()
	var reported []string
	start := time.Now()
	checked, err := CheckServersMihomo(mihomo, servers, ProbeOptions{Context: ctx, StateDir: state, OnResult: func(s models.Server) { reported = append(reported, s.Name) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("checked %d servers in %v", len(servers), time.Since(start))
	byName := map[string]models.Server{}
	for _, s := range checked {
		byName[s.Name] = s
		if s.ProbeKind != "https" || s.LastChecked.IsZero() {
			t.Fatalf("%s not marked as checked: %+v", s.Name, s)
		}
	}
	if s := byName["good"]; s.Latency <= 0 || s.CheckError != "" || s.LoadError != "" {
		t.Fatalf("good: %+v", s)
	}
	if s := byName["stall"]; s.Latency <= 0 || s.LoadError != ProbeStalledError {
		t.Fatalf("stall: %+v", s)
	}
	if s := byName["dead"]; s.Latency != -1 || s.CheckError != PingNoAnswer {
		t.Fatalf("dead: %+v", s)
	}
	if s := byName["mode"]; s.Latency != -1 || s.CheckError != ErrProbeProfile {
		t.Fatalf("mode: %+v", s)
	}
	if s := byName["odd"]; s.Latency != -1 || s.CheckError != "Настройки сервера не поддерживаются" {
		t.Fatalf("odd: %+v", s)
	}
	if len(reported) != len(servers) {
		t.Fatalf("results reported for %v", reported)
	}
	if left, _ := os.ReadDir(state); len(left) != 0 {
		t.Fatalf("the check left files behind: %v", left)
	}
}

// The entrance of the temporary core answers only on 127.0.0.1 and only with
// its password.
func TestProbeEntranceOnlyLoopbackWithPassword(t *testing.T) {
	mihomo := os.Getenv("MIHOMO_TEST_BINARY")
	if mihomo == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	var lan net.IP
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil && !ip.IP.IsLoopback() && !ip.IP.IsLinkLocalUnicast() {
			lan = ip.IP
			break
		}
	}
	if lan == nil {
		t.Skip("no LAN address on this machine")
	}
	core, err := probeMihomo{bin: mihomo}.config([]models.Server{probeFixtureServer("a", probeFreePort(t))})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	data, _ := yaml.Marshal(core.config)
	conf := filepath.Join(dir, "probe.yaml")
	if err := os.WriteFile(conf, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	proc := exec.CommandContext(ctx, mihomo, "-d", dir, "-f", conf)
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Process.Kill(); _ = proc.Wait() })
	done := make(chan error, 1)
	api := probeAPI{base: "http://127.0.0.1:" + strconv.Itoa(core.controller), secret: core.secret, client: &http.Client{Timeout: 2 * time.Second}}
	if !waitProbeCore(ctx, api, core.entrances, done) {
		t.Fatal("core not ready")
	}
	port := strconv.Itoa(core.entrances[0].port)
	if c, err := net.DialTimeout("tcp4", net.JoinHostPort(lan.String(), port), time.Second); err == nil {
		c.Close()
		t.Fatalf("the entrance answers on %s", lan)
	}
	if c, err := net.DialTimeout("tcp4", net.JoinHostPort(lan.String(), strconv.Itoa(core.controller)), time.Second); err == nil {
		c.Close()
		t.Fatalf("the controller answers on %s", lan)
	}
	// The core fetched nothing by itself: no geodata or other downloads.
	time.Sleep(2 * time.Second)
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		switch name := strings.ToLower(f.Name()); {
		case name == "probe.yaml", name == "cache.db":
		default:
			t.Fatalf("the temporary core created %s", f.Name())
		}
	}
	// On 127.0.0.1 without the password: refused with 407.
	c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	buf := make([]byte, 64)
	n, _ := c.Read(buf)
	if !strings.Contains(string(buf[:n]), "407") {
		t.Fatalf("an entrance without password answered %q", buf[:n])
	}
}

// Plan 2.5: a check of 135 servers (80 working, 55 silent) takes no longer
// than the Xray check it replaces. That check measured every server at once
// with a 5 s limit, then loaded pages 16 at a time; so does this one, so the
// whole check fits in one silent round plus the page loads. Silent servers
// accept the connection and never answer, as real dead servers do. Where the
// old Xray check can run (it links its binary, which Windows refuses without
// admin rights), both are timed on the same servers. Set XKP_PROBE_BENCH=1.
func TestProbe135ServersNotSlowerThanXray(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" || os.Getenv("XKP_PROBE_BENCH") == "" {
		t.Skip("set MIHOMO_TEST_BINARY, XRAY_TEST_BINARY and XKP_PROBE_BENCH=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	page := strings.Repeat("x", 64<<10)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.ServeContent(w, r, "page.js", time.Time{}, strings.NewReader(page))
	}))
	defer site.Close()
	prevCheck, prevTargets := probeCheckURL, probeTargets
	probeCheckURL = site.URL + "/check"
	probeTargets = []string{site.URL + "/page.js"}
	defer func() { probeCheckURL, probeTargets = prevCheck, prevTargets }()
	type obj = map[string]any
	var inbounds []obj
	var servers []models.Server
	for i := range 80 {
		port := probeFreePort(t)
		inbounds = append(inbounds, obj{"tag": "in" + strconv.Itoa(i), "protocol": "vless", "listen": "127.0.0.1", "port": port,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": probeFixtureUUID}}}})
		servers = append(servers, probeFixtureServer("alive"+strconv.Itoa(i), port))
	}
	hole, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer hole.Close()
	go func() {
		var held []net.Conn
		defer func() {
			for _, c := range held {
				c.Close()
			}
		}()
		for {
			c, err := hole.Accept()
			if err != nil {
				return
			}
			held = append(held, c)
		}
	}()
	silentPort := hole.Addr().(*net.TCPAddr).Port
	for i := range 55 {
		// Distinct servers (own user ID) at the same silent address.
		servers = append(servers, models.Server{Name: "silent" + strconv.Itoa(i),
			RawURI: fmt.Sprintf("vless://aaaaaaaa-bbbb-cccc-dddd-%012d@127.0.0.1:%d?type=tcp", i, silentPort)})
	}
	cfg := obj{"log": obj{"loglevel": "warning"}, "inbounds": inbounds,
		"outbounds": []obj{{"tag": "local", "protocol": "freedom", "settings": obj{"finalRules": []any{obj{"action": "allow", "ip": []string{"127.0.0.0/8"}}}}}}}
	dir := t.TempDir()
	raw, _ := json.Marshal(cfg)
	path := filepath.Join(dir, "servers.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	proc := exec.CommandContext(ctx, xray, "run", "-config", path)
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Process.Kill(); _ = proc.Wait() })
	time.Sleep(2 * time.Second)
	count := func(checked []models.Server) (alive int) {
		for _, s := range checked {
			if s.Latency > 0 && s.LoadError == "" {
				alive++
			}
		}
		return alive
	}
	start := time.Now()
	viaMihomo, err := CheckServersMihomo(mihomo, servers, ProbeOptions{Context: ctx, StateDir: t.TempDir()})
	mihomoTime := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	viaXray, xrayErr := CheckServersHTTPS(Runtime{Core: CoreXray, CoreBin: xray}, servers, ProbeOptions{Context: ctx, StateDir: t.TempDir()})
	xrayTime := time.Since(start)
	t.Logf("135 servers: Mihomo %v (%d working), Xray %v (%d working, err %v)", mihomoTime, count(viaMihomo), xrayTime, count(viaXray), xrayErr)
	if count(viaMihomo) != 80 {
		t.Fatalf("Mihomo found %d working servers, want 80", count(viaMihomo))
	}
	for _, s := range viaMihomo[80:] {
		if s.CheckError != PingNoAnswer {
			t.Fatalf("silent server %s: %+v", s.Name, s)
		}
	}
	if limit := routerProbeTimeout + 5*time.Second; mihomoTime > limit {
		t.Fatalf("the check took %v, more than one silent round plus page loads (%v)", mihomoTime, limit)
	}
	if xrayErr == nil && count(viaXray) == 80 && mihomoTime > xrayTime+2*time.Second {
		t.Fatalf("the Mihomo check is slower: %v against %v", mihomoTime, xrayTime)
	}
}
