package cardcontroller

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net/netip"
	"time"
)

// SOCKS5 UDP ASSOCIATE needs two independent flows to the ISP. Both go
// through the same VPN worker, including the packet to a separate relay IP.
func testISPDatagram(parent context.Context, s ISPSettings, w map[string]interface{}) bool {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	exit := netip.MustParseAddr(s.Host)
	control, err := dialWorkerTCP(ctx, w, exit, s.Port)
	if err != nil {
		return false
	}
	defer control.Close()
	method := byte(0)
	if s.Username != "" {
		method = 2
	}
	if _, err = control.Write([]byte{5, 1, method}); err != nil {
		return false
	}
	var reply [2]byte
	if _, err = io.ReadFull(control, reply[:]); err != nil || reply != [2]byte{5, method} {
		return false
	}
	if method == 2 {
		login := append([]byte{1, byte(len(s.Username))}, s.Username...)
		login = append(login, byte(len(s.Password)))
		login = append(login, s.Password...)
		if _, err = control.Write(login); err != nil {
			return false
		}
		if _, err = io.ReadFull(control, reply[:]); err != nil || reply != [2]byte{1, 0} {
			return false
		}
	}
	if _, err = control.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return false
	}
	var head [4]byte
	if _, err = io.ReadFull(control, head[:]); err != nil || head[0] != 5 || head[1] != 0 || head[2] != 0 {
		return false
	}
	var addr []byte
	switch head[3] {
	case 1:
		addr = make([]byte, 4)
	case 4:
		addr = make([]byte, 16)
	default:
		return false
	}
	if _, err = io.ReadFull(control, addr); err != nil {
		return false
	}
	if _, err = io.ReadFull(control, reply[:]); err != nil {
		return false
	}
	relay, ok := netip.AddrFromSlice(addr)
	port := int(binary.BigEndian.Uint16(reply[:]))
	if !ok || port == 0 {
		return false
	}
	if relay.IsUnspecified() {
		relay = exit
	}
	if !relay.IsGlobalUnicast() || relay.Unmap().IsPrivate() {
		return false
	}
	udp, err := dialWorker(ctx, w, relay, port, 2)
	if err != nil {
		return false
	}
	defer udp.Close()

	// A recursive A query for example.com with a random DNS transaction ID.
	var id [2]byte
	if _, err = rand.Read(id[:]); err != nil {
		return false
	}
	target := []byte{0, 0, 0, 1, 1, 1, 1, 1, 0, 53}
	packet := append([]byte{}, target...)
	packet = append(packet, id[:]...)
	packet = append(packet, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0, 0, 1, 0, 1)
	frame := binary.BigEndian.AppendUint16(nil, uint16(len(packet)))
	if _, err = udp.Write(append(frame, packet...)); err != nil {
		return false
	}
	if _, err = io.ReadFull(udp, reply[:]); err != nil {
		return false
	}
	n := int(binary.BigEndian.Uint16(reply[:]))
	if n < len(target)+12 || n > 4096 {
		return false
	}
	response := make([]byte, n)
	_, err = io.ReadFull(udp, response)
	return err == nil && string(response[:len(target)]) == string(target) && response[10] == id[0] && response[11] == id[1] && response[12]&0x80 != 0
}
