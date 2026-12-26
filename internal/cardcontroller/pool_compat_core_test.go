package cardcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// 3.1/3.2 on real cores: an exit proxy that accepts only some VPN servers,
// as the owner's proxy does. The panel finds the compatible servers itself,
// carries the cards with the proxy only through them, replaces a failed
// chain with a proven reserve within seconds, pauses the cards when no
// server works and resumes them by itself. The VPN-only pool is untouched.
func TestCompatPoolRealCores(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	type obj = map[string]any
	start := func(bin, name string, config obj, args ...string) string {
		t.Helper()
		file := filepath.Join(dir, name)
		raw, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, bin, append(args, file)...)
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return file
	}
	freePort := func() int {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}

	// The exit proxy: an HTTP proxy of the fixture Xray on loopback. It is
	// reachable only through a VPN server's gate below, never from the core
	// directly: the core knows it as a documentation address.
	const proxyHost, proxyPort = "192.0.2.9", 10000
	destPort, checkPort := freePort(), freePort()
	dest := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "via-proxy")
	}))
	check := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for srv, port := range map[*httptest.Server]int{dest: destPort, check: checkPort} {
		l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			t.Fatal(err)
		}
		srv.Listener = l
		srv.Start()
		t.Cleanup(srv.Close)
	}
	exitPort := freePort()
	inbounds := []obj{{"tag": "exit", "protocol": "http", "listen": "127.0.0.1", "port": exitPort, "settings": obj{}}}
	outbounds := []obj{{"tag": "deny", "protocol": "blackhole"},
		{"tag": "exit-out", "protocol": "freedom", "settings": obj{"finalRules": xrayLoopbackAllowed}}}
	rules := []obj{{"type": "field", "inboundTag": []string{"exit"}, "ip": []string{"127.0.0.1/32"}, "port": strconv.Itoa(destPort) + "," + strconv.Itoa(checkPort), "outboundTag": "exit-out"}}

	// Four VPN servers. Each sends the proxy address to its own gate; the
	// gate passes the session to the proxy only while the test allows that
	// server: the proxy «accepts» it. Anything else a server is asked for
	// goes nowhere (blackhole): the destination is reachable only through
	// the proxy, and the proxy only through a gate.
	names := []string{"A", "B", "C", "D"}
	var allowMu sync.Mutex
	allow := map[string]bool{"C": true, "D": true}
	allowed := func(name string) bool { allowMu.Lock(); defer allowMu.Unlock(); return allow[name] }
	setAllow := func(next map[string]bool) { allowMu.Lock(); allow = next; allowMu.Unlock() }
	var sessions sync.Map // name → *atomic.Int32
	var servers []models.Server
	ids := map[string]string{}
	for i, name := range names {
		gate, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { gate.Close() })
		counter := &atomic.Int32{}
		sessions.Store(name, counter)
		go func(name string) {
			for {
				conn, err := gate.Accept()
				if err != nil {
					return
				}
				if !allowed(name) {
					conn.Close()
					continue
				}
				counter.Add(1)
				go func() {
					defer conn.Close()
					up, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(exitPort), time.Second)
					if err != nil {
						return
					}
					defer up.Close()
					go func() { _, _ = io.Copy(up, conn); up.(*net.TCPConn).CloseWrite() }()
					_, _ = io.Copy(conn, up)
				}()
			}
		}(name)
		port := freePort()
		s := poolServer(name, "DE", strconv.Itoa(port))
		// A fresh measurement, as the router's ping history has: without
		// one the speed of a server is unknown and does not rank it.
		s.ID, s.ProbeKind, s.Latency, s.LastChecked = i+1, "https", 10+i*10, time.Now()
		servers = append(servers, s)
		ids[name] = xkeen.ServiceTargetID(s)
		inbounds = append(inbounds, obj{"tag": name, "protocol": "vless", "listen": "127.0.0.1", "port": port,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}}}})
		outbounds = append(outbounds, obj{"tag": name + "-gate", "protocol": "freedom", "settings": obj{"redirect": gate.Addr().String(), "finalRules": xrayLoopbackAllowed}})
		rules = append(rules, obj{"type": "field", "network": "tcp", "inboundTag": []string{name}, "ip": []string{proxyHost + "/32"}, "port": proxyPort, "outboundTag": name + "-gate"})
	}
	start(xray, "providers.json", obj{"inbounds": inbounds, "outbounds": outbounds, "routing": obj{"domainStrategy": "AsIs", "rules": rules}}, "run", "-config")
	for _, raw := range inbounds {
		waitPort(t, raw["port"].(int))
	}

	// The pool «Все локации» holds one server (limit 1): A, the fastest.
	// Its twin searches all four.
	port := freePort()
	cfg := obj{
		"port": port, "external-controller": "127.0.0.1:" + strconv.Itoa(freePort()), "mode": "rule", "secret": "test-controller",
		"log-level": "silent", "rules": []string{"MATCH,REJECT"}, stateKey: map[string]string{defaultID: allPoolID}, autoScopeKey: allPoolID, autoLimitKey: 1,
		ispKey: obj{
			"protocol": "http", "host": proxyHost, "port": proxyPort, "generation": strings.Repeat("2", 32),
			"all_traffic": true, "kill_switch": true, "services": obj{}, "individual_modes": true, "default_services": true,
		},
	}
	previousProbe := poolProbeURL
	poolProbeURL = check.URL // the cores' own member checks stay local
	t.Cleanup(func() { poolProbeURL = previousProbe })
	path := start(mihomo, "mihomo.yaml", cfg, "-d", dir, "-f")
	rt := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}
	c := New(path, dir, rt, func() []models.Server { return servers })
	c.probeURL = check.URL
	c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, mihomo, "-t", "-d", dir, "-f", path).Run()
	}
	// The real chain check through each member's own entrance and the real
	// proxy; only the control address is local instead of the internet.
	c.probePoolExit = func(ctx context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error) {
		return checkMemberExits(ctx, routes, exit, nil, []string{check.URL})
	}
	t.Cleanup(func() { _ = xkeen.PruneCardProxies(rt, nil) })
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
	if err := c.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	twin := nodePrefix + compatPoolID(allPoolID)
	live := func() map[string]selector {
		t.Helper()
		after, err := c.read()
		if err != nil {
			t.Fatal(err)
		}
		l, err := after.api.selectors(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := live()
	exitNode := l[cardPrefix+defaultID].Now
	after, _ := c.read()
	if !strings.HasPrefix(exitNode, ispNodePrefix) || after.firstHop(exitNode) != twin {
		t.Fatalf("the proxy card does not reach the proxy through the twin: %q → %q", exitNode, after.firstHop(exitNode))
	}
	if got := l[nodePrefix+allPoolID].All; len(got) != 1 || got[0] != nodePrefix+ids["A"] {
		t.Fatalf("the VPN pool changed: %v", got)
	}
	if got := l[twin].All; len(got) != 5 || got[4] != "REJECT" {
		t.Fatalf("the twin should hold all four servers and REJECT last: %v", got)
	}
	// A brand-new twin starts on the pool's server, not on REJECT.
	if l[twin].Now != nodePrefix+ids["A"] {
		t.Fatalf("a new twin started on %q", l[twin].Now)
	}

	round := func() {
		t.Helper()
		c.poolExit.next = time.Time{} // the test runs rounds back to back
		if _, err := c.MaintainPools(ctx); err != nil {
			t.Fatal(err)
		}
	}
	waitTwin := func(want string, limit int, measure bool) time.Duration {
		t.Helper()
		begin := time.Now()
		for range limit {
			if measure {
				c.RecheckPaths()
				c.measurePaths(ctx, check.URL)
			}
			round()
			if live()[twin].Now == want {
				return time.Since(begin)
			}
		}
		t.Fatalf("the twin did not reach %q, it is on %q; verdicts %v", want, live()[twin].Now, c.poolExit.cache)
		return 0
	}
	proxy := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}), DisableKeepAlives: true}}
	fetch := func() (string, error) {
		resp, err := proxy.Get(dest.URL)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("status %d", resp.StatusCode)
		}
		return string(body), err
	}
	count := func(name string) int32 { v, _ := sessions.Load(name); return v.(*atomic.Int32).Load() }

	// 1. The panel finds the compatible servers itself and moves the twin
	// from A (refused by the proxy) to C, the fastest one that works.
	waitTwin(nodePrefix+ids["C"], 6, false)
	if body, err := fetch(); err != nil || body != "via-proxy" {
		t.Fatalf("the card with the proxy does not work through C: %q %v", body, err)
	}
	if count("A") != 0 || count("B") != 0 {
		t.Fatal("the proxy accepted a session from a refused server")
	}
	if !c.poolExit.proven(ids["D"], time.Now()) {
		t.Fatal("D is not kept as a proven reserve")
	}
	if l := live(); l[nodePrefix+allPoolID].Now != nodePrefix+ids["A"] {
		t.Fatal("the VPN-only pool followed the proxy twin")
	}

	// 2. The proxy stops accepting C. The path check sees the failure and the
	// proven reserve D takes over in the same round.
	setAllow(map[string]bool{"D": true})
	took := waitTwin(nodePrefix+ids["D"], 4, true)
	t.Logf("a failed chain was replaced by a proven reserve in %v (checks run back to back)", took.Round(time.Millisecond))
	if took > 20*time.Second {
		t.Fatalf("replacing a failed chain took %v", took)
	}
	if body, err := fetch(); err != nil || body != "via-proxy" {
		t.Fatalf("the card with the proxy does not work through D: %q %v", body, err)
	}

	// 3. No server works: the twin pauses the cards with the proxy, nothing
	// reaches the proxy or the destination any other way.
	setAllow(map[string]bool{})
	waitTwin("REJECT", 6, true)
	before := count("A") + count("B") + count("C") + count("D")
	if _, err := fetch(); err == nil {
		t.Fatal("a paused card still reached the destination")
	}
	if count("A")+count("B")+count("C")+count("D") != before {
		t.Fatal("a paused card reached the proxy")
	}

	// 4. B starts to work. Once its old verdict expires, the background check
	// proves it and the cards resume by themselves.
	setAllow(map[string]bool{"B": true})
	for id, v := range c.poolExit.cache {
		v.at = v.at.Add(-compatRefusedHold)
		c.poolExit.cache[id] = v
	}
	waitTwin(nodePrefix+ids["B"], 6, false)
	if body, err := fetch(); err != nil || body != "via-proxy" {
		t.Fatalf("the cards did not resume through B: %q %v", body, err)
	}
}
