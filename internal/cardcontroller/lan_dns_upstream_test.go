package cardcontroller

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func lanUpstreamFixtureQuery() []byte {
	return []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0, 0, 1, 0, 1}
}

func TestLANDoHBoundedExchange(t *testing.T) {
	packet := lanUpstreamFixtureQuery()
	answer := bytes.Clone(packet)
	answer[2] |= 0x80
	for _, mode := range []string{"success", "retry", "servfail", "redirect", "bad-id", "query", "short", "oversized", "bad-type", "transport"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: exitLookupTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				wantHost := []string{"1.1.1.1", "1.0.0.1"}[calls-1]
				data, err := io.ReadAll(req.Body)
				req.Body.Close()
				deadline, ok := req.Context().Deadline()
				if err != nil || !bytes.Equal(data, packet) || req.Method != "POST" || req.URL.String() != "https://"+wantHost+"/dns-query" ||
					req.Header.Get("Content-Type") != lanDoHMediaType || req.Header.Get("Accept") != lanDoHMediaType || !ok ||
					time.Until(deadline) > 5*time.Second || calls == 1 && time.Until(deadline) > 2500*time.Millisecond {
					t.Fatal("invalid or unbounded DNS exchange")
				}
				body := bytes.Clone(answer)
				status := http.StatusOK
				h := http.Header{"Content-Type": {lanDoHMediaType}}
				switch mode {
				case "servfail":
					if calls == 1 {
						body[3] |= 2
					}
				case "retry":
					if calls == 1 {
						status = 503
					}
				case "redirect":
					status = 307
					h.Set("Location", "https://example.invalid/private")
				case "bad-id":
					body[0]++
				case "query":
					body = packet
				case "short":
					body = body[:10]
				case "oversized":
					body = append(body, make([]byte, 65536)...)
				case "bad-type":
					h.Set("Content-Type", "text/plain")
				case "transport":
					return nil, errors.New("private-proxy-message")
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(bytes.NewReader(body))}, nil
			}), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			got, err := queryLANDoH(t.Context(), client, packet)
			if mode == "success" || mode == "retry" || mode == "servfail" {
				if err != nil || !bytes.Equal(got, answer) || calls != map[string]int{"success": 1, "retry": 2, "servfail": 2}[mode] {
					t.Fatal("bad answer or retry", err)
				}
			} else if got != nil || err != errLANDoH || calls != 2 {
				t.Fatal("failed response escaped the protected chain", err)
			}
		})
	}
}

func TestLANDoHRejectsUnsafeInput(t *testing.T) {
	if _, err := newLANDoH(nil, nil); err == nil {
		t.Fatal("accepted missing worker")
	}
	client := &http.Client{Transport: exitLookupTransport(func(req *http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached the network")
		return nil, nil
	})}
	for _, packet := range [][]byte{nil, make([]byte, 11), make([]byte, 4097), {1, 2, 128, 0, 0, 1, 0, 0, 0, 0, 0, 0}} {
		if _, err := queryLANDoH(t.Context(), client, packet); err == nil {
			t.Fatal("malformed DNS input accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := queryLANDoH(ctx, client, lanUpstreamFixtureQuery()); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost")
	}
}

// The only listener is a simulated local worker. It never forwards a byte.
// Observe both VLESS destinations before rejecting the proxy or upstream TLS.
func TestLANDoHPinnedWorkerAndMandatoryProxy(t *testing.T) {
	seed := httptest.NewTLSServer(http.NotFoundHandler())
	cert := seed.TLS.Certificates[0]
	seed.Close()
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	pin := sha256.Sum256(cert.Certificate[0])
	for _, protocol := range []string{"vpn", "http", "socks5"} {
		t.Run(protocol, func(t *testing.T) {
			ln, err := tls.Listen("tcp4", "127.0.0.1:0", config)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			w := map[string]any{"name": nodePrefix + strings.Repeat("1", 64), "type": "vless", "server": "127.0.0.1", "tls": true,
				"port": ln.Addr().(*net.TCPAddr).Port, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "fingerprint": hex.EncodeToString(pin[:]), "servername": "fixture"}
			for _, bad := range []ISPSettings{{}, {Host: "127.0.0.1", Port: 8080, Protocol: "http"}, {Host: "example.invalid", Port: 1080, Protocol: "socks5"}} {
				if _, err := newLANDoH(w, &bad); err == nil {
					t.Fatal("unsafe proxy accepted")
				}
			}
			var proxy *ISPSettings
			if protocol != "vpn" {
				proxy = &ISPSettings{Protocol: protocol, Host: "192.0.2.12", Port: 10000, Username: "fixture", Password: "fixture-password"}
			}
			client, err := newLANDoH(w, proxy)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			w["port"] = 0 // Worker selection must be immutable.
			if proxy != nil {
				proxy.Host = "192.0.2.55"
			}
			for _, target := range []string{"https://example.invalid/dns-query", "http://1.1.1.1/dns-query", "https://1.1.1.1/private"} {
				if _, err := client.Post(target, lanDoHMediaType, bytes.NewReader(lanUpstreamFixtureQuery())); err == nil {
					t.Fatal("unexpected target allowed")
				}
			}
			done := make(chan bool, 1)
			go func() {
				for _, host := range []string{"1.1.1.1", "1.0.0.1"} {
					conn, err := ln.Accept()
					if err != nil {
						done <- false
						return
					}
					conn.SetDeadline(time.Now().Add(2 * time.Second))
					ok := rejectLANDoHFixture(conn, protocol, host, config)
					conn.Close()
					if !ok {
						done <- false
						return
					}
				}
				done <- true
			}()
			if data, err := queryLANDoH(t.Context(), client, lanUpstreamFixtureQuery()); data != nil || err != errLANDoH {
				t.Fatal("private error or unverified answer", err)
			}
			select {
			case ok := <-done:
				if !ok {
					t.Fatal("unexpected handshake or destination")
				}
			case <-time.After(time.Second):
				t.Fatal("did not observe both attempts")
			}
			ln.Close()
			if _, err := queryLANDoH(t.Context(), client, lanUpstreamFixtureQuery()); err != errLANDoH {
				t.Fatal("worker failure allowed another route", err)
			}
		})
	}
}

func rejectLANDoHFixture(conn net.Conn, protocol, host string, config *tls.Config) bool {
	var header [26]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil || header[18] != 1 || header[21] != 1 {
		return false
	}
	addr, port := net.IP(header[22:]).String(), int(binary.BigEndian.Uint16(header[19:21]))
	if _, err := conn.Write([]byte{0, 0}); err != nil {
		return false
	}
	if protocol == "vpn" {
		return addr == host && port == 443 && tls.Server(conn, config).Handshake() != nil
	}
	if addr != "192.0.2.12" || port != 10000 {
		return false
	}
	if protocol == "http" {
		r, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil || r.Method != "CONNECT" || r.Host != host+":443" || r.Header.Get("Proxy-Authorization") == "" {
			return false
		}
		_, err = io.WriteString(conn, "HTTP/1.1 407 fixture-password\r\nContent-Length: 0\r\n\r\n")
		return err == nil
	}
	var hello [2]byte
	if _, err := io.ReadFull(conn, hello[:]); err != nil || hello[0] != 5 {
		return false
	}
	methods := make([]byte, int(hello[1]))
	if _, err := io.ReadFull(conn, methods); err != nil || !bytes.Contains(methods, []byte{2}) {
		return false
	}
	_, err := conn.Write([]byte{5, 255})
	return err == nil
}
