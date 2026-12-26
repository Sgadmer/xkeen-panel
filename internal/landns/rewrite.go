package landns

import (
	"bytes"
	"net/netip"
)

// MapAddresses returns the reply with every A record of its answer passed
// through change. Anything it cannot read is returned as it came.
func MapAddresses(reply []byte, change func(netip.Addr) netip.Addr) []byte {
	q, ok := readQuestion(reply)
	if !ok {
		return reply
	}
	out, at := bytes.Clone(reply), q.end
	for range int(word(reply, 6)) {
		_, h, ok := readName(reply, at)
		if !ok || h+10 > len(reply) {
			return reply
		}
		size := int(word(reply, h+8))
		data := h + 10
		if data+size > len(reply) {
			return reply
		}
		if word(reply, h) == 1 && word(reply, h+2) == classIN && size == 4 {
			next := change(netip.AddrFrom4([4]byte(reply[data : data+4])))
			if next.Is4() {
				v := next.As4()
				copy(out[data:], v[:])
			}
		}
		at = data + size
	}
	return out
}
