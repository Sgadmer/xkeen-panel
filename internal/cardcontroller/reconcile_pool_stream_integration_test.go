package cardcontroller

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// Keep a real stream open across a background pool rebuild. A normal HTTP
// client could transparently retry on a new socket and hide an interruption.
func TestReconcileKeepsOpenPoolStream(t *testing.T) {
	t.Run("vpn", func(t *testing.T) { checkPoolStream(t, false) })
	t.Run("vpn_with_exit_proxy", func(t *testing.T) { checkPoolStream(t, true) })
}

func checkPoolStream(t *testing.T, viaProxy bool) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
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
	// Each fixture provider redirects only the test destination to its own
	// local echo server. The default blackhole absorbs every other request,
	// including worker health checks, without DNS or external connections.
	destPort := freePort()
	dest := "127.0.0.1:" + strconv.Itoa(destPort)
	const proxyHost, proxyPort = "192.0.2.9", 10000
	inbounds, rules := []obj{}, []obj{}
	outbounds := []obj{{"tag": "deny", "protocol": "blackhole"}}
	var servers []models.Server
	for i, name := range []string{"first", "second"} {
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, "%s %s", name, r.RemoteAddr)
		}))
		t.Cleanup(origin.Close)
		port := freePort()
		s := poolServer(name, "DE", strconv.Itoa(port))
		s.ID, s.ProbeKind, s.Latency = i+1, "https", 10+i*10
		servers = append(servers, s)
		inbounds = append(inbounds, obj{"tag": name, "protocol": "vless", "listen": "127.0.0.1", "port": port,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}}}})
		incoming := name
		if viaProxy {
			// Both tunnel generations see the same documentation address, but
			// each reaches its own HTTP proxy over loopback. A bare VPN flow
			// cannot reach either origin in this variant.
			incoming = name + "-proxy"
			local := freePort()
			inbounds = append(inbounds, obj{"tag": incoming, "protocol": "http", "listen": "127.0.0.1", "port": local, "settings": obj{}})
			outbounds = append(outbounds, obj{"tag": name + "-bridge", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(local)}})
			rules = append(rules, obj{"type": "field", "network": "tcp", "inboundTag": []string{name}, "ip": []string{proxyHost + "/32"}, "port": proxyPort, "outboundTag": name + "-bridge"})
		}
		outbounds = append(outbounds, obj{"tag": name + "-local", "protocol": "freedom", "settings": obj{"redirect": origin.Listener.Addr().String()}})
		rules = append(rules, obj{"type": "field", "network": "tcp", "inboundTag": []string{incoming}, "ip": []string{"127.0.0.1/32"}, "port": destPort, "outboundTag": name + "-local"})
	}
	start(xray, "local.json", obj{"inbounds": inbounds, "outbounds": outbounds, "routing": obj{"domainStrategy": "AsIs", "rules": rules}}, "run", "-config")
	port := freePort()
	cfg := obj{
		"port": port, "external-controller": "127.0.0.1:" + strconv.Itoa(freePort()), "mode": "rule", "secret": "test-controller",
		"rules": []string{"MATCH,REJECT"}, stateKey: map[string]string{defaultID: allPoolID}, autoScopeKey: allPoolID, autoLimitKey: 1,
	}
	if viaProxy {
		cfg[ispKey] = obj{
			"protocol": "http", "host": proxyHost, "port": proxyPort, "generation": strings.Repeat("1", 32),
			"all_traffic": true, "kill_switch": true, "services": obj{}, "individual_modes": true, "default_services": true,
		}
	} else {
		cfg[serviceAutoKey] = true
	}
	path := start(mihomo, "mihomo.yaml", cfg, "-d", dir, "-f")
	rt := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}
	controller := func() *Controller {
		c := New(path, dir, rt, func() []models.Server { return servers })
		c.retireSweep = true // no timer may touch the fixture after cleanup
		c.probeURL = "http://" + dest
		c.validate = func(ctx context.Context, path string) error {
			return exec.CommandContext(ctx, mihomo, "-t", "-d", dir, "-f", path).Run()
		}
		return c
	}
	c := controller()
	t.Cleanup(func() {
		if err := xkeen.PruneCardProxies(rt, nil); err != nil {
			t.Error(err)
		}
	})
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
	reconcile := func() (string, string) {
		t.Helper()
		if err := c.Reconcile(ctx); err != nil {
			t.Fatal(err)
		}
		after, err := c.read()
		if err != nil || after.assigned[defaultID] != allPoolID {
			t.Fatal("pool selection changed", err)
		}
		live, err := after.api.selectors(ctx)
		if err != nil {
			t.Fatal(err)
		}
		endpoint := live[cardPrefix+defaultID].Now
		if strings.HasPrefix(endpoint, ispNodePrefix) != viaProxy {
			t.Fatalf("wrong proxy mode on default route %q", endpoint)
		}
		id, ok := strings.CutPrefix(after.firstHop(endpoint), nodePrefix+allPoolID+"-")
		if !ok || !validHash(id) {
			t.Fatal("default route is not a pool worker")
		}
		return id, endpoint
	}
	connect := func() func() string {
		t.Helper()
		conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(port), 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		r := bufio.NewReader(conn)
		_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dest, dest)
		res, err := http.ReadResponse(r, &http.Request{Method: "CONNECT"})
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatal("CONNECT failed", err)
		}
		return func() string {
			t.Helper()
			_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
			if _, err := fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\n\r\n", dest); err != nil {
				t.Fatalf("stream write failed: %v", err)
			}
			response, err := http.ReadResponse(r, &http.Request{Method: "GET"})
			if err != nil {
				t.Fatalf("stream interrupted: %v", err)
			}
			defer response.Body.Close()
			raw, err := io.ReadAll(io.LimitReader(response.Body, 128))
			if err != nil || response.StatusCode != http.StatusOK {
				t.Fatal("echo failed", err)
			}
			return string(raw)
		}
	}
	first, original := reconcile()
	stream := connect()
	peer := stream()
	if !strings.HasPrefix(peer, "first ") {
		t.Fatal("wrong initial member", peer)
	}
	// Only measured ranking changes. The selected pool and both providers
	// stay intact. The limit of one makes the membership change deterministic.
	servers[1].Latency = 1
	if !viaProxy {
		// Exercise the first reconciliation after a panel restart, with
		// automatic service defaults sharing the same worker as MATCH.
		c = controller()
	}
	// Simulate four old workers still carrying open connections. Use the
	// live stream as a witness for each slot. A retry must not need another
	// manual probe, or carry a snapshot of a previous user selection.
	for i := range maxRetired {
		c.retire(fmt.Sprintf("%064x", i+1), original)
	}
	if got, _ := reconcile(); got != first || !c.PoolUpdatePending() || stream() != peer {
		t.Fatal("busy pool did not preserve its active stream and mark a pending update")
	}
	prepare := c.prepare
	c.prepare = func(xkeen.Runtime, string, models.Server) (xkeen.CardProxy, error) {
		t.Fatal("prepared an extra worker while waiting for capacity")
		return xkeen.CardProxy{}, nil
	}
	if err := c.RetryPoolUpdate(ctx); err != nil || !c.PoolUpdatePending() || stream() != peer {
		t.Fatal("retried before a slot was free", err)
	}
	if err := c.Reconcile(ctx); err != nil || !c.PoolUpdatePending() {
		t.Fatal("periodic refresh bypassed the capacity check", err)
	}
	c.prepare = prepare
	delete(c.retired, fmt.Sprintf("%064x", 1))
	if err := c.RetryPoolUpdate(ctx); err != nil || c.PoolUpdatePending() {
		t.Fatal("release did not complete deferred update", err)
	}
	second, _ := reconcile()
	if first == second {
		t.Fatal("pool worker did not change")
	}
	fresh := connect()
	if got := fresh(); !strings.HasPrefix(got, "second ") {
		t.Fatal("new flow did not use replacement", got)
	}
	if got := stream(); got != peer {
		t.Fatalf("existing flow moved from %q to %q", peer, got)
	}
	if !c.retired[first].endpoints[original] || !c.liveWorkers[second] {
		t.Fatal("old and new worker lifetimes not tracked")
	}
	c = controller()
	if got, _ := reconcile(); got != second || !c.retired[first].endpoints[original] || stream() != peer {
		t.Fatal("panel restart lost the old pool stream")
	}
}
