package cardcontroller

import (
	"context"
	"encoding/binary"
	"io"
	"net/netip"
	"time"
	"xkeen-panel/internal/xkeen"
)

// SOCKS5 UDP ASSOCIATE needs two independent flows to the ISP. Both go
// through the same card route, including the packet to a separate relay IP.
func testISPDatagram(parent context.Context, s ISPSettings, route routeListener) string {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	exit := netip.MustParseAddr(s.Host)
	control, err := dialRouteTCP(ctx, route, exit, s.Port)
	if err != nil {
		return "unavailable"
	}
	defer control.Close()
	method := byte(0)
	if s.Username != "" {
		method = 2
	}
	if _, err = control.Write([]byte{5, 1, method}); err != nil {
		return "unavailable"
	}
	var reply [2]byte
	if _, err = io.ReadFull(control, reply[:]); err != nil || reply != [2]byte{5, method} {
		return "unavailable"
	}
	if method == 2 {
		login := append([]byte{1, byte(len(s.Username))}, s.Username...)
		login = append(login, byte(len(s.Password)))
		login = append(login, s.Password...)
		if _, err = control.Write(login); err != nil {
			return "unavailable"
		}
		if _, err = io.ReadFull(control, reply[:]); err != nil || reply != [2]byte{1, 0} {
			return "unavailable"
		}
	}
	if _, err = control.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return "unavailable"
	}
	var head [4]byte
	if _, err = io.ReadFull(control, head[:]); err != nil || head[0] != 5 || head[2] != 0 {
		return "unavailable"
	}
	if head[1] != 0 {
		return "refused"
	}
	var addr []byte
	switch head[3] {
	case 1:
		addr = make([]byte, 4)
	case 4:
		addr = make([]byte, 16)
	default:
		return "unavailable"
	}
	if _, err = io.ReadFull(control, addr); err != nil {
		return "unavailable"
	}
	if _, err = io.ReadFull(control, reply[:]); err != nil {
		return "unavailable"
	}
	relay, ok := netip.AddrFromSlice(addr)
	port := int(binary.BigEndian.Uint16(reply[:]))
	if !ok || port == 0 {
		return "unavailable"
	}
	if relay.IsUnspecified() {
		relay = exit
	}
	if !relay.IsGlobalUnicast() || relay.Unmap().IsPrivate() {
		return "unavailable"
	}
	udp, err := dialRouteUDP(ctx, route, relay, port)
	if err != nil {
		return "unavailable"
	}
	defer udp.Close()

	// The SOCKS server resolves the target. Do not perform a local DNS
	// lookup or send a datagram outside the selected card route.
	const target = "stun.cloudflare.com"
	query := xkeen.STUNRequest()
	packet := append([]byte{0, 0, 0, 3, byte(len(target))}, target...)
	packet = binary.BigEndian.AppendUint16(packet, 3478)
	packet = append(packet, query...)
	if _, err = udp.Write(packet); err != nil {
		return "unavailable"
	}
	response := make([]byte, 4096)
	n, err := udp.Read(response)
	if err != nil || !relayAnswer(query, response[:n]) {
		return "no_reply"
	}
	return "verified"
}

func relayAnswer(query, response []byte) bool {
	if len(response) < 10 || response[0] != 0 || response[1] != 0 || response[2] != 0 {
		return false
	}
	pos := 4
	switch response[3] {
	case 1:
		pos += 4
	case 4:
		pos += 16
	case 3:
		pos += 1 + int(response[4])
	default:
		return false
	}
	return pos+2 <= len(response) && binary.BigEndian.Uint16(response[pos:]) == 3478 && xkeen.STUNAnswer(query, response[pos+2:])
}
