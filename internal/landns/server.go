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
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	wg        sync.WaitGroup
	udp       []*net.UDPConn
	tcp       []*net.TCPListener
	allow     func(netip.Addr) bool
	resolve   resolver
	clients   chan struct{}
	pending   chan struct{}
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
func Listen(ctx context.Context, iface string, port int, resolve func(context.Context, string, []byte) ([]byte, error)) (*Server, error) {
	if iface == "" || port < 1 || port > 65535 || resolve == nil {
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
		func(a netip.Addr) bool { return validSource(a, local) }, resolve)
}

// Only package tests pass loopback addresses, an unbound config and port zero.
func listen(parent context.Context, config net.ListenConfig, hosts []netip.Addr, port int, allow func(netip.Addr) bool, resolve resolver) (*Server, error) {
	ctx, cancel := context.WithCancel(parent)
	s := &Server{ctx: ctx, cancel: cancel, allow: allow, resolve: resolve, clients: make(chan struct{}, maxClients), pending: make(chan struct{}, maxClients)}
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
		case s.clients <- struct{}{}:
			packet := append([]byte(nil), buf[:n]...)
			s.wg.Go(func() {
				defer func() { <-s.clients }()
				reply := s.answer(q, packet, true)
				_, _ = pc.WriteToUDPAddrPort(reply, client)
			})
		default:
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
		case s.clients <- struct{}{}:
			s.wg.Go(func() {
				defer func() { <-s.clients }()
				defer conn.Close()
				stop := context.AfterFunc(s.ctx, func() { conn.Close() })
				defer stop()
				s.handleTCP(conn)
			})
		default:
			conn.Close()
		}
	}
}

func (s *Server) handleTCP(conn *net.TCPConn) {
	var prefix [2]byte
	for i := 0; i < 64 && s.ctx.Err() == nil; i++ {
		if conn.SetReadDeadline(time.Now().Add(idleTimeout)) != nil {
			return
		}
		if _, err := io.ReadFull(conn, prefix[:]); err != nil {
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
		reply := s.answer(q, packet, false)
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

// The callback has its own bound so that even a stalled resolver cannot
// accumulate work after its clients time out. Never retry via the OS resolver.
func (s *Server) answer(q question, packet []byte, udp bool) []byte {
	select {
	case s.pending <- struct{}{}:
	default:
		return q.failure(packet)
	}
	ctx, cancel := context.WithTimeout(s.ctx, resolveTimeout)
	defer cancel()
	done := make(chan []byte, 1)
	go func() {
		var reply []byte
		defer func() {
			if recover() != nil {
				reply = nil
			}
			<-s.pending
			done <- reply
		}()
		var err error
		reply, err = s.resolve(ctx, q.name, q.upstreamPacket(packet))
		if err != nil {
			reply = nil
		}
	}()
	select {
	case reply := <-done:
		if ctx.Err() == nil && q.matches(reply) {
			if udp && len(reply) > q.udpSize {
				return q.truncated(packet, reply)
			}
			return reply
		}
	case <-ctx.Done():
	}
	return q.failure(packet)
}
