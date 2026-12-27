package landns

import (
	"context"
	"crypto/rand"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Kind uint8

const (
	Unknown Kind = iota
	Local
	VPN
	Proxy
)

type Issue uint8

const (
	Success Issue = iota
	Overload
	TCPFull
	NoRoute
	Timeout
	Upstream
	Invalid
	ServFail
	OtherCode
	Cached
)

// A single immutable lookup fixes both the accounting key and the transport.
// Key is a worker identifier, never a hostname or a client address.
type Route struct {
	Cache   *Cache
	Kind    Kind
	Key     string
	Label   string // the card whose path the question takes, for the journal
	Resolve func(context.Context, string, []byte) ([]byte, error)
}
type Policy struct {
	Plan func(string) Route
	// PlanFor, when set, is used instead of Plan and also learns who asks.
	PlanFor func(name string, client netip.Addr) Route
	Observe func(Kind, Issue, time.Duration)
	// Journal sees every answered question: its name, type and path.
	// It never receives the client's address.
	Journal func(name string, qtype uint16, route Route, issue Issue, elapsed time.Duration)
}

const (
	// Encrypted lookups: 8 seats each for VPN and VPN + proxy, 12 shared.
	encryptedSeats = 28
	// Questions for the router's own DNS wait in seats of their own. One takes
	// the router up to seven seconds when there is no such name, and a program
	// that looks through the whole home network asks hundreds of them. So they
	// never hold up an encrypted lookup, and no device gets more than half.
	localSeats = 48
	localShare = 24
)

type capacity struct {
	mu       sync.Mutex
	idle     atomic.Int32
	used     [4]int
	waiting  [4]int
	changed  chan struct{}
	byWorker map[string]int
	byDevice map[netip.Addr]int // the router's own DNS only
	peak     int
}

type Load struct {
	Active  int `json:"active"`
	Peak    int `json:"peak"`
	Waiting int `json:"waiting"`
	Idle    int `json:"idle_tcp"`
	VPN     int `json:"vpn"`
	Proxy   int `json:"proxy"`
	Local   int `json:"local"`
}

func (s *Server) Load() Load {
	c := &s.limits
	c.mu.Lock()
	defer c.mu.Unlock()
	return Load{len(s.pending) + c.used[Local], c.peak, c.waiting[Local] + c.waiting[VPN] + c.waiting[Proxy], int(c.idle.Load()), c.used[VPN], c.used[Proxy], c.used[Local]}
}
func (s *Server) Done() <-chan struct{} { return s.ctx.Done() }

func (s *Server) finish(q question, route Route, issue Issue, elapsed time.Duration) {
	s.record(route.Kind, issue, elapsed)
	if journal := s.policy.Journal; journal != nil {
		journal(q.name, q.typ, Route{Kind: route.Kind, Key: route.Key, Label: route.Label}, issue, elapsed)
	}
}

func (s *Server) record(k Kind, issue Issue, elapsed time.Duration) {
	if observe := s.policy.Observe; observe != nil {
		observe(k, issue, elapsed)
	}
}

// device is who asks; the router's own checks have no address.
func device(client []netip.Addr) (from netip.Addr) {
	if len(client) > 0 {
		from = client[0]
	}
	return
}

func (s *Server) reserve(name string, client ...netip.Addr) (route Route, admitted bool) {
	// A failed profile compilation must not crash the management process.
	defer func() {
		if recover() != nil {
			route = Route{}
			admitted = false
		}
	}()
	route.Resolve = s.resolve
	from := device(client)
	plan := s.policy.Plan
	if byClient := s.policy.PlanFor; byClient != nil {
		plan = func(name string) Route { return byClient(name, from) }
	}
	if plan != nil {
		route = plan(name)
		if route.Kind < Local || route.Kind > Proxy || route.Resolve == nil || route.Key == "" {
			return Route{Label: route.Label}, false // the label only names the card for the journal
		}
	}
	c := &s.limits
	c.mu.Lock()
	defer c.mu.Unlock()
	if route.Kind == Local {
		if c.used[Local] >= localSeats || c.byDevice[from] >= localShare {
			return route, false
		}
		if c.byDevice == nil {
			c.byDevice = map[netip.Addr]int{}
		}
		c.byDevice[from]++
		c.used[Local]++
		c.peak = max(c.peak, len(s.pending)+c.used[Local])
		return route, true
	}
	if route.Kind != Unknown {
		// One DoH transport has at most 8 connections to each origin.
		next := c.used
		next[route.Kind]++
		if max(8, next[VPN])+max(8, next[Proxy]) > encryptedSeats || c.byWorker[route.Key] >= 16 {
			return route, false
		}
	}
	select {
	case s.pending <- struct{}{}:
		if c.byWorker == nil {
			c.byWorker = map[string]int{}
		}
		c.byWorker[route.Key]++
		c.used[route.Kind]++
		c.peak = max(c.peak, len(s.pending)+c.used[Local])
		return route, true
	default:
		return route, false
	}
}

// release returns a seat. The client is the one it was reserved for.
func (s *Server) release(route Route, client ...netip.Addr) {
	c := &s.limits
	c.mu.Lock()
	defer c.mu.Unlock()
	c.used[route.Kind]--
	if c.changed != nil {
		close(c.changed)
		c.changed = nil
	}
	if route.Kind == Local {
		from := device(client)
		if c.byDevice[from]--; c.byDevice[from] <= 0 {
			delete(c.byDevice, from)
		}
		return
	}
	<-s.pending
	c.byWorker[route.Key]--
	if c.byWorker[route.Key] == 0 {
		delete(c.byWorker, route.Key)
	}
}

// Each class can queue one short burst without holding any shared seats.
// Re-plan after waking. Never use a saved transport across a profile change.
func (s *Server) wait(name string, route Route, client ...netip.Addr) (Route, bool) {
	k := route.Kind
	c := &s.limits
	c.mu.Lock()
	if c.waiting[k] >= 16 {
		c.mu.Unlock()
		return route, false
	}
	c.waiting[k]++
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.waiting[k]--; c.mu.Unlock() }()
	until := time.NewTimer(350 * time.Millisecond)
	defer until.Stop()
	for {
		c.mu.Lock()
		if c.changed == nil {
			c.changed = make(chan struct{})
		}
		changed := c.changed
		c.mu.Unlock()
		fresh, ok := s.reserve(name, client...)
		if ok || fresh.Kind != k {
			return fresh, ok
		}
		select {
		case <-changed:
		case <-until.C:
			return route, false
		case <-s.ctx.Done():
			return route, false
		}
	}
}

// Probe uses the same policy and admission as a LAN query. Never issue an
// active diagnostic on a direct exception or include it in client counters.
func (s *Server) Probe(ctx context.Context, name string) (bool, bool) {
	checked, ok, _ := s.CheckProbe(ctx, name)
	return checked, ok
}
func (s *Server) CheckProbe(ctx context.Context, name string) (checked, ok, busy bool) {
	packet := []byte{0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	rand.Read(packet[:2])
	for label := range strings.SplitSeq(name, ".") {
		if len(label) < 1 || len(label) > 63 {
			return false, false, false
		}
		packet = append(packet, byte(len(label)))
		packet = append(packet, label...)
	}
	packet = append(packet, 0, 0, 1, 0, 1)
	q, valid := parseQuery(packet)
	if !valid || s.ctx.Err() != nil {
		return false, false, false
	}
	r, admitted := s.reserve(q.name)
	if !admitted {
		return false, false, r.Kind == VPN || r.Kind == Proxy
	}
	defer s.release(r)
	if r.Kind != VPN && r.Kind != Proxy {
		return false, false, false
	}
	response, err := r.Resolve(ctx, q.name, packet)
	return true, err == nil && q.matches(response) && response[3]&15 == 0 && word(response, 6) > 0, false
}
