package landns

import (
	"encoding/binary"
	"strings"
)

const (
	headerLen  = 12
	defaultUDP = 512
	maxUDP     = 1232 // Common IPv6 minimum MTU, less IPv6 and UDP headers.
	classIN    = 1
	typeOPT    = 41
)

type question struct {
	id, typ      uint16
	name         string
	end, udpSize int
}

func word(b []byte, pos int) uint16 { return binary.BigEndian.Uint16(b[pos:]) }

// Only ordinary QUERY messages with one IN question can reach the resolver.
// No authority records, UPDATE, NOTIFY, transfers, TSIG or extra questions.
func parseQuery(b []byte) (question, bool) {
	q, ok := readQuestion(b)
	if !ok || word(b, 2)&^0x0130 != 0 || word(b, 6) != 0 || word(b, 8) != 0 {
		return question{}, false
	}
	q.udpSize = defaultUDP
	switch word(b, 10) {
	case 0:
		return q, q.end == len(b)
	case 1:
		off := q.end
		if off+11 > len(b) || b[off] != 0 || word(b, off+1) != typeOPT ||
			word(b, off+5) != 0 || word(b, off+7)&^0x8000 != 0 ||
			off+11+int(word(b, off+9)) != len(b) || !validOptions(b[off+11:]) {
			return question{}, false
		}
		q.udpSize = min(max(int(word(b, off+3)), defaultUDP), maxUDP)
		return q, true
	}
	return question{}, false
}

func validOptions(b []byte) bool {
	for len(b) > 0 {
		if len(b) < 4 {
			return false
		}
		n := int(word(b, 2))
		if n > len(b)-4 {
			return false
		}
		b = b[4+n:]
	}
	return true
}

// parseQuery already checked the full optional OPT record and each option.
// Replace every EDNS Client Subnet with equal-length, zero-filled Padding.
// Keep a private copy so even a resolver reusing its buffer cannot mutate
// the question used for validation, truncation, or SERVFAIL.
func (q question) upstreamPacket(packet []byte) []byte {
	b := append([]byte(nil), packet...)
	if len(b) == q.end {
		return b
	}
	for opts := b[q.end+11:]; len(opts) > 0; {
		n := int(word(opts, 2))
		if word(opts, 0) == 8 {
			binary.BigEndian.PutUint16(opts, 12)
			clear(opts[4 : 4+n])
		}
		opts = opts[4+n:]
	}
	return b
}

func readQuestion(b []byte) (question, bool) {
	if len(b) < headerLen || len(b) > maxMessage || word(b, 4) != 1 {
		return question{}, false
	}
	name, next, ok := readName(b, headerLen)
	if !ok || name == "" || next+4 > len(b) || word(b, next+2) != classIN {
		return question{}, false
	}
	typ := word(b, next)
	switch typ {
	case 0, typeOPT, 249, 250, 251, 252, 253, 254, 65535:
		return question{}, false
	}
	return question{id: word(b, 0), typ: typ, name: name, end: next + 4}, true
}

// A compression pointer may reference only an earlier, complete name. Shrinking
// the upper bound on each jump prevents pointer cycles and label overlaps.
func readName(b []byte, start int) (string, int, bool) {
	at, limit, next := start, len(b), -1
	var raw [253]byte
	n, jumps := 0, 0
	for at < limit {
		size := int(b[at])
		at++
		if size == 0 {
			if next < 0 {
				next = at
			}
			return string(raw[:n]), next, true
		}
		if size&0xc0 == 0xc0 {
			if at >= limit || jumps >= 32 {
				break
			}
			dest := (size&0x3f)<<8 | int(b[at])
			if dest < headerLen || dest >= start {
				break
			}
			if next < 0 {
				next = at + 1
			}
			jumps++
			limit, start, at = start, dest, dest
			continue
		}
		if size > 63 || at+size > limit {
			break
		}
		if n > 0 {
			if n == len(raw) {
				break
			}
			raw[n] = '.'
			n++
		}
		if n+size > len(raw) {
			break
		}
		for _, c := range b[at : at+size] {
			// Don't let a binary label masquerade as several policy labels.
			if c < 0x21 || c > 0x7e || c == '.' || c == '\\' {
				return "", 0, false
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			raw[n] = c
			n++
		}
		at += size
	}
	return "", 0, false
}

func (q question) matches(b []byte) bool {
	got, ok := readQuestion(b)
	if !ok || word(b, 2)&0xf840 != 0x8000 || got.id != q.id || got.name != q.name || got.typ != q.typ {
		return false
	}
	// Validate framing as well as the echoed question. An answer owner must
	// be the requested name or reachable from it, regardless of RR order.
	answers, authority, extra := int(word(b, 6)), int(word(b, 8)), int(word(b, 10))
	at := got.end
	total := answers + authority + extra
	if total > (len(b)-at)/11 {
		return false
	}
	aliases := map[string]string{}
	owners := map[string]bool{}
	opt := false
	for i := 0; i < total; i++ {
		owner, h, ok := readName(b, at)
		if !ok || h+10 > len(b) {
			return false
		}
		typ, class := word(b, h), word(b, h+2)
		at = h + 10 + int(word(b, h+8))
		if at > len(b) {
			return false
		}
		data := b[h+10 : at]
		if typ == typeOPT {
			if opt || i < answers+authority || owner != "" || !validOptions(data) {
				return false
			}
			opt = true
			continue
		}
		if class != classIN {
			return false
		}
		switch typ {
		case 1:
			if len(data) != 4 {
				return false
			}
		case 28:
			if len(data) != 16 {
				return false
			}
		case 5, 39: // CNAME or DNAME
			target, end, ok := readName(b, h+10)
			if !ok || end != at || target == "" || owner == target {
				return false
			}
			if i < answers && typ == 5 {
				if prior, exists := aliases[owner]; exists && prior != target {
					return false
				}
				aliases[owner] = target
			}
		}
		if i < answers {
			if typ == 39 && strings.HasSuffix(q.name, "."+owner) {
				continue
			}
			owners[owner] = true
		}
	}
	if at != len(b) {
		return false
	}
	for name, hops := q.name, 0; name != ""; name, hops = aliases[name], hops+1 {
		if hops > 32 {
			return false
		}
		delete(owners, name)
	}
	return len(owners) == 0
}

func (q question) failure(packet []byte) []byte {
	return q.shortReply(packet, 0x8082|word(packet, 2)&0x0110)
}

func (q question) truncated(packet, reply []byte) []byte {
	// Return only the original question so no partial RR or invalid pointer
	// survives truncation. A TCP retry can retrieve the full answer.
	return q.shortReply(packet, 0x8200|word(reply, 2)&0x059f)
}

func (q question) shortReply(packet []byte, flags uint16) []byte {
	b := make([]byte, q.end)
	copy(b[:6], packet[:6])
	binary.BigEndian.PutUint16(b[2:], flags)
	copy(b[headerLen:], packet[headerLen:q.end])
	return b
}
