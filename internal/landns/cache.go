package landns

import (
	"bytes"
	"encoding/binary"
	"sync"
	"time"
)

// Cache belongs to exactly one immutable policy. Entries are also separated
// by transport; no reply can cross an exit change. Do not retain negative,
// DNSSEC, truncated, EDNS-option or non-address responses.
type Cache struct {
	mu      sync.Mutex
	entries map[cacheKey]cached
}
type cacheKey struct{ route, request string }
type cached struct {
	packet []byte
	at     time.Time
	life   time.Duration
	ttl    []int
}

func cacheable(b []byte) (question, bool) {
	q, ok := parseQuery(b)
	return q, ok && (q.typ == 1 || q.typ == 28) && word(b, 2) == 0x100 &&
		(len(b) == q.end || len(b) == q.end+11 && word(b, q.end+7) == 0)
}

func (c *Cache) Get(key string, request []byte, now time.Time) []byte {
	if _, ok := cacheable(request); !ok {
		return nil
	}
	k := cacheKey{key, string(request[2:])}
	c.mu.Lock()
	entry, ok := c.entries[k]
	age := now.Sub(entry.at)
	if ok && (age < 0 || age >= entry.life) {
		delete(c.entries, k)
		ok = false
	}
	c.mu.Unlock()
	if !ok {
		return nil
	}
	reply := bytes.Clone(entry.packet)
	copy(reply[:2], request[:2])
	for _, pos := range entry.ttl {
		value := binary.BigEndian.Uint32(reply[pos:])
		binary.BigEndian.PutUint32(reply[pos:], value-uint32((age+time.Second-1)/time.Second))
	}
	return reply
}

func (c *Cache) Put(key string, request, reply []byte, now time.Time) {
	q, ok := cacheable(request)
	if !ok || len(reply) > 2048 || !q.matches(reply) || word(reply, 2)&0x020f != 0 || word(reply, 6) == 0 || word(reply, 8) != 0 || word(reply, 10) > 1 {
		return
	}
	echoed, _ := readQuestion(reply)
	if !bytes.Equal(request[12:q.end], reply[12:echoed.end]) {
		return
	}
	at := echoed.end
	entry := cached{at: now, life: 10 * time.Second}
	found := false
	for i := 0; i < int(word(reply, 6)); i++ {
		_, h, _ := readName(reply, at)
		kind := word(reply, h)
		if kind == q.typ {
			found = true
		} else if kind != 5 {
			return
		}
		ttl := binary.BigEndian.Uint32(reply[h+4:])
		if ttl == 0 || ttl > 0x7fffffff {
			return
		}
		entry.life = min(entry.life, time.Duration(ttl)*time.Second)
		entry.ttl = append(entry.ttl, h+4)
		at = h + 10 + int(word(reply, h+8))
	}
	if !found {
		return
	}
	if at != len(reply) && (len(reply) != at+11 || reply[at] != 0 || word(reply, at+1) != typeOPT || binary.BigEndian.Uint32(reply[at+5:]) != 0) {
		return
	}
	entry.packet = bytes.Clone(reply)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[cacheKey]cached)
	}
	if len(c.entries) >= 256 {
		for k, v := range c.entries {
			if now.Sub(v.at) >= v.life {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= 256 {
			for k := range c.entries {
				delete(c.entries, k)
				break
			}
		}
	}
	c.entries[cacheKey{key, string(request[2:])}] = entry
}
