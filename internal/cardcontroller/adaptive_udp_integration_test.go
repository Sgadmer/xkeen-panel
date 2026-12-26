package cardcontroller

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"xkeen-panel/internal/xkeen"
)

// Build a single client Initial (RFC 9001, sections 5.2–5.4). Neither the
// address given to Mihomo nor the payload outside TLS carries the host name.
// A literal IP as ServerName asks crypto/tls for a ClientHello without SNI.
func adaptiveClientInitial(t *testing.T, name string) []byte {
	t.Helper()
	client := tls.QUICClient(&tls.QUICConfig{TLSConfig: &tls.Config{
		ServerName: name, MinVersion: tls.VersionTLS13, NextProtos: []string{"h3"},
		CurvePreferences: []tls.CurveID{tls.X25519},
	}})
	defer client.Close()
	client.SetTransportParameters([]byte{0x0f, 0}) // initial_source_connection_id is empty
	if err := client.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	ev := client.NextEvent()
	if ev.Kind != tls.QUICWriteData || ev.Level != tls.QUICEncryptionLevelInitial || len(ev.Data) > 1100 {
		t.Fatalf("unexpected QUIC client event: %v (%d bytes)", ev.Kind, len(ev.Data))
	}

	// The public v1 salt, a fresh connection ID and packet number zero.
	salt, _ := hex.DecodeString("38762cf7f55934b34d179ae6a4c80cadccbb7f0a")
	dcid := make([]byte, 8)
	rand.Read(dcid)
	initial, err := hkdf.Extract(sha256.New, dcid, salt)
	if err != nil {
		t.Fatal(err)
	}
	expand := func(secret []byte, label string, size int) []byte {
		t.Helper()
		label = "tls13 " + label
		info := append([]byte{0, byte(size), byte(len(label))}, label...)
		b, err := hkdf.Expand(sha256.New, secret, string(append(info, 0)), size)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	secret := expand(initial, "client in", 32)
	block, err := aes.NewCipher(expand(secret, "quic key", 16))
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	header := append([]byte{0xc0, 0, 0, 0, 1, byte(len(dcid))}, dcid...)
	header = append(header, 0, 0) // no source ID or token
	header = binary.BigEndian.AppendUint16(header, 0x4000|uint16(1200-len(header)-2))
	pn := len(header)
	header = append(header, 0)
	body := make([]byte, 1200-len(header)-aead.Overhead())
	body[0] = 6 // CRYPTO frame at offset zero, then padding
	binary.BigEndian.PutUint16(body[2:], 0x4000|uint16(len(ev.Data)))
	copy(body[4:], ev.Data)
	packet := aead.Seal(header, expand(secret, "quic iv", 12), body, header)
	hp, err := aes.NewCipher(expand(secret, "quic hp", 16))
	if err != nil {
		t.Fatal(err)
	}
	var mask [16]byte
	hp.Encrypt(mask[:], packet[pn+4:pn+20])
	packet[0] ^= mask[0] & 0x0f
	packet[pn] ^= mask[1]
	return packet
}

func TestDatagramPolicyRealMihomo(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	type obj = map[string]any
	listen := func(port int) (*net.UDPConn, error) {
		socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err == nil {
			t.Cleanup(func() { socket.Close() })
		}
		return socket, err
	}
	targets := map[int]*net.UDPConn{}
	for _, port := range []int{443, 8443} {
		if receiver, err := listen(port); err == nil {
			targets[port] = receiver
		}
	}
	dst := 443
	if targets[dst] == nil {
		dst = 8443
	}
	if targets[dst] == nil {
		t.Skip("no available loopback UDP port for QUIC")
	}
	control, err := listen(0)
	if err != nil {
		t.Fatal(err)
	}
	controlPort := control.LocalAddr().(*net.UDPAddr).Port
	targets[controlPort] = control
	freePort := func() int {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	start := func(name, bin string, config obj, log *bytes.Buffer, args ...string) *exec.Cmd {
		t.Helper()
		path := filepath.Join(dir, name)
		raw, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, bin, append(args, path)...)
		if log != nil {
			cmd.Stdout, cmd.Stderr = log, log
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	// All fixture outbounds are local. The proxy accepts datagrams only
	// from the VPN transport, which detects an unchained UDP relay.
	const directIP, vpnIP, proxyIP = "127.0.0.1", "127.0.0.3", "127.0.0.4"
	vpnPort, proxyPort := freePort(), freePort()
	provider := func(protocol string, port int, settings obj, source string, allow obj) func() {
		t.Helper()
		allow["type"], allow["ip"], allow["outboundTag"] = "field", []string{"127.0.0.0/8"}, "local"
		proc := start(protocol+".json", xray, obj{
			"inbounds":  []obj{{"protocol": protocol, "listen": directIP, "port": port, "settings": settings}},
			"outbounds": []obj{{"tag": "deny", "protocol": "blackhole"}, {"tag": "local", "protocol": "freedom", "sendThrough": source, "settings": obj{"finalRules": xrayLoopbackAllowed}}},
			"routing":   obj{"domainStrategy": "AsIs", "rules": []obj{allow}},
		}, nil, "run", "-config")
		return sync.OnceFunc(func() { proc.Process.Kill(); proc.Wait() })
	}
	stopVPN := provider("vless", vpnPort, obj{"decryption": "none", "clients": []obj{{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}}}, vpnIP, obj{})
	defer stopVPN()
	stopProxy := provider("socks", proxyPort, obj{"auth": "noauth", "udp": true, "ip": directIP}, proxyIP, obj{"network": "udp", "source": []string{vpnIP + "/32"}})
	defer stopProxy()
	srv := poolServer("fixture", "DE", strconv.Itoa(vpnPort))
	id := xkeen.ServiceTargetID(srv)
	rt := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}
	worker, err := xkeen.PrepareCardProxy(rt, id, srv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := xkeen.PruneCardProxies(rt, nil); err != nil {
			t.Error(err)
		}
	}()
	newTarget := func() int {
		sock, err := listen(0)
		if err != nil {
			t.Fatal(err)
		}
		port := sock.LocalAddr().(*net.UDPAddr).Port
		targets[port] = sock
		return port
	}
	one, two := newTarget(), newTarget()
	var tunnels []string
	ingress := map[int]*net.UDPAddr{}
	for _, port := range []int{443, 8443, controlPort, one, two} {
		socket, err := listen(0)
		if err != nil {
			t.Fatal(err)
		}
		ingress[port] = socket.LocalAddr().(*net.UDPAddr)
		socket.Close()
		tunnels = append(tunnels, fmt.Sprintf("udp,%s,127.0.0.1:%d", ingress[port], port))
	}
	p := profile{
		doc:      obj{"mode": "rule", "tunnels": tunnels, "proxy-groups": []any{obj{"name": "GitHub", "type": "select", "proxies": []string{"REJECT"}}, obj{"name": "Discord", "type": "select", "proxies": []string{"REJECT"}}}, "rules": []any{fmt.Sprintf("DST-PORT,%d,GitHub", one), fmt.Sprintf("DST-PORT,%d,Discord", two), "MATCH,DIRECT"}, "ipv6": false},
		assigned: map[string]string{"youtube": directTarget, "github": id, "discord": id, "spotify": strings.Repeat("b", 64)},
		isp:      ISPSettings{Host: directIP, Port: proxyPort, Protocol: "socks5", Generation: "fixture", Services: map[string]bool{"discord": true}, KillSwitch: true},
	}
	if err := configureDomainPolicy(p.doc, true); err != nil {
		t.Fatal(err)
	}
	p.doc[adaptiveQUICKey] = true
	var cards []xkeen.ServiceRouteView
	for _, key := range []string{"youtube", "github", "discord", "spotify"} {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: key, Domains: []string{"full:" + key + ".test"}}})
	}
	if _, err := render(&p, cards, map[string]cardEndpoint{id: {CardProxy: worker, name: nodePrefix + id}}, true); err != nil {
		t.Fatal(err)
	}
	// Leave one loopback address as the synthetic public destination.
	// Other LAN prefixes remain present so the core parses the real predicates.
	var fixture []string
	for _, r := range namesOf(p.doc["rules"]) {
		fixture = append(fixture, strings.ReplaceAll(r, "127.0.0.0/8", "127.0.0.8/32"))
	}
	p.doc["rules"] = fixture
	var output bytes.Buffer
	core := start("mihomo.yaml", mihomo, p.doc, &output, "-d", dir, "-f")
	stop := sync.OnceFunc(func() { core.Process.Kill(); core.Wait() })
	defer func() {
		stop()
		if t.Failed() {
			t.Log(output.String())
		}
	}()
	// Never reuse a source port across destinations or test cases. The UDP
	// association and its selected route can outlive a single datagram.
	send := func(port int, data []byte) string {
		t.Helper()
		conn, err := net.DialUDP("udp4", nil, ingress[port])
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if _, err = conn.Write(data); err != nil {
			t.Fatal(err)
		}
		return conn.LocalAddr().String()
	}
	receive := func(port int, data []byte, want string, timeout time.Duration) bool {
		t.Helper()
		socket := targets[port]
		socket.SetReadDeadline(time.Now().Add(timeout))
		var buf [2048]byte
		n, src, err := socket.ReadFromUDP(buf[:])
		if e, ok := err.(net.Error); ok && e.Timeout() {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			t.Fatalf("UDP %d unexpectedly reached the receiver from %v", port, src)
		}
		if !bytes.Equal(buf[:n], data) || src.IP.String() != want {
			t.Fatalf("UDP %d: received from %v, want %q", port, src, want)
		}
		return true
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		send(controlPort, []byte("ready"))
		if receive(controlPort, []byte("ready"), directIP, 150*time.Millisecond) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("DIRECT control did not start")
		}
	}
	wantLogs := map[string]string{}
	for _, tc := range []struct {
		port        int
		host, group string
	}{{443, directIP, quicGuardGroup}, {8443, directIP, quicGuardGroup}, {dst, "spotify.test", quicGuardGroup}, {dst, "youtube.test", quicGuardGroup}, {dst, "discord.test", quicGuardGroup}} {
		if targets[tc.port] == nil {
			continue
		}
		data := adaptiveClientInitial(t, tc.host)
		src := send(tc.port, data)
		wantLogs[src] = tc.group + "[REJECT]"
		receive(tc.port, data, "", 500*time.Millisecond)
	}
	exchange := func(port int, want string) {
		data := xkeen.STUNRequest()
		send(port, data)
		if !receive(port, data, want, 1500*time.Millisecond) && want != "" {
			t.Fatalf("missing UDP path to %d via %s", port, want)
		}
	}
	exchange(one, vpnIP)
	exchange(two, proxyIP)
	stopProxy()
	exchange(two, "")
	exchange(one, vpnIP)
	stopVPN()
	exchange(one, "")
	exchange(controlPort, directIP)
	stop()
	for src, match := range wantLogs {
		confirmed := false
		for _, line := range strings.Split(output.String(), "\n") {
			if strings.Contains(line, src+" --> ") && strings.Contains(line, match) {
				confirmed = true
				break
			}
		}
		if !confirmed {
			t.Errorf("missing route %q for %s", match, src)
		}
	}
}
