package cardcontroller

import (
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
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// Use independent source addresses on loopback. The bridge sees the VPN that
// actually connected to the ISP. The origin independently sees the final IP.
// All fixture outbounds are restricted to loopback.

// Test servers live on 127.0.0.x; Xray 26.x refuses loopback destinations
// from freedom unless they are allowed explicitly.
var xrayLoopbackAllowed = []any{map[string]any{"action": "allow", "ip": []string{"127.0.0.0/8"}}}

func TestISPExitSurvivesPoolSwitch(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	port := func() int {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	start := func(name, bin string, cfg any, args ...string) {
		t.Helper()
		path := filepath.Join(root, name)
		raw, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		procCtx, stop := context.WithCancel(ctx)
		cmd := exec.CommandContext(procCtx, bin, append(args, path)...)

		if err := cmd.Start(); err != nil {
			stop()
			t.Fatal(err)
		}
		t.Cleanup(func() { stop(); _ = cmd.Wait() })
	}

	const a, b, ispIP = "127.0.0.2", "127.0.0.3", "127.0.0.4"
	const login, password = "fixture", "fixture-only-password"
	const uuid = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	type obj = map[string]any
	var hits, leaks atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src, _, _ := net.SplitHostPort(r.RemoteAddr)
		hits.Add(1)
		if src != ispIP {
			leaks.Add(1)
		}
		w.Header().Set("X-Observed-Socket", r.RemoteAddr)
		fmt.Fprint(w, src)
	}))
	defer origin.Close()
	originTCP := origin.Listener.Addr().(*net.TCPAddr)
	udpOrigin, err := net.ListenUDP("udp4", &net.UDPAddr{IP: originTCP.IP, Port: originTCP.Port})
	if err != nil {
		t.Fatal(err)
	}
	defer udpOrigin.Close()
	var udpHits atomic.Int32
	go func() {
		var packet [64]byte
		for {
			_, source, err := udpOrigin.ReadFromUDP(packet[:])
			if err != nil {
				return
			}
			udpHits.Add(1)
			if source.IP.String() != ispIP {
				leaks.Add(1)
			}
			_, _ = udpOrigin.WriteToUDP([]byte(source.IP.String()), source)
		}
	}()

	// The pool group's own check reaches the health site through both local
	// providers; the counters prove each member was checked through itself.
	var switched atomic.Bool
	var probesA, probesB atomic.Int32
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src, _, _ := net.SplitHostPort(r.RemoteAddr)
		if src == a {
			probesA.Add(1)
		} else if src == b {
			probesB.Add(1)
		}
		if src == b && !switched.Load() || src == a && switched.Load() {
			time.Sleep(400 * time.Millisecond)
		}
		w.WriteHeader(204)
	}))
	defer health.Close()

	aPort, bPort, ispPort := port(), port(), port()
	inbounds := []obj{}
	rules := []obj{}
	outbounds := []obj{{"protocol": "blackhole", "tag": "deny"}}
	for i, src := range []string{a, b, ispIP} {
		tag := fmt.Sprintf("fixture-%d", i)
		protocol := "vless"
		settings := obj{"clients": []obj{{"id": uuid}}, "decryption": "none"}
		if i == 2 {
			protocol = "socks"
			settings = obj{"auth": "password", "accounts": []obj{{"user": login, "pass": password}}, "udp": true, "ip": "127.0.0.1"}
		}
		inbounds = append(inbounds, obj{"tag": tag, "listen": "127.0.0.1", "port": []int{aPort, bPort, ispPort}[i], "protocol": protocol, "settings": settings})
		outbounds = append(outbounds, obj{"tag": tag + "-out", "protocol": "freedom", "sendThrough": src, "settings": obj{"finalRules": xrayLoopbackAllowed}})
		rule := obj{"type": "field", "inboundTag": []string{tag}, "ip": []string{"127.0.0.0/8"}, "outboundTag": tag + "-out"}
		if i == 2 {
			// Accept UDP only when it really arrives from a VPN. The SOCKS
			// control stream may be safely chained while the UDP relay leaks.
			rules = append(rules, obj{"type": "field", "network": "udp", "inboundTag": []string{tag}, "source": []string{a + "/32", b + "/32"}, "ip": []string{"127.0.0.0/8"}, "outboundTag": tag + "-out"})
			rule["network"] = "tcp"
		}
		rules = append(rules, rule)
	}
	start("providers.json", xray, obj{"inbounds": inbounds, "outbounds": outbounds, "routing": obj{"rules": rules}}, "run", "-config")
	// The pool group checks its members once when the core starts: the
	// providers must already be listening, as real servers are.
	for _, p := range []int{aPort, bPort, ispPort} {
		waitPort(t, p)
	}

	// Capture the actual peer of each incoming SOCKS session before passing it
	// to the authenticated ISP fixture. Refuse fresh sessions for an outage.
	gate, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Close()
	var unavailable atomic.Bool
	var sessions sync.Map
	var lastVPN atomic.Value
	var wrongVPN atomic.Int32
	go func() {
		for {
			conn, err := gate.Accept()
			if err != nil {
				return
			}
			src, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
			if src != a && src != b {
				wrongVPN.Add(1)
			}
			lastVPN.Store(src)
			sessions.Store(conn, true)
			if unavailable.Load() {
				conn.Close()
				sessions.Delete(conn)
				continue
			}
			go func() {
				defer sessions.Delete(conn)
				defer conn.Close()
				dialer := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(src)}}
				up, err := dialer.Dial("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(ispPort)))
				if err != nil {
					return
				}
				defer up.Close()
				go func() { _, _ = io.Copy(up, conn); up.(*net.TCPConn).CloseWrite() }()
				_, _ = io.Copy(conn, up)
			}()
		}
	}()

	// The pool is the panel's own select group of two vless members; the
	// core checks both members through the local health site.
	previousProbe := poolProbeURL
	poolProbeURL = health.URL
	t.Cleanup(func() { poolProbeURL = previousProbe })
	var members []poolMember
	for _, s := range []models.Server{poolServer("A", "DE", strconv.Itoa(aPort)), poolServer("B", "NL", strconv.Itoa(bPort))} {
		id := xkeen.ServiceTargetID(s)
		node, err := xkeen.MihomoProxy(s, nodePrefix+id)
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, poolMember{key: id, name: nodePrefix + id, node: node})
	}
	group := nodePrefix + allPoolID

	proxyPort := port()
	originPort := portOf(origin.Listener.Addr())
	udpPort := port()
	br := gate.Addr().(*net.TCPAddr)
	p := profile{
		doc: obj{"mode": "rule", "port": proxyPort, "log-level": "silent",
			"external-controller": net.JoinHostPort("127.0.0.1", strconv.Itoa(port())), "secret": "fixture-isp-chain",
			"tunnels":      []string{fmt.Sprintf("udp,127.0.0.1:%d,%s", udpPort, originTCP.String())},
			"proxy-groups": []any{obj{"name": "Claude", "type": "select", "proxies": []string{"DIRECT"}}},
			"rules":        []any{"DST-PORT," + originPort + ",Claude", "MATCH,DIRECT"}},
		assigned: map[string]string{"claude": allPoolID},
		isp: ISPSettings{Protocol: "socks5", Host: br.IP.String(), Port: br.Port, Username: login, Password: password, Generation: "fixture-generation",
			Services: map[string]bool{"claude": true}, KillSwitch: true},
	}
	cards := []xkeen.ServiceRouteView{{RoutingService: xkeen.RoutingService{ID: "claude", Name: "Claude"}}}
	if _, err = render(&p, cards, map[string]cardEndpoint{allPoolID: {name: group, members: members}}, true); err != nil {
		t.Fatal(err)
	}
	start("mihomo.yaml", mihomo, p.doc, "-d", root, "-f")
	api := coreAPI{base: "http://" + str(p.doc["external-controller"]), secret: "fixture-isp-chain", client: &http.Client{Timeout: 3 * time.Second}}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(proxyPort))
	proxiedClient := func(keepAlive bool) *http.Client {
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: addr})
		tr.DisableKeepAlives = !keepAlive
		t.Cleanup(tr.CloseIdleConnections)
		return &http.Client{Transport: tr, Timeout: 1500 * time.Millisecond}
	}
	client := proxiedClient(false)
	existing := proxiedClient(true)
	observedSocket := func() (string, error) {
		resp, err := existing.Get(origin.URL)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || string(body) != ispIP {
			return "", fmt.Errorf("unexpected peer %q", body)
		}
		return resp.Header.Get("X-Observed-Socket"), nil
	}
	fetch := func() (string, bool) {
		resp, err := client.Get(origin.URL)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return string(body), err == nil && resp.StatusCode == 200
	}
	expectVPN := func(want string) {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			seen, ok := fetch()
			if ok && seen != ispIP {
				t.Fatalf("origin saw %q, want %q", seen, ispIP)
			}
			if ok && lastVPN.Load() == want && probesA.Load() > 0 && probesB.Load() > 0 {
				t.Logf("ISP socket peer %s, destination socket peer %s", want, seen)
				return
			}
			time.Sleep(70 * time.Millisecond)
		}
		t.Fatalf("pool did not reach %s: ISP peer %v, origin hits %d, probe counts %d/%d", want, lastVPN.Load(), hits.Load(), probesA.Load(), probesB.Load())
	}
	udpFetch := func() (string, error) {
		conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: udpPort})
		if err != nil {
			return "", err
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err = conn.Write([]byte("egress")); err != nil {
			return "", err
		}
		var response [64]byte
		n, err := conn.Read(response[:])
		return string(response[:n]), err
	}
	expectUDP := func() {
		t.Helper()
		// UDP promises no delivery: a datagram lost under load is sent again,
		// as a client would. A wrong origin fails at once.
		var ip string
		var err error
		for range 3 {
			ip, err = udpFetch()
			var timeout net.Error
			if !errors.As(err, &timeout) || !timeout.Timeout() {
				break
			}
		}
		if err != nil || ip != ispIP {
			t.Fatalf("UDP origin expected ISP IP, saw %q: %v", ip, err)
		}
	}
	expectVPN(a)
	expectUDP()
	initialSocket, err := observedSocket()
	if err != nil || initialSocket == "" {
		t.Fatal("opening long-lived connection", err)
	}
	// The panel moves the pool to the other member, as MaintainPools does.
	switched.Store(true)
	if err := api.selectPoolMember(ctx, group, members[1].key); err != nil {
		t.Fatal(err)
	}
	expectVPN(b)
	expectUDP()
	if current, err := observedSocket(); err != nil || current != initialSocket {
		t.Fatal("existing connection did not retain its ISP socket during switch", current, err)
	}
	unavailable.Store(true)
	sessions.Range(func(key, value any) bool { key.(net.Conn).Close(); return true })
	before := hits.Load()
	if _, ok := fetch(); ok || hits.Load() != before {
		t.Fatal("origin received a new request during the ISP outage")
	}
	if _, err := observedSocket(); err == nil || hits.Load() != before {
		t.Fatal("existing client delivered a request after losing the ISP")
	}
	beforeUDP := udpHits.Load()
	if _, err := udpFetch(); err == nil || udpHits.Load() != beforeUDP {
		t.Fatal("UDP origin received a new request during the ISP outage")
	}
	unavailable.Store(false)
	expectVPN(b)
	expectUDP()
	if leaks.Load() != 0 || wrongVPN.Load() != 0 {
		t.Fatalf("unexpected socket sources: origin=%d ISP=%d", leaks.Load(), wrongVPN.Load())
	}
}
