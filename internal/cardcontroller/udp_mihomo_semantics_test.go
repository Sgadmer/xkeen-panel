package cardcontroller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Plan 1.7, on the real core: the model used by TestUDPNeverEscapesDirect.
// A rule whose adapter has no UDP is skipped; with nothing after it Mihomo
// sends the datagram DIRECT (control), and an identical predicate pointing to
// a REJECT group right after it stops the datagram (the panel's terminal).
func TestMihomoUDPSkipAndTerminal(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := echo.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = echo.WriteTo(buf[:n], from)
		}
	}()
	target := echo.LocalAddr().(*net.UDPAddr)
	predicate := "IP-CIDR,127.0.0.1/32"

	for _, tc := range []struct {
		name    string
		rules   []string
		arrives bool
	}{
		{"control: no UDP adapter and no terminal falls to DIRECT", []string{predicate + ",g-noudp,no-resolve"}, true},
		{"panel terminal after the rule rejects", []string{predicate + ",g-noudp,no-resolve", predicate + ",g-reject,no-resolve", "MATCH,DIRECT"}, false},
		{"terminal MATCH pair rejects", []string{"MATCH,g-noudp", "MATCH,g-reject"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			port := freeTCPPort(t)
			cfg := map[string]any{
				"socks-port": port, "allow-lan": false, "mode": "rule", "log-level": "silent", "ipv6": false,
				"proxies": []any{map[string]any{"name": "NoUDP", "type": "http", "server": "127.0.0.1", "port": 1}},
				"proxy-groups": []any{
					map[string]any{"name": "g-noudp", "type": "select", "proxies": []string{"NoUDP"}},
					map[string]any{"name": "g-reject", "type": "select", "proxies": []string{"REJECT"}},
				},
				"rules": tc.rules,
			}
			raw, _ := json.Marshal(cfg)
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { cancel(); _ = cmd.Wait() }()
			got := socksUDPRoundTrip(t, port, target)
			if got != tc.arrives {
				t.Fatalf("datagram arrived=%v, want %v", got, tc.arrives)
			}
		})
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// socksUDPRoundTrip sends one datagram through Mihomo's SOCKS5 UDP relay and
// reports whether the echo came back.
func socksUDPRoundTrip(t *testing.T, port int, target *net.UDPAddr) bool {
	t.Helper()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	var ctrl net.Conn
	var err error
	for deadline := time.Now().Add(8 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if ctrl, err = net.DialTimeout("tcp4", addr, time.Second); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("core did not open SOCKS port: %v", err)
		}
	}
	defer ctrl.Close()
	_ = ctrl.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err = ctrl.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	hello := make([]byte, 2)
	if _, err = io.ReadFull(ctrl, hello); err != nil || hello[1] != 0 {
		t.Fatalf("socks hello: %v %v", hello, err)
	}
	if _, err = ctrl.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 10)
	if _, err = io.ReadFull(ctrl, reply); err != nil || reply[1] != 0 || reply[3] != 1 {
		t.Fatalf("udp associate: %v %v", reply, err)
	}
	relay := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(binary.BigEndian.Uint16(reply[8:10]))}
	conn, err := net.DialUDP("udp4", nil, relay)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	frame := []byte{0, 0, 0, 1}
	frame = append(frame, target.IP.To4()...)
	frame = binary.BigEndian.AppendUint16(frame, uint16(target.Port))
	frame = append(frame, []byte("xkp-udp-probe")...)
	buf := make([]byte, 2048)
	for attempt := 0; attempt < 3; attempt++ {
		if _, err = conn.Write(frame); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
		if n, err := conn.Read(buf); err == nil && n >= 10 && string(buf[10:n]) == "xkp-udp-probe" {
			return true
		}
	}
	return false
}
