// Package landns serves single-question DNS on a selected LAN interface.
// The caller owns the resolution policy. There is no implicit upstream.
package landns

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const (
	maxClients     = 32
	maxMessage     = 65535
	resolveTimeout = 8 * time.Second
	idleTimeout    = 10 * time.Second
	writeTimeout   = 3 * time.Second
)

type resolver = func(context.Context, string, []byte) ([]byte, error)

type Server struct {
	ctx        context.Context
	cancel     context.CancelFunc
	closeOnce  sync.Once
	wg         sync.WaitGroup
	udp        []*net.UDPConn
	tcp        []*net.TCPListener
	allow      func(netip.Addr) bool
	resolve    resolver
	tcpClients chan struct{}
	preparing  chan struct{}
	policy     Policy
	limits     capacity
	shared     shared
	pending    chan struct{}
}

func validSource(addr netip.Addr, local []netip.Prefix) bool {
	addr = addr.WithZone("").Unmap()
	if !addr.IsPrivate() && !addr.IsLinkLocalUnicast() {
		return false
	}
	// In particular, never accept our own upstream traffic as a new request.
	for _, p := range local {
		if addr == p.Addr().Unmap() {
			return false
		}
		if addr.Is4() && p.Addr().Is4() && p.Bits() <= 30 && p.Contains(addr) {
			if addr == p.Masked().Addr() || !p.Contains(addr.Next()) {
				return false
			}
		}
	}
	return true
}

// Listen requires both address families and transports. No socket is exposed
// before its device binding is installed. Cancel ctx or call Close to stop.
func Listen(ctx context.Context, iface string, port int, resolve resolver, options ...Policy) (*Server, error) {
	if iface == "" || port < 1 || port > 65535 || len(options) > 1 || (resolve == nil && (len(options) == 0 || options[0].Plan == nil && options[0].PlanFor == nil)) {
		return nil, errors.New("не заданы параметры DNS для локальной сети")
	}
	config, err := deviceConfig(iface)
	if err != nil {
		return nil, err
	}
	nic, err := net.InterfaceByName(iface)
	if err != nil || nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
		return nil, errors.New("интерфейс локальной сети недоступен")
	}
	addresses, err := nic.Addrs()
	if err != nil || len(addresses) == 0 {
		return nil, errors.New("не определены адреса локальной сети")
	}
	local := make([]netip.Prefix, 0, len(addresses))
	for _, addr := range addresses {
		p, err := netip.ParsePrefix(addr.String())
		if err != nil {
			return nil, errors.New("не удалось проверить адрес локальной сети")
		}
		local = append(local, p)
	}
	return listen(ctx, config, []netip.Addr{netip.IPv4Unspecified(), netip.IPv6Unspecified()}, port,
		func(a netip.Addr) bool { return validSource(a, local) }, resolve, options...)
}

// ListenLocal serves programs on the router itself, on 127.0.0.1 only.
func ListenLocal(ctx context.Context, port int, policy Policy) (*Server, error) {
	if port < 1 || port > 65535 || policy.Plan == nil {
		return nil, errors.New("не заданы параметры служебного DNS")
	}
	return listen(ctx, net.ListenConfig{}, []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}, port, netip.Addr.IsLoopback, nil, policy)
}

// Only ListenLocal and package tests pass loopback addresses and an unbound config.
func listen(parent context.Context, config net.ListenConfig, hosts []netip.Addr, port int, allow func(netip.Addr) bool, resolve resolver, options ...Policy) (*Server, error) {
	ctx, cancel := context.WithCancel(parent)
	s := &Server{ctx: ctx, cancel: cancel, allow: allow, resolve: resolve, tcpClients: make(chan struct{}, maxClients), preparing: make(chan struct{}, 2*maxClients), pending: make(chan struct{}, maxClients)}
	if len(options) > 0 {
		s.policy = options[0]
	}
	for _, host := range hosts {
		family := "4"
		if host.Is6() {
			family = "6"
		}
		addr := net.JoinHostPort(host.String(), strconv.Itoa(port))
		ln, err := config.Listen(ctx, "tcp"+family, addr)
		if err != nil {
			s.Close()
			return nil, err
		}
		s.tcp = append(s.tcp, ln.(*net.TCPListener))
		if port == 0 {
			port = ln.Addr().(*net.TCPAddr).Port
			addr = net.JoinHostPort(host.String(), strconv.Itoa(port))
		}
		pc, err := config.ListenPacket(ctx, "udp"+family, addr)
		if err != nil {
			s.Close()
			return nil, err
		}
		s.udp = append(s.udp, pc.(*net.UDPConn))
	}
	if err := ctx.Err(); err != nil {
		s.Close()
		return nil, err
	}
	for i := range s.tcp {
		s.wg.Go(func() { s.serveTCP(s.tcp[i]) })
		s.wg.Go(func() { s.serveUDP(s.udp[i]) })
	}
	context.AfterFunc(ctx, s.Close)
	return s, nil
}

// Close is idempotent and also interrupts clients waiting for a TCP frame.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		for _, ln := range s.tcp {
			_ = ln.Close()
		}
		for _, pc := range s.udp {
			_ = pc.Close()
		}
		s.wg.Wait()
	})
}

func (s *Server) serveUDP(pc *net.UDPConn) {
	defer s.cancel()
	buf := make([]byte, maxMessage)
	for {
		n, client, err := pc.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if !s.allow(client.Addr()) {
			continue
		}
		q, ok := parseQuery(buf[:n])
		if !ok {
			continue
		}
		select {
		case s.preparing <- struct{}{}:
			packet := append([]byte(nil), buf[:n]...)
			s.wg.Go(func() {
				reply := s.answer(q, packet, true, client.Addr())
				_, _ = pc.WriteToUDPAddrPort(reply, client)
			})
		default:
			s.record(Unknown, Overload, 0)
			_, _ = pc.WriteToUDPAddrPort(q.failure(buf[:n]), client)
		}
	}
}

func (s *Server) serveTCP(ln *net.TCPListener) {
	defer s.cancel()
	for {
		conn, err := ln.AcceptTCP()
		if err != nil {
			return
		}
		if !s.allow(conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()) {
			conn.Close()
			continue
		}
		select {
		case s.tcpClients <- struct{}{}:
			s.wg.Go(func() {
				defer func() { <-s.tcpClients }()
				defer conn.Close()
				stop := context.AfterFunc(s.ctx, func() { conn.Close() })
				defer stop()
				s.handleTCP(conn)
			})
		default:
			s.record(Unknown, TCPFull, 0)
			conn.Close()
		}
	}
}

func (s *Server) handleTCP(conn *net.TCPConn) {
	var prefix [2]byte
	client := conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
	for i := 0; i < 64 && s.ctx.Err() == nil; i++ {
		if conn.SetReadDeadline(time.Now().Add(idleTimeout)) != nil {
			return
		}
		s.limits.idle.Add(1)
		_, readErr := io.ReadFull(conn, prefix[:])
		s.limits.idle.Add(-1)
		if readErr != nil {
			return
		}
		n := int(binary.BigEndian.Uint16(prefix[:]))
		if n < headerLen {
			return
		}
		packet := make([]byte, n)
		if _, err := io.ReadFull(conn, packet); err != nil {
			return
		}
		q, ok := parseQuery(packet)
		if !ok {
			return
		}
		reply := s.answer(q, packet, false, client)
		binary.BigEndian.PutUint16(prefix[:], uint16(len(reply)))
		if conn.SetWriteDeadline(time.Now().Add(writeTimeout)) != nil {
			return
		}
		if _, err := conn.Write(prefix[:]); err != nil {
			return
		}
		if _, err := conn.Write(reply); err != nil {
			return
		}
	}
}

// The socket budget, classification workers and upstream calls are separate.
// No slow network call can hold a classification slot. A callback ignoring
// cancellation keeps its reservation until it actually returns.
func (s *Server) answer(q question, packet []byte, udp bool, client netip.Addr) []byte {
	start := time.Now()
	route, ok := s.reserve(q.name, client)
	if udp {
		<-s.preparing
	}
	wire := q.upstreamPacket(packet)
	key := flightKey(route, wire)
	other, own := s.shared.join(key, ok)
	if other == nil && !ok && route.Kind != Unknown {
		route, ok = s.wait(q.name, route, client)
		key = flightKey(route, wire)
		other, own = s.shared.join(key, ok)
	}
	if other != nil {
		if ok {
			s.release(route, client)
		}
		return s.follow(other, q, route, packet, udp, start)
	}
	if !ok {
		issue := Overload
		if route.Resolve == nil {
			issue = NoRoute
		}
		s.finish(q, route, issue, time.Since(start))
		return q.failure(packet)
	}
	ctx, cancel := context.WithTimeout(s.ctx, resolveTimeout)
	defer cancel()
	type result struct {
		b     []byte
		issue Issue
	}
	done := make(chan result, 1)
	go func() {
		res := result{issue: Upstream}
		defer func() {
			if recover() != nil {
				res = result{issue: Upstream}
			}
			s.release(route, client)
			if own != nil {
				s.shared.land(key, own, res.b, res.issue)
			}
			done <- res
		}()
		if route.Cache != nil {
			if hit := route.Cache.Get(route.Key, wire, time.Now()); hit != nil {
				res = result{b: hit, issue: Cached}
				return
			}
		}
		reply, err := route.Resolve(ctx, q.name, wire)
		if errors.Is(err, context.DeadlineExceeded) {
			res.issue = Timeout
			return
		}
		if err != nil {
			return
		}
		if !q.matches(reply) {
			res.issue = Invalid
			return
		}
		res = result{b: reply}
		switch reply[3] & 15 {
		case 0:
			if route.Cache != nil && ctx.Err() == nil {
				route.Cache.Put(route.Key, wire, reply, time.Now())
			}
		case 3: // NXDOMAIN is a valid negative answer.
		case 2:
			res.issue = ServFail
		default:
			res.issue = OtherCode
		}
	}()
	select {
	case res := <-done:
		if ctx.Err() == nil {
			s.finish(q, route, res.issue, time.Since(start))
			if res.b == nil {
				return q.failure(packet)
			}
			if udp && len(res.b) > q.udpSize {
				return q.truncated(packet, res.b)
			}
			return res.b
		}
	case <-ctx.Done():
	}
	if s.ctx.Err() == nil {
		s.finish(q, route, Timeout, time.Since(start))
	}
	return q.failure(packet)
}
