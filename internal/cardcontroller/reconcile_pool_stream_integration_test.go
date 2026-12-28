package cardcontroller

import (
	"bufio"
	"bytes"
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
		s.ID, s.ProbeKind, s.Latency = i+1, "https", 100+i*10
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
			outbounds = append(outbounds, obj{"tag": name + "-bridge", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(local), "finalRules": xrayLoopbackAllowed}})
			rules = append(rules, obj{"type": "field", "network": "tcp", "inboundTag": []string{name}, "ip": []string{proxyHost + "/32"}, "port": proxyPort, "outboundTag": name + "-bridge"})
		}
		outbounds = append(outbounds, obj{"tag": name + "-local", "protocol": "freedom", "settings": obj{"redirect": origin.Listener.Addr().String(), "finalRules": xrayLoopbackAllowed}})
		rules = append(rules, obj{"type": "field", "network": "tcp", "inboundTag": []string{incoming}, "ip": []string{"127.0.0.1/32"}, "port": destPort, "outboundTag": name + "-local"})
	}
	start(xray, "local.json", obj{"inbounds": inbounds, "outbounds": outbounds, "routing": obj{"domainStrategy": "AsIs", "rules": rules}}, "run", "-config")
	port := freePort()
	cfg := obj{
		"port": port, "external-controller": "127.0.0.1:" + strconv.Itoa(freePort()), "mode": "rule", "secret": "test-controller",
		"profile": obj{"store-selected": true},
		"rules":   []string{"MATCH,REJECT"}, stateKey: map[string]string{defaultID: allPoolID}, autoScopeKey: allPoolID, autoLimitKey: 1,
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
		// Behaviour change of 3.1: with the exit proxy the first hop is the
		// pool's twin «Совместимые с прокси», not the pool itself.
		want := nodePrefix + allPoolID
		if viaProxy {
			want = nodePrefix + compatPoolID(allPoolID)
		}
		group := after.firstHop(endpoint)
		if group != want || !strings.EqualFold(live[group].Type, "selector") {
			t.Fatalf("default route is not the pool group: %q", group)
		}
		id, ok := strings.CutPrefix(live[group].Now, nodePrefix)
		if !ok || !validHash(id) {
			t.Fatal("the pool group has no server selected")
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
	first, _ := reconcile()
	stream := connect()
	peer := stream()
	if !strings.HasPrefix(peer, "first ") {
		t.Fatal("wrong initial member", peer)
	}
	// The other server got a little faster: not worth a reload of the core,
	// which refuses new connections while it lasts.
	quiet, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	measure := func(i int, ms int) {
		servers[i].PingSamples = nil
		for ago := range 3 {
			xkeen.ApplyPing(&servers[i], ms, "", time.Now().Add(time.Duration(ago-3)*time.Second))
		}
	}
	measure(0, 100)
	for _, ms := range []int{95, 120, 99, 60} {
		measure(1, ms)
		reconcile()
		if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, quiet) {
			t.Fatalf("the profile was rewritten because of %d ms against 100 ms %v", ms, err)
		}
	}
	// Only measured ranking changes. The selected pool and both providers
	// stay intact. The limit of one makes the membership change deterministic.
	measure(1, 1)
	if !viaProxy {
		// Exercise the first reconciliation after a panel restart, with
		// automatic service defaults sharing the same worker as MATCH.
		c = controller()
	}
	// The membership changes (limit one): the first server leaves the pool
	// and the profile no longer contains it at all. The open stream keeps
	// running through it to its end; nothing waits for it.
	second, _ := reconcile()
	after, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	present := false
	for _, raw := range list(after.doc["proxies"]) {
		present = present || str(object(raw)["name"]) == nodePrefix+first
	}
	newFlow := "second "
	if viaProxy {
		// The twin searches wider than the pool's limit and changes its
		// server only on the panel's chain check, never on a VPN ranking.
		if second != first || !present {
			t.Fatal("the twin followed the VPN ranking without a proxy check", second, present)
		}
		newFlow = "first "
	} else if first == second || second != xkeen.ServiceTargetID(servers[1]) || present {
		t.Fatal("the pool did not move to the new server", present)
	}
	if got := stream(); got != peer {
		t.Fatalf("existing flow moved from %q to %q", peer, got)
	}
	fresh := connect()
	if got := fresh(); !strings.HasPrefix(got, newFlow) {
		t.Fatal("new flow did not use the expected server", got)
	}
	// A panel restart reconciles again and still leaves the stream alone.
	c = controller()
	if got, _ := reconcile(); got != second || stream() != peer {
		t.Fatal("panel restart lost the old pool stream")
	}
}
