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
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const oldIP, newIP, vpnIP = "127.0.0.4", "127.0.0.5", "127.0.0.3"

type exitFlowFixture struct {
	ctx                           context.Context
	controller                    *Controller
	old, next                     ISPSettings
	read                          func(*Controller) profile
	restart                       func() *Controller
	restartCore                   func()
	stopVPN                       func()
	existing, fresh               *http.Client
	origin, ordinary              string
	readPeer                      func(*http.Client, string) (string, error)
	waitPeer                      func(*http.Client, string, string) string
	protectedSocket, directSocket string
}

func newExitFlowFixture(t *testing.T, strict bool) *exitFlowFixture {
	t.Helper()
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	freePort := func() int {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	start := func(bin string, args ...string) func() {
		cmd := exec.CommandContext(ctx, bin, args...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		t.Cleanup(stop)
		return stop
	}
	// These documentation IPs are intercepted inside the fixture VPN. No
	// default freedom outbound exists: all permitted destinations are local.
	const a, b = "192.0.2.9", "192.0.2.10"
	vpnPort, oldPort, newPort := freePort(), freePort(), freePort()
	const uuid = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	type obj = map[string]any
	in := []obj{{"tag": "vpn", "listen": "127.0.0.1", "port": vpnPort, "protocol": "vless",
		"settings": obj{"decryption": "none", "clients": []obj{{"id": uuid}}}}}
	out := []obj{{"tag": "deny", "protocol": "blackhole"}}
	var rules []obj
	for i, tag := range []string{"old", "new"} {
		port := []int{oldPort, newPort}[i]
		in = append(in, obj{"tag": tag, "listen": "127.0.0.1", "port": port, "protocol": "http", "settings": obj{}})
		out = append(out, obj{"tag": "to-" + tag, "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(port), "finalRules": xrayLoopbackAllowed}},
			obj{"tag": "from-" + tag, "protocol": "freedom", "sendThrough": []string{oldIP, newIP}[i], "settings": obj{"finalRules": xrayLoopbackAllowed}})
		rules = append(rules, obj{"type": "field", "inboundTag": []string{"vpn"}, "ip": []string{[]string{a, b}[i] + "/32"}, "outboundTag": "to-" + tag},
			obj{"type": "field", "inboundTag": []string{tag}, "ip": []string{"127.0.0.0/8"}, "outboundTag": "from-" + tag})
	}
	// Without an ISP the selected VPN was still used if the origin observes
	// vpnIP. The final ISP and the ordinary DIRECT route have distinct IPs.
	out = append(out, obj{"tag": "from-vpn", "protocol": "freedom", "sendThrough": vpnIP, "settings": obj{"finalRules": xrayLoopbackAllowed}})
	rules = append(rules, obj{"type": "field", "inboundTag": []string{"vpn"}, "ip": []string{"127.0.0.0/8"}, "outboundTag": "from-vpn"})
	providerPath := filepath.Join(dir, "providers.json")
	providerBytes, err := json.Marshal(obj{"inbounds": in, "outbounds": out, "routing": obj{"rules": rules}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(providerPath, providerBytes, 0600); err != nil {
		t.Fatal(err)
	}
	stopVPN := start(xray, "run", "-config", providerPath)
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.RemoteAddr) })
	origin, ordinary := httptest.NewTLSServer(echo), httptest.NewTLSServer(echo)
	t.Cleanup(origin.Close)
	t.Cleanup(ordinary.Close)
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(health.Close)
	port := freePort()
	apiAddr := "127.0.0.1:" + strconv.Itoa(freePort())
	srv := poolServer("A", "DE", strconv.Itoa(vpnPort))
	key := xkeen.ServiceTargetID(srv)
	old := ISPSettings{Host: a, Port: 10000, Protocol: "http", Generation: strings.Repeat("1", 32), KillSwitch: strict, Services: map[string]bool{"claude": true}}
	next := old
	next.Host = b
	next.Generation = strings.Repeat("2", 32)
	base := obj{"mode": "rule", "port": port, "external-controller": apiAddr, "secret": "local-test", "log-level": "silent",
		"proxy-groups": []obj{{"name": "Claude", "type": "select", "proxies": []string{"DIRECT"}}},
		"rules":        []string{"DST-PORT," + portOf(origin.Listener.Addr()) + ",Claude", "MATCH,DIRECT"}, stateKey: map[string]string{"claude": key}, ispKey: old}
	file := filepath.Join(dir, "mihomo.yaml")
	body, err := yaml.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	startCore := func() func() { return start(mihomo, "-d", dir, "-f", file) }
	stopCore := startCore()
	rt := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}
	newController := func() *Controller {
		c := New(file, dir, rt, func() []models.Server { return []models.Server{srv} })
		c.validate = func(ctx context.Context, p string) error {
			return exec.CommandContext(ctx, mihomo, "-t", "-d", dir, "-f", p).Run()
		}
		c.probeURL = health.URL
		return c
	}
	c := newController()
	t.Cleanup(func() {
		if err := xkeen.PruneCardProxies(rt, nil); err != nil {
			t.Error(err)
		}
	})
	read := func(c *Controller) profile {
		t.Helper()
		p, e := c.read()
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	waitCore := func(c *Controller) {
		p := read(c)
		for !p.api.ruleMode(ctx) {
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	waitCore(c)
	if _, err = c.apply(ctx, "", "", nil); err != nil {
		t.Fatal(err)
	}
	client := func(keep bool) *http.Client {
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = !keep
		tr.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)})
		t.Cleanup(tr.CloseIdleConnections)
		return &http.Client{Transport: tr, Timeout: 1 * time.Second}
	}
	readPeer := func(client *http.Client, target string) (string, error) {
		resp, err := client.Get(target)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("unexpected status %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 100))
		return string(body), err
	}
	waitPeer := func(client *http.Client, target, want string) string {
		t.Helper()
		until := time.Now().Add(4 * time.Second)
		for time.Now().Before(until) {
			if seen, e := readPeer(client, target); e == nil {
				host, _, e := net.SplitHostPort(seen)
				if e != nil || host != want {
					t.Fatalf("unexpected socket source %q, wanted %q", seen, want)
				}
				return seen
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("origin did not receive a connection from %s", want)
		return ""
	}
	existing, fresh := client(true), client(false)
	before := waitPeer(existing, origin.URL, oldIP)
	if waitPeer(existing, origin.URL, oldIP) != before {
		t.Fatal("test client did not keep its original protected socket")
	}
	direct := waitPeer(existing, ordinary.URL, "127.0.0.1")
	return &exitFlowFixture{ctx: ctx, controller: c, old: old, next: next, read: read, restart: newController,
		restartCore: func() { stopCore(); stopCore = startCore(); waitCore(c) }, stopVPN: stopVPN, existing: existing, fresh: fresh,
		origin: origin.URL, ordinary: ordinary.URL, waitPeer: waitPeer, readPeer: readPeer, protectedSocket: before, directSocket: direct}
}

// Exercise the real hot reload, connection drain and route classifier. Keep a
// direct HTTPS socket open across the same transition as the protected socket.
func TestISPReplacementRealConnections(t *testing.T) {
	f := newExitFlowFixture(t, true)
	c := f.controller
	// The candidate check runs after the route hold is live. The previous ISP
	// remains up throughout, so a successful old request here is a real leak.
	checkHold := func(ctx context.Context, p profile, s ISPSettings) (ExitProxyObservation, error) {
		// Confirm the reloaded core can accept fresh client connections,
		// independently of the keep-alive control below.
		f.waitPeer(f.fresh, f.ordinary, "127.0.0.1")
		if _, err := f.readPeer(f.existing, f.origin); err == nil {
			t.Fatal("previous keep-alive socket still reaches old ISP during transition")
		}
		if _, err := f.readPeer(f.fresh, f.origin); err == nil {
			t.Fatal("fresh socket reached origin while candidate is pending")
		}
		if sock := f.waitPeer(f.existing, f.ordinary, "127.0.0.1"); sock != f.directSocket {
			t.Fatal("unrelated direct socket was interrupted")
		}
		return ExitProxyObservation{}, errExitProxyUnreachable
	}
	c.probeSwitch = checkHold
	if checked, err := c.switchExitProxyLocked(f.ctx, f.read(c), f.next); err != nil || checked.probeErr != errExitProxyUnreachable {
		t.Fatalf("selection must survive a failed control check: %v", err)
	}
	after := f.waitPeer(f.existing, f.origin, newIP)
	if sock := f.waitPeer(f.existing, f.ordinary, "127.0.0.1"); sock != f.directSocket {
		t.Fatal("unrelated direct socket lost after activation")
	}
	// This endpoint is deliberately unreachable inside the fixture VPN,
	// although the same VPN can still reach the protected origin by itself.
	unreachable := f.next
	unreachable.Host = "192.0.2.11"
	unreachable.Generation = strings.Repeat("3", 32)
	if checked, err := c.switchExitProxyLocked(f.ctx, f.read(c), unreachable); err != nil || checked.probeErr != errExitProxyUnreachable {
		t.Fatalf("unavailable proxy should remain selected: %v", err)
	}
	if _, err := f.readPeer(f.fresh, f.origin); err == nil {
		t.Fatal("strict route bypassed the selected unavailable proxy")
	}
	f.waitPeer(f.fresh, f.ordinary, "127.0.0.1")
	if _, err := c.switchExitProxyLocked(f.ctx, f.read(c), f.next); err != nil {
		t.Fatal(err)
	}
	f.waitPeer(f.fresh, f.origin, newIP)
	f.stopVPN()
	if _, err := f.readPeer(f.fresh, f.origin); err == nil {
		t.Fatal("strict route bypassed the failed VPN + Proxy chain")
	}
	t.Logf("protected source %s -> held -> %s; same direct socket %s", f.protectedSocket, after, f.directSocket)
}
