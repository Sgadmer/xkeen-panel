package cardcontroller

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/landns"
)

// The DNS journal shows which path each recent question took. It lives only
// in memory, holds the last dnsJournalSize questions, never stores the
// client's address and is gone after a panel restart.
const dnsJournalSize = 200

type DNSJournalEntry struct {
	Time   time.Time `json:"time"`
	Name   string    `json:"name"`
	Type   string    `json:"type"`
	Path   string    `json:"path"`   // local, vpn, proxy, none
	Card   string    `json:"card"`   // card id whose path was used, if any
	Result string    `json:"result"` // ok, cached, failed, no_route, busy, timeout
	Millis int64     `json:"ms"`
}

type dnsJournal struct {
	mu   sync.Mutex
	ring [dnsJournalSize]DNSJournalEntry
	next int
	full bool
	// Failures are kept apart: a burst of them is short, and the ordinary
	// questions that follow push it out of the ring within a minute.
	failed []DNSJournalEntry
}

var dnsTypeNames = map[uint16]string{1: "A", 2: "NS", 5: "CNAME", 6: "SOA", 12: "PTR", 15: "MX", 16: "TXT", 28: "AAAA", 33: "SRV", 64: "SVCB", 65: "HTTPS"}

func dnsJournalPath(route landns.Route, issue landns.Issue) string {
	if issue == landns.NoRoute {
		return "none"
	}
	switch route.Kind {
	case landns.Local:
		return "local"
	case landns.VPN:
		return "vpn"
	case landns.Proxy:
		return "proxy"
	}
	return "none"
}

func dnsJournalResult(issue landns.Issue) string {
	switch issue {
	case landns.Success:
		return "ok"
	case landns.Cached:
		return "cached"
	case landns.NoRoute:
		return "no_route"
	case landns.Overload, landns.TCPFull:
		return "busy"
	case landns.Timeout:
		return "timeout"
	}
	return "failed"
}

func (j *dnsJournal) add(name string, qtype uint16, route landns.Route, issue landns.Issue, elapsed time.Duration) {
	typ := dnsTypeNames[qtype]
	if typ == "" {
		typ = "TYPE" + strconv.Itoa(int(qtype))
	}
	if len(name) > 253 {
		name = name[:253]
	}
	card := route.Label
	if route.Kind == landns.Local {
		card = ""
	}
	e := DNSJournalEntry{Time: time.Now(), Name: name, Type: typ, Path: dnsJournalPath(route, issue), Card: card, Result: dnsJournalResult(issue), Millis: elapsed.Milliseconds()}
	j.mu.Lock()
	if e.Result != "ok" && e.Result != "cached" {
		if len(j.failed) >= dnsJournalSize {
			j.failed = append(j.failed[:0], j.failed[1:]...)
		}
		j.failed = append(j.failed, e)
	}
	j.ring[j.next] = e
	j.next = (j.next + 1) % dnsJournalSize
	if j.next == 0 {
		j.full = true
	}
	j.mu.Unlock()
}

// entries returns the journal newest first.
func (j *dnsJournal) entries() []DNSJournalEntry {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := j.next
	if j.full {
		n = dnsJournalSize
	}
	out := make([]DNSJournalEntry, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, j.ring[(j.next-i+dnsJournalSize)%dnsJournalSize])
	}
	return out
}

// failures returns the recent failed questions, newest first.
func (j *dnsJournal) failures() []DNSJournalEntry {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := slices.Clone(j.failed)
	slices.Reverse(out)
	if out == nil {
		out = []DNSJournalEntry{}
	}
	return out
}

func (j *dnsJournal) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ring, j.next, j.full, j.failed = [dnsJournalSize]DNSJournalEntry{}, 0, false, nil
}

// MountDNSJournal serves GET (newest first) and DELETE (clear) /dns/journal.
func (c *Controller) MountDNSJournal(r chi.Router) {
	r.Get("/dns/journal", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"entries": c.lanDNS.journal.entries(), "failures": c.lanDNS.journal.failures(), "listening": c.lanDNS.listening.Load()})
	})
	r.Delete("/dns/journal", func(w http.ResponseWriter, _ *http.Request) {
		c.lanDNS.journal.clear()
		w.WriteHeader(http.StatusNoContent)
	})
}
