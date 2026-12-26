package cardcontroller

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"

	"xkeen-panel/internal/xkeen"
)

// The panel checks the members of a pool one by one, each through its own
// private entrance (see route_listener.go). Nothing here opens a socket to
// the internet by itself: every packet goes into the core on 127.0.0.1 and
// leaves through that member's server, or not at all.

const (
	poolSTUNHost        = "stun.cloudflare.com"
	poolSTUNPort        = 3478
	memberCheckParallel = 8
)

var errMemberCheck = errors.New("не удалось проверить участников пула")

// exitControlTargets answer 204 without content. Two independent sites, so
// one site's outage does not fail a server.
var exitControlTargets = []string{"https://www.gstatic.com/generate_204", "https://cp.cloudflare.com/generate_204"}

// eachMember runs check for every index, a few at a time, and reports
// whether every check ran to its end (none was cut by the deadline).
func eachMember(ctx context.Context, n int, check func(context.Context, int)) bool {
	jobs := make(chan int, n)
	for i := range n {
		jobs <- i
	}
	close(jobs)
	done := make([]bool, n)
	var wg sync.WaitGroup
	for range min(memberCheckParallel, n) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				check(ctx, i)
				done[i] = ctx.Err() == nil
			}
		})
	}
	wg.Wait()
	for _, ok := range done {
		if !ok {
			return false
		}
	}
	return true
}

func validRoutes(routes []routeListener, limit int) bool {
	if len(routes) == 0 || len(routes) > limit {
		return false
	}
	for _, r := range routes {
		if !r.valid() {
			return false
		}
	}
	return true
}

// checkMembersUDP sends a STUN request through every member. The core would
// resolve a name in a UDP request with its own DNS, outside the member's
// tunnel, so the STUN server is first resolved by DNS-over-HTTPS through
// that same tunnel and only its address goes into the UDP request.
func checkMembersUDP(parent context.Context, routes []routeListener) ([]xkeen.PoolUDPResult, error) {
	return checkMembersUDPVia(parent, routes, stunServer)
}

// stunServer finds the public STUN server through the member's own tunnel.
func stunServer(ctx context.Context, route routeListener) (netip.AddrPort, error) {
	addr, err := resolveThrough(ctx, route, poolSTUNHost)
	if err != nil {
		return netip.AddrPort{}, err
	}
	return netip.AddrPortFrom(addr, poolSTUNPort), nil
}

func checkMembersUDPVia(parent context.Context, routes []routeListener, server func(context.Context, routeListener) (netip.AddrPort, error)) ([]xkeen.PoolUDPResult, error) {
	if !validRoutes(routes, xkeen.PoolUDPBatch) {
		return nil, errMemberCheck
	}
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	out := make([]xkeen.PoolUDPResult, len(routes))
	complete := eachMember(ctx, len(routes), func(ctx context.Context, i int) {
		out[i].STUN = stunThrough(ctx, routes[i], server)
	})
	if !complete {
		return nil, errMemberCheck
	}
	return out, nil
}

func stunThrough(parent context.Context, route routeListener, server func(context.Context, routeListener) (netip.AddrPort, error)) bool {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	target, err := server(ctx, route)
	if err != nil || !target.IsValid() {
		return false
	}
	conn, err := dialRouteUDP(ctx, route, target.Addr(), int(target.Port()))
	if err != nil {
		return false
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	reply := make([]byte, 1500)
	for attempt := 0; attempt < 2 && ctx.Err() == nil; attempt++ {
		request := xkeen.STUNRequest()
		until := time.Now().Add(2 * time.Second)
		if until.After(deadline) {
			until = deadline
		}
		if conn.SetDeadline(until) != nil {
			return false
		}
		if _, err := conn.Write(request); err != nil {
			return false
		}
		for {
			n, err := conn.Read(reply)
			if err != nil {
				break
			}
			if xkeen.STUNAnswer(request, reply[:n]) {
				return true
			}
		}
	}
	return false
}

// resolveThrough asks 1.1.1.1 (DNS-over-HTTPS) for an IPv4 address of host
// through the given entrance. Only a public address is accepted.
func resolveThrough(ctx context.Context, route routeListener, host string) (netip.Addr, error) {
	client, err := newLANDoH(route, nil)
	if err != nil {
		return netip.Addr{}, err
	}
	defer client.CloseIdleConnections()
	query, err := dnsQueryA(host)
	if err != nil {
		return netip.Addr{}, err
	}
	answer, err := queryLANDoH(ctx, client, query)
	if err != nil {
		return netip.Addr{}, err
	}
	for _, a := range dnsAnswersA(query, answer) {
		if a.IsGlobalUnicast() && !a.IsPrivate() {
			return a, nil
		}
	}
	return netip.Addr{}, errMemberCheck
}

func dnsQueryA(host string) ([]byte, error) {
	q := make([]byte, 12, 64)
	if _, err := rand.Read(q[:2]); err != nil {
		return nil, err
	}
	q[2], q[5] = 1, 1 // recursion desired; one question
	if len(host) == 0 || len(host) > 253 {
		return nil, errMemberCheck
	}
	start := 0
	for i := 0; i <= len(host); i++ {
		if i < len(host) && host[i] != '.' {
			continue
		}
		label := host[start:i]
		if len(label) == 0 || len(label) > 63 {
			return nil, errMemberCheck
		}
		q = append(q, byte(len(label)))
		q = append(q, label...)
		start = i + 1
	}
	return append(q, 0, 0, 1, 0, 1), nil // root, type A, class IN
}

// skipName steps over a (possibly compressed) DNS name and returns the
// offset after it, or -1.
func skipName(b []byte, off int) int {
	for off < len(b) {
		n := int(b[off])
		switch {
		case n == 0:
			return off + 1
		case n&0xc0 == 0xc0:
			if off+2 > len(b) {
				return -1
			}
			return off + 2
		case n&0xc0 != 0:
			return -1
		default:
			off += 1 + n
		}
	}
	return -1
}

// dnsAnswersA returns the A records of a successful answer to query.
func dnsAnswersA(query, b []byte) []netip.Addr {
	if len(b) < 12 || len(query) < 12 || b[0] != query[0] || b[1] != query[1] || b[2]&0x80 == 0 || b[3]&0x0f != 0 ||
		binary.BigEndian.Uint16(b[4:]) != 1 {
		return nil
	}
	off := skipName(b, 12)
	if off < 0 || off+4 > len(b) {
		return nil
	}
	off += 4
	var out []netip.Addr
	for range binary.BigEndian.Uint16(b[6:]) {
		off = skipName(b, off)
		if off < 0 || off+10 > len(b) {
			return out
		}
		typ, class := binary.BigEndian.Uint16(b[off:]), binary.BigEndian.Uint16(b[off+2:])
		size := int(binary.BigEndian.Uint16(b[off+8:]))
		off += 10
		if off+size > len(b) {
			return out
		}
		if typ == 1 && class == 1 && size == 4 {
			out = append(out, netip.AddrFrom4([4]byte(b[off:off+4])))
		}
		off += size
	}
	return out
}

// checkMemberExits tries the whole chain «member → exit proxy → internet»
// for every member: the proxy is reached only through the member's own
// entrance, and the proxy itself resolves the control sites. roots and
// targets are nil in production (system roots, exitControlTargets).
func checkMemberExits(parent context.Context, routes []routeListener, exit xkeen.PoolExit, roots *x509.CertPool, targets []string) ([]bool, error) {
	if !validRoutes(routes, exitCheckBatch) || !exit.Valid() {
		return nil, errMemberCheck
	}
	if targets == nil {
		targets = exitControlTargets
	}
	ctx, cancel := context.WithTimeout(parent, 19*time.Second)
	defer cancel()
	out := make([]bool, len(routes))
	complete := eachMember(ctx, len(routes), func(ctx context.Context, i int) {
		out[i] = exitThrough(ctx, routes[i], exit, roots, targets)
	})
	if !complete {
		return nil, errMemberCheck
	}
	return out, nil
}

func exitThrough(ctx context.Context, route routeListener, exit xkeen.PoolExit, roots *x509.CertPool, targets []string) bool {
	host := netip.MustParseAddr(exit.Host)
	proxy := &url.URL{Scheme: exit.Protocol, Host: net.JoinHostPort(exit.Host, strconv.Itoa(exit.Port))}
	if exit.Username != "" {
		proxy.User = url.UserPassword(exit.Username, exit.Password)
	}
	tr := &http.Transport{
		Proxy: http.ProxyURL(proxy), DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			if addr != proxy.Host {
				return nil, errMemberCheck
			}
			dialCtx, stop := context.WithTimeout(dialCtx, 6*time.Second)
			defer stop()
			return dialRouteTCP(dialCtx, route, host, exit.Port)
		},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, target := range targets {
		attempt, stop := context.WithTimeout(ctx, 6*time.Second)
		req, _ := http.NewRequestWithContext(attempt, http.MethodGet, target, nil)
		resp, err := client.Do(req)
		ok := err == nil && resp.StatusCode == http.StatusNoContent
		if resp != nil {
			resp.Body.Close()
		}
		stop()
		if ok {
			return true
		}
	}
	return false
}
