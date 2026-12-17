package xkeen

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func positiveUDP(q []byte) []byte {
	if len(q) == 1200 {
		r := make([]byte, 27)
		r[0], r[5], r[14], r[26] = 0x80, 8, 8, 1
		copy(r[6:14], q[15:23])
		copy(r[15:23], q[6:14])
		return r
	}
	r := bytes.Clone(q)
	r[0], r[3] = 1, 12
	return append(r, 0, 32, 0, 8, 0, 1, 12, 34, 56, 78, 90, 12)
}
func TestPoolUDPWire(t *testing.T) {
	for _, quic := range []bool{true, false} {
		p := udpRequest(quic)
		r := positiveUDP(p)
		if !udpAnswer(p, r, quic) || udpAnswer(p, p, quic) || udpAnswer(udpRequest(quic), r, quic) {
			t.Fatal("transaction binding", quic)
		}
		for n := range len(r) {
			if udpAnswer(p, r[:n], quic) {
				t.Fatal("short reply", n)
			}
		}
		r[8] ^= 1
		if udpAnswer(p, r, quic) {
			t.Fatal("unrelated reply")
		}
	}
	q := udpRequest(false)
	r := positiveUDP(q)
	binary.BigEndian.PutUint16(r[22:], 0xffff)
	if udpAnswer(q, r, false) {
		t.Fatal("invalid attribute")
	}
}

func TestPoolUDPSelectRejectsUnsafeTargets(t *testing.T) {
	id := strings.Repeat("a", 64)
	tag := "xkp-" + strings.Repeat("b", 64) + "-ob-member-" + id
	for _, proto := range []string{"freedom", "direct", "blackhole", "loopback", "dns", "http"} {
		out := map[string]any{"protocol": proto, "tag": tag, "settings": map[string]any{"address": "127.0.0.1", "port": 9090}}
		for _, pair := range [][]string{{id}, {id, id}, {"absent"}} {
			_, err := pickPoolUDP([]map[string]any{out}, pair)
			if (err == nil) != (proto == "http" && len(pair) == 1 && pair[0] == id) {
				t.Fatal(proto, pair, err)
			}
		}
	}
}

func echoUDP(t *testing.T) udpDestination {
	t.Helper()
	s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, e := s.ReadFromUDP(buf)
			if e != nil {
				return
			}
			if n == 20 || n == 1200 {
				s.WriteToUDP(positiveUDP(buf[:n]), addr)
			}
		}
	}()
	return udpDestination{"127.0.0.1", s.LocalAddr().(*net.UDPAddr).Port}
}

// One local VLESS endpoint forwards only the two synthetic test ports, a
// second endpoint never answers. A shared selector would fail this test.
func TestPoolUDPRealCore(t *testing.T) {
	bin := os.Getenv("XRAY_TEST_BINARY")
	if bin == "" {
		t.Skip("set XRAY_TEST_BINARY")
	}
	dest := [2]udpDestination{echoUDP(t), echoUDP(t)}
	key := "12345678-1234-4123-8123-123456789012"
	ports := []int{}
	var inputs []any
	var held []net.Listener
	for _, tag := range []string{"both", "neither", "only-3478"} {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, l)
		port := l.Addr().(*net.TCPAddr).Port
		ports = append(ports, port)
		inputs = append(inputs, map[string]any{"tag": tag, "protocol": "vless", "listen": "127.0.0.1", "port": port, "settings": map[string]any{"decryption": "none", "clients": []any{map[string]any{"id": key}}}})
	}
	rule := func(index int, tags ...string) any {
		return map[string]any{"type": "field", "ip": []string{"127.0.0.1/32"}, "network": "udp", "port": dest[index].port, "inboundTag": tags, "outboundTag": "fixture"}
	}
	cfg, _ := json.Marshal(map[string]any{"log": map[string]string{"loglevel": "none"}, "inbounds": inputs,
		"outbounds": []any{map[string]string{"protocol": "blackhole", "tag": "reject"}, map[string]string{"protocol": "freedom", "tag": "fixture"}},
		"routing":   map[string]any{"rules": []any{rule(0, "both"), rule(1, "both", "only-3478")}}})
	for _, l := range held {
		l.Close()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run", "-format", "json", "-config", "stdin:")
	cmd.Stdin = bytes.NewReader(cfg)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	end := time.Now().Add(4 * time.Second)
	for {
		c, e := net.DialTimeout("tcp4", held[0].Addr().String(), 100*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		if time.Now().After(end) {
			t.Fatal("fixture did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	var nodes []map[string]any
	for i, p := range ports {
		nodes = append(nodes, map[string]any{"tag": "server-" + string(rune('a'+i)), "protocol": "vless", "settings": map[string]any{"address": "127.0.0.1", "port": p, "id": key, "encryption": "none"}})
	}
	results, err := measureUDPBatch(ctx, bin, os.Environ(), nodes, dest)
	if err != nil || len(results) != 3 || results[0] != (PoolUDPResult{QUIC: true, STUN: true}) || results[1] != (PoolUDPResult{}) || results[2] != (PoolUDPResult{STUN: true}) {
		t.Fatal(results, err)
	}
}

func TestVisionUDPPolicy(t *testing.T) {
	for _, format := range []bool{false, true} {
		for _, flow := range []string{"xtls-rprx-vision", "xtls-rprx-vision-udp443", ""} {
			cfg := map[string]any{"flow": flow}
			if format {
				cfg = map[string]any{"vnext": []any{map[string]any{"users": []any{cfg}}}}
			}
			node := map[string]any{"protocol": "vless", "settings": cfg}
			if visionBlocksQUIC(node) != (flow == "xtls-rprx-vision") {
				t.Fatal(flow, format)
			}
			node["mux"] = map[string]any{"enabled": true}
			if visionBlocksQUIC(node) {
				t.Fatal("multiplexed route assumed blocked")
			}
		}
	}
}
