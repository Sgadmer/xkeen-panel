package cardcontroller

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The panel's own connections (exit proxy check, its UDP check, the LAN
// DNS-over-HTTPS upstream) leave through a card's route exactly as device
// traffic does. For every endpoint node the core gets a private SOCKS5
// entrance bound to 127.0.0.1, protected by a random password and forced to
// that one node (`proxy:`). Rules are not consulted: if the node is down the
// core refuses, it never falls back to DIRECT.
const (
	serviceListenerPrefix = "XKP-svc-"
	serviceListenerUser   = "xkp"
	serviceListenerHost   = "127.0.0.1"
)

type routeListener struct {
	Name     string
	Node     string
	Port     int
	Password string
}

func serviceListenerName(key string) string { return serviceListenerPrefix + key }

// parseRouteListener accepts only the exact shape the panel writes.
func parseRouteListener(m map[string]interface{}) (routeListener, bool) {
	name := str(m["name"])
	key, managed := strings.CutPrefix(name, serviceListenerPrefix)
	node := str(m["proxy"])
	port, _ := m["port"].(int)
	users := list(m["users"])
	if !managed || !validHash(key) || str(m["type"]) != "socks" || str(m["listen"]) != serviceListenerHost ||
		node != nodePrefix+key || port < 1 || port > 65535 || len(users) != 1 {
		return routeListener{}, false
	}
	account := object(users[0])
	password := str(account["password"])
	if str(account["username"]) != serviceListenerUser || len(password) < 32 {
		return routeListener{}, false
	}
	return routeListener{Name: name, Node: node, Port: port, Password: password}, true
}

// routeListeners maps endpoint names to their verified entrance. The endpoint
// must be a plain leaf proxy of the panel (no dialer-proxy), or a pool group
// of the panel whose every member is such a proxy (a proxy twin may also hold
// REJECT).
func (p profile) routeListeners() map[string]routeListener {
	nodes := map[string]map[string]interface{}{}
	for _, raw := range list(p.doc["proxies"]) {
		node := object(raw)
		nodes[str(node["name"])] = node
	}
	leaf := func(name string) bool {
		node, ok := nodes[name]
		if !ok || !strings.HasPrefix(name, nodePrefix) {
			return false
		}
		switch strings.ToLower(str(node["type"])) {
		case "", "direct", "reject", "reject-drop", "rejectdrop", "pass", "compatible", "dns", "rematch":
			return false
		}
		return node["dialer-proxy"] == nil && node["interface-name"] == nil
	}
	pools := map[string]bool{}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		name := str(g["name"])
		members := namesOf(g["proxies"])
		if !strings.HasPrefix(name, nodePrefix) || str(g["type"]) != "select" || len(members) == 0 ||
			g["use"] != nil || g["include-all"] != nil || g["include-all-proxies"] != nil || g["include-all-providers"] != nil || g["filter"] != nil {
			continue
		}
		// A proxy twin also holds REJECT: while it is selected the entrance
		// refuses, exactly like the cards behind it.
		pools[name] = slices.ContainsFunc(members, leaf) && !slices.ContainsFunc(members, func(m string) bool { return !leaf(m) && m != "REJECT" })
	}
	out := map[string]routeListener{}
	for _, raw := range list(p.doc["listeners"]) {
		l, ok := parseRouteListener(object(raw))
		if !ok {
			continue
		}
		if !leaf(l.Node) && !pools[l.Node] {
			continue
		}
		out[l.Node] = l
	}
	return out
}

// neutralRoute resolves the saved VPN first hop independently of service
// rules and the current exit selector, which may intentionally be blocked
// during a change.
func neutralRoute(p profile) (routeListener, error) {
	route := p.assigned[defaultID]
	fixed := route != "" && route != directTarget
	if !fixed {
		route = p.scopeID()
	}
	// With a direct default, clients may still have working VPN tunnels.
	// Choose a panel-owned route by its stable identity, independently of
	// which (if any) service happens to be using it at this moment.
	var spare *routeListener
	for name, l := range p.routeListeners() {
		if validHash(route) && p.endpointName(route, name) {
			return l, nil
		}
		if !fixed && p.doc[stateKey] != nil && (spare == nil || name < spare.Node) {
			candidate := l
			spare = &candidate
		}
	}
	if spare != nil {
		return *spare, nil
	}
	return routeListener{}, errors.New("для проверки прокси нужен работающий VPN-узел панели; проверьте выбранный VPN или автопул")
}

var errRouteListener = errors.New("не подтверждён служебный вход VPN карточки")

func (l routeListener) valid() bool {
	return l.Port >= 1 && l.Port <= 65535 && len(l.Password) >= 32 && strings.HasPrefix(l.Node, nodePrefix)
}

// handshake opens the entrance, authenticates and sends one SOCKS5 command.
func (l routeListener) handshake(ctx context.Context, command byte, dest netip.Addr, port int) (net.Conn, netip.AddrPort, error) {
	if !l.valid() || !dest.IsValid() || port < 0 || port > 65535 {
		return nil, netip.AddrPort{}, errRouteListener
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(serviceListenerHost, strconv.Itoa(l.Port)))
	if err != nil {
		return nil, netip.AddrPort{}, errRouteListener
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	} else {
		conn.SetDeadline(time.Now().Add(18 * time.Second))
	}
	fail := func() (net.Conn, netip.AddrPort, error) {
		conn.Close()
		return nil, netip.AddrPort{}, errRouteListener
	}
	if _, err = conn.Write([]byte{5, 1, 2}); err != nil {
		return fail()
	}
	var reply [2]byte
	if _, err = io.ReadFull(conn, reply[:]); err != nil || reply != [2]byte{5, 2} {
		return fail()
	}
	login := append([]byte{1, byte(len(serviceListenerUser))}, serviceListenerUser...)
	login = append(login, byte(len(l.Password)))
	login = append(login, l.Password...)
	if _, err = conn.Write(login); err != nil {
		return fail()
	}
	if _, err = io.ReadFull(conn, reply[:]); err != nil || reply != [2]byte{1, 0} {
		return fail()
	}
	request := []byte{5, command, 0}
	if dest.Is4() {
		request = append(request, 1)
	} else {
		request = append(request, 4)
	}
	request = append(request, dest.AsSlice()...)
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	if _, err = conn.Write(request); err != nil {
		return fail()
	}
	var head [4]byte
	if _, err = io.ReadFull(conn, head[:]); err != nil || head[0] != 5 || head[1] != 0 || head[2] != 0 {
		return fail()
	}
	var addr []byte
	switch head[3] {
	case 1:
		addr = make([]byte, 4)
	case 4:
		addr = make([]byte, 16)
	default:
		return fail()
	}
	if _, err = io.ReadFull(conn, addr); err != nil {
		return fail()
	}
	if _, err = io.ReadFull(conn, reply[:]); err != nil {
		return fail()
	}
	bound, _ := netip.AddrFromSlice(addr)
	return conn, netip.AddrPortFrom(bound.Unmap(), binary.BigEndian.Uint16(reply[:])), nil
}

// dialRouteTCP connects to dest:port through the card's route only.
func dialRouteTCP(ctx context.Context, l routeListener, dest netip.Addr, port int) (net.Conn, error) {
	conn, _, err := l.handshake(ctx, 1, dest, port)
	return conn, err
}

// dialRouteUDP returns a connection whose every Write is one datagram to
// dest:port through the card's route, and every Read one reply from it.
func dialRouteUDP(ctx context.Context, l routeListener, dest netip.Addr, port int) (net.Conn, error) {
	control, relay, err := l.handshake(ctx, 3, netip.IPv4Unspecified(), 0)
	if err != nil {
		return nil, err
	}
	// The relay is the core's own UDP socket of the same private entrance.
	if !relay.Addr().IsLoopback() && !relay.Addr().IsUnspecified() || relay.Port() == 0 {
		control.Close()
		return nil, errRouteListener
	}
	relay = netip.AddrPortFrom(netip.MustParseAddr(serviceListenerHost), relay.Port())
	udp, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(relay))
	if err != nil {
		control.Close()
		return nil, errRouteListener
	}
	if deadline, ok := ctx.Deadline(); ok {
		udp.SetDeadline(deadline)
	}
	header := []byte{0, 0, 0}
	if dest.Is4() {
		header = append(header, 1)
	} else {
		header = append(header, 4)
	}
	header = append(header, dest.AsSlice()...)
	header = binary.BigEndian.AppendUint16(header, uint16(port))
	return &routeDatagram{UDPConn: udp, control: control, header: header, dest: netip.AddrPortFrom(dest, uint16(port))}, nil
}

type routeDatagram struct {
	*net.UDPConn
	control net.Conn
	header  []byte
	dest    netip.AddrPort
}

func (c *routeDatagram) Write(b []byte) (int, error) {
	if _, err := c.UDPConn.Write(append(append([]byte{}, c.header...), b...)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Read returns only replies that come from the destination of this flow.
func (c *routeDatagram) Read(b []byte) (int, error) {
	buf := make([]byte, 65535)
	for {
		n, err := c.UDPConn.Read(buf)
		if err != nil {
			return 0, err
		}
		packet := buf[:n]
		if len(packet) < 10 || packet[0] != 0 || packet[1] != 0 || packet[2] != 0 {
			continue
		}
		var from netip.Addr
		pos := 4
		switch packet[3] {
		case 1:
			from, _ = netip.AddrFromSlice(packet[4:8])
			pos += 4
		case 4:
			if len(packet) < 22 {
				continue
			}
			from, _ = netip.AddrFromSlice(packet[4:20])
			pos += 16
		default:
			continue
		}
		if netip.AddrPortFrom(from.Unmap(), binary.BigEndian.Uint16(packet[pos:])) != c.dest {
			continue
		}
		return copy(b, packet[pos+2:]), nil
	}
}

func (c *routeDatagram) Close() error {
	c.control.Close()
	return c.UDPConn.Close()
}

// assignRouteListener keeps an entrance across reloads (same port and
// password) or allocates a new one on a currently free loopback port.
func assignRouteListener(previous []interface{}, key, node string) (routeListener, error) {
	for _, raw := range previous {
		l, ok := parseRouteListener(object(raw))
		if ok && l.Name == serviceListenerName(key) {
			l.Node = node
			return l, nil
		}
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return routeListener{}, err
	}
	for attempt := 0; attempt < 16; attempt++ {
		tcp, err := net.Listen("tcp4", serviceListenerHost+":0")
		if err != nil {
			return routeListener{}, errors.New("не удалось выделить служебный порт ядра")
		}
		port := tcp.Addr().(*net.TCPAddr).Port
		// The entrance also relays UDP on the same port number.
		udp, udpErr := net.ListenPacket("udp4", net.JoinHostPort(serviceListenerHost, strconv.Itoa(port)))
		tcp.Close()
		if udpErr != nil {
			continue
		}
		udp.Close()
		return routeListener{Name: serviceListenerName(key), Node: node, Port: port, Password: base64.RawURLEncoding.EncodeToString(secret[:])}, nil
	}
	return routeListener{}, errors.New("не удалось выделить служебный порт ядра")
}

func (l routeListener) entry() map[string]interface{} {
	return map[string]interface{}{
		"name": l.Name, "type": "socks", "listen": serviceListenerHost, "port": l.Port, "udp": true, "proxy": l.Node,
		"users": []interface{}{map[string]interface{}{"username": serviceListenerUser, "password": l.Password}},
	}
}
