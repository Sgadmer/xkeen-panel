package landns

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func wireName(name string) []byte {
	var b []byte
	for _, s := range strings.Split(name, ".") {
		b = append(b, byte(len(s)))
		b = append(b, s...)
	}
	return append(b, 0)
}

func query(name string, edns uint16) []byte {
	b := []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	b = append(b, wireName(name)...)
	b = append(b, 0, 1, 0, 1)
	if edns != 0 {
		b[11] = 1
		b = append(b, 0, 0, typeOPT, byte(edns>>8), byte(edns), 0, 0, 0, 0, 0, 0)
	}
	return b
}

func response(name string, count int) []byte {
	b := query(name, 0)
	b[2], b[3], b[7] = 0x81, 0x80, byte(count)
	for i := 0; i < count; i++ {
		b = append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 192, 0, 2, byte(i+1))
	}
	return b
}

func loopback(t *testing.T, ctx context.Context, fn resolver, hosts ...string) *Server {
	t.Helper()
	var ips []netip.Addr
	for _, raw := range hosts {
		ips = append(ips, netip.MustParseAddr(raw))
	}
	// The OS picks a free TCP port, but a UDP client may own the same
	// number. Retry a fresh ephemeral allocation only in the fixture.
	var err error
	for range 8 {
		var s *Server
		s, err = listen(ctx, net.ListenConfig{}, ips, 0, netip.Addr.IsLoopback, fn)
		if err == nil {
			t.Cleanup(s.Close)
			return s
		}
	}
	t.Fatal(err)
	return nil
}

func exchange(t *testing.T, conn net.Conn, request []byte) []byte {
	t.Helper()
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if conn.LocalAddr().Network() == "tcp" {
		if _, err := conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(request)))); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(request); err != nil {
			t.Fatal(err)
		}
		var size [2]byte
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, word(size[:], 0))
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatal(err)
		}
		return buf
	}
	if _, err := conn.Write(request); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, maxMessage)
	n, err := conn.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	return b[:n]
}

func TestDualStackAndTruncation(t *testing.T) {
	answer := response("example.org", 42)
	s := loopback(t, t.Context(), func(ctx context.Context, name string, b []byte) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok || name != "example.org" {
			return nil, errors.New("wrong name or deadline")
		}
		return answer, nil
	}, "127.0.0.1", "::1")
	for _, ln := range s.tcp {
		for _, network := range []string{"tcp", "udp"} {
			conn, err := net.DialTimeout(network, ln.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			for _, edns := range []uint16{0, 256, 600, 1232} {
				request := query("ExAmpLe.ORG", edns)
				actual := exchange(t, conn, request)
				if network == "udp" && edns < 1232 {
					if len(actual) != len(query("example.org", 0)) || word(actual, 2)&0x8200 != 0x8200 || !bytes.Equal(actual[6:12], make([]byte, 6)) || !bytes.Equal(actual[12:], query("ExAmpLe.ORG", 0)[12:]) {
						t.Fatal("invalid truncated response")
					}
				} else if !bytes.Equal(actual, answer) {
					t.Fatal("full answer missing")
				}
			}
			conn.Close()
		}
	}
}

func TestValidationAndFailure(t *testing.T) {
	request := query("example.org", 0)
	q, ok := parseQuery(request)
	if !ok {
		t.Fatal("fixture")
	}
	for _, edit := range []func([]byte){
		func(b []byte) { b[2] = 0x81 }, func(b []byte) { b[2] = 0x29 }, func(b []byte) { b[5] = 2 },
		func(b []byte) { b[7] = 1 }, func(b []byte) { b[9] = 1 }, func(b []byte) { b[11] = 1 },
		func(b []byte) { b[12] = 64 }, func(b []byte) { b[13] = '.' }, func(b []byte) { b[12] = 0xc0; b[13] = 12 },
		func(b []byte) { b[q.end-3] = 252 }, func(b []byte) { b[q.end-1] = 3 },
	} {
		b := bytes.Clone(request)
		edit(b)
		if _, ok := parseQuery(b); ok {
			t.Fatal("invalid query accepted")
		}
	}
	edns := query("example.org", 4096)
	if large, ok := parseQuery(edns); !ok || large.udpSize != maxUDP {
		t.Fatal("EDNS limit")
	}
	edns[len(edns)-1] = 1
	if _, ok := parseQuery(edns); ok {
		t.Fatal("malformed EDNS accepted")
	}
	for i := range request {
		if _, ok := parseQuery(request[:i]); ok {
			t.Fatal("short query")
		}
	}
	base := response("example.org", 1)
	for i := range base {
		if q.matches(base[:i]) {
			t.Fatal("short answer")
		}
	}
	for _, edit := range []func([]byte){
		func(b []byte) { b[0]++ }, func(b []byte) { b[2] = 0 }, func(b []byte) { b[5] = 2 },
		func(b []byte) { b[13] = 'z' }, func(b []byte) { b[q.end-3] = 28 }, func(b []byte) { b[q.end-1] = 3 },
		func(b []byte) { b[q.end+1] = byte(q.end) },
	} {
		b := bytes.Clone(base)
		edit(b)
		if q.matches(b) {
			t.Fatal("mismatched answer accepted")
		}
	}
	other := append(bytes.Clone(base[:q.end]), wireName("unrelated.example")...)
	other = append(other, base[q.end+2:]...)
	if q.matches(other) {
		t.Fatal("unrelated owner")
	}
	s := loopback(t, t.Context(), func(_ context.Context, _ string, b []byte) ([]byte, error) {
		b[13] = 'x'
		switch b[1] {
		case 1:
			return nil, errors.New("not public")
		case 2:
			panic("sensitive upstream detail")
		default:
			b[2] = 0x81
			return b, nil
		}
	}, "127.0.0.1")
	for _, network := range []string{"tcp", "udp"} {
		conn, err := net.DialTimeout(network, s.tcp[0].Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		for id := byte(1); id <= 3; id++ {
			request[1] = id
			reply := exchange(t, conn, request)
			if !bytes.Equal(reply, q.failure(request)) || word(reply, 2)&15 != 2 {
				t.Fatal("expected SERVFAIL")
			}
		}
		conn.Close()
	}
}

func TestEDNSClientSubnetNeverReachesResolver(t *testing.T) {
	request := query("example.org", 1232)
	options := []byte{
		0, 8, 0, 7, 0, 1, 24, 0, 192, 0, 2,
		0, 10, 0, 8, 1, 2, 3, 4, 5, 6, 7, 8,
		0, 8, 0, 8, 0, 2, 32, 0, 0x20, 1, 0x0d, 0xb8,
	}
	binary.BigEndian.PutUint16(request[len(request)-2:], uint16(len(options)))
	want := append(bytes.Clone(request),
		0, 12, 0, 7, 0, 0, 0, 0, 0, 0, 0,
		0, 10, 0, 8, 1, 2, 3, 4, 5, 6, 7, 8,
		0, 12, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0)
	request = append(request, options...)
	answer := response("example.org", 1)
	s := loopback(t, t.Context(), func(_ context.Context, _ string, packet []byte) ([]byte, error) {
		if !bytes.Equal(packet, want) {
			return nil, errors.New("ECS not redacted or another option modified")
		}
		return answer, nil
	}, "127.0.0.1")
	for _, network := range []string{"udp", "tcp"} {
		conn, err := net.DialTimeout(network, s.tcp[0].Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(exchange(t, conn, request), answer) {
			t.Fatal("ECS redaction failed on", network)
		}
		conn.Close()
	}
}

func TestSourceRestrictions(t *testing.T) {
	local := []netip.Prefix{netip.MustParsePrefix("192.168.10.1/24"), netip.MustParsePrefix("fd00::1/64")}
	for _, addr := range []string{"192.168.10.47", "10.0.0.3", "169.254.2.7", "fe80::2%test", "fd00::2"} {
		if !validSource(netip.MustParseAddr(addr), local) {
			t.Fatal("LAN address denied")
		}
	}
	for _, addr := range []string{"192.168.10.1", "192.168.10.0", "192.168.10.255", "fd00::1", "192.0.2.2", "2001:db8::2", "::", "::1", "127.0.0.1", "ff02::1", "224.0.0.1"} {
		if validSource(netip.MustParseAddr(addr), local) {
			t.Fatal("non-client allowed")
		}
	}
	fn := func(context.Context, string, []byte) ([]byte, error) { return nil, nil }
	if _, err := Listen(t.Context(), "", 11553, fn); err == nil {
		t.Fatal("wildcard bind permitted")
	}
	if _, err := Listen(t.Context(), "not-a-real-interface", 11553, fn); err == nil {
		t.Fatal("unbound fallback")
	}
}

func TestCancellationAndBound(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{}, 1)
	s := loopback(t, ctx, func(ctx context.Context, _ string, _ []byte) ([]byte, error) {
		started <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}, "127.0.0.1")
	for i := 0; i < maxClients; i++ {
		s.pending <- struct{}{}
	}
	addr := s.tcp[0].Addr().String()
	u, err := net.DialTimeout("udp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	request := query("example.org", 0)
	if reply := exchange(t, u, request); word(reply, 2)&15 != 2 {
		t.Fatal("overload must fail closed")
	}
	for i := 0; i < maxClients; i++ {
		<-s.pending
	}
	tcp, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	if _, err := tcp.Write([]byte{0}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Write(request); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("resolver not called")
	}
	cancel()
	done := make(chan struct{})
	go func() { s.Close(); s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked closing sockets")
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}
