package xkeen

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// Test fixtures talk to servers on 127.0.0.1; Xray 26.x refuses loopback
// destinations from freedom unless they are allowed explicitly.
var loopbackAllowed = []any{map[string]any{"action": "allow", "ip": []string{"127.0.0.1/32"}}}

func TestPoolExitRealCore(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BINARY")
	if bin == "" {
		t.Skip("set XRAY_TEST_BINARY")
	}
	var hits atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer origin.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()

	const key = "12345678-1234-4123-8123-123456789012"
	const host = "192.0.2.9"
	var held []net.Listener
	free := func() int {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, l)
		return l.Addr().(*net.TCPAddr).Port
	}
	good, bad, httpPort, socksPort := free(), free(), free(), free()
	obj := func(tag string, port int, protocol string, settings map[string]any) map[string]any {
		return map[string]any{"tag": tag, "listen": "127.0.0.1", "port": port, "protocol": protocol, "settings": settings}
	}
	vless := map[string]any{"decryption": "none", "clients": []any{map[string]any{"id": key}}}
	accounts := []any{map[string]any{"user": "fixture-user", "pass": "fixture-password"}}
	ins := []any{
		obj("good", good, "vless", vless), obj("bad", bad, "vless", vless),
		obj("http", httpPort, "http", map[string]any{"accounts": accounts}),
		obj("socks", socksPort, "socks", map[string]any{"auth": "password", "accounts": accounts, "udp": false}),
	}
	outs := []any{map[string]any{"tag": "reject", "protocol": "blackhole"}, map[string]any{"tag": "origin", "protocol": "freedom", "settings": map[string]any{"finalRules": loopbackAllowed}}}
	var rules []any
	for _, port := range []int{httpPort, socksPort} {
		tag := "proxy-" + string(rune('a'+len(rules)))
		outs = append(outs, map[string]any{"tag": tag, "protocol": "freedom", "settings": map[string]any{"redirect": net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), "finalRules": loopbackAllowed}})
		rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{"good"}, "ip": []string{host + "/32"}, "port": port, "outboundTag": tag})
	}
	rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{"http", "socks"}, "ip": []string{"127.0.0.1/32"}, "outboundTag": "origin"})
	cfg, err := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "none"}, "inbounds": ins, "outbounds": outs, "routing": map[string]any{"rules": rules}})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range held {
		l.Close()
	}
	cmd := exec.CommandContext(ctx, bin, "run", "-format", "json", "-config", "stdin:")
	cmd.Stdin = bytes.NewReader(cfg)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	deadline := time.Now().Add(4 * time.Second)
	for {
		c, e := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(good)), 100*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fixture did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	var nodes []map[string]any
	for i, port := range []int{good, bad} {
		nodes = append(nodes, map[string]any{"tag": "server-" + string(rune('a'+i)), "protocol": "vless",
			"settings": map[string]any{"address": "127.0.0.1", "port": port, "id": key, "encryption": "none"}})
	}
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	verify := func(parent context.Context, client *http.Client) bool {
		client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		sub, stop := context.WithTimeout(parent, 2*time.Second)
		defer stop()
		req, _ := http.NewRequestWithContext(sub, http.MethodGet, origin.URL, nil)
		resp, e := client.Do(req)
		if e != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusNoContent
	}
	for _, endpoint := range []PoolExit{
		{Protocol: "http", Host: host, Port: httpPort, Username: "fixture-user", Password: "fixture-password"},
		{Protocol: "socks5", Host: host, Port: socksPort, Username: "fixture-user", Password: "fixture-password"},
	} {
		results, err := measureExitBatch(ctx, bin, os.Environ(), nodes, endpoint, verify)
		if err != nil || len(results) != 2 || !results[0] || results[1] {
			t.Fatalf("%s: results=%v err=%v", endpoint.Protocol, results, err)
		}
		endpoint.Password = "wrong"
		results, err = measureExitBatch(ctx, bin, os.Environ(), nodes, endpoint, verify)
		if err != nil || len(results) != 2 || results[0] || results[1] {
			t.Fatalf("%s invalid credentials: results=%v err=%v", endpoint.Protocol, results, err)
		}
	}
	if hits.Load() != 2 {
		t.Fatal("unexpected forwarding or direct fallback", hits.Load())
	}
}
