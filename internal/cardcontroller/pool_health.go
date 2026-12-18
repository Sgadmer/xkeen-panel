package cardcontroller

import (
	"bytes"
	"context"
	"errors"
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// silentFor is how long a server the router could not reach stays out of
// «Все локации». The panel's own check may still find it working: the router's
// verdict wins, because the router is the one that carries the traffic.
const silentFor = 30 * time.Minute

// pinRefresh re-applies a pool's choice now and then: a worker that restarted
// by itself has forgotten it.
const pinRefresh = 5 * time.Minute

type silentMembers struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (s *silentMembers) has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.until[id])
}

// mark records the servers and reports which of them are new.
func (s *silentMembers) mark(ids []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.until == nil {
		s.until = map[string]time.Time{}
	}
	for id, until := range s.until {
		if !now.Before(until) {
			delete(s.until, id)
		}
	}
	var fresh []string
	for _, id := range ids {
		if _, known := s.until[id]; !known {
			fresh = append(fresh, id)
		}
		s.until[id] = now.Add(silentFor)
	}
	return fresh
}

func (s *silentMembers) forget(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		delete(s.until, id)
	}
}

// poolWorker is a running pool worker as Mihomo reaches it.
type poolWorker struct {
	pool, id string
	port     int
	name     string
	revision uint64
	exitTag  string
}

func (w poolWorker) key() string { return w.id + "/" + strconv.Itoa(w.port) }

type poolPin struct {
	lead                advantage
	lastSpeed, verified time.Time
	revision            uint64
	reserve             string
	member              string
	at, memberSince     time.Time
}

// SetPingRecorder sets where the router's measurements are stored. full marks
// a full check, which also renews the page-loading verdict.
func (c *Controller) SetPingRecorder(record func(samples []models.Server, full bool)) {
	c.recordPings = record
}

// MaintainPools runs every few seconds from one goroutine. What the pool
// workers measured goes into the servers' ping history (see xkeen/ping.go), a
// member of «Все локации» that did not answer twice in a row is replaced, and
// every pool prefers responsive UDP paths, then the best HTTPS median. It
// returns how many members were replaced.
//
// The swap is soft, like a subscription reissue: new connections go to the
// new worker at once, while connections already open keep running through the
// previous one until they end. Closing them used to break every download and
// call through the pool on each replacement.
func (c *Controller) MaintainPools(ctx context.Context) (int, error) {
	workers, err := c.runningPoolWorkers(ctx)
	defer c.publishPoolExit()
	if err != nil {
		c.panelLog("Не удалось проверить состав пулов. Причина — %s", poolUpdateReason(err))
	}
	if err != nil || len(workers) == 0 {
		if err == nil {
			c.updateUDPMembers(nil, nil)
			c.poolPinned = nil
		}
		return 0, err
	}
	members := map[poolWorker][]string{}
	current := map[poolWorker]string{}
	tried := map[string]time.Time{}
	observe, pin := c.observePool, c.pinMember
	if observe == nil {
		observe = xkeen.CardPoolObservations
	}
	if pin == nil {
		pin = xkeen.PinPoolMember
	}
	// Identities are computed once per round: on a router they cost.
	targets := c.targetServers()
	for _, w := range workers {
		member, observed := observe(ctx, c.rt, w.id, w.port)
		current[w] = member
		if last := c.poolPinned[w.key()]; last.member != "" && member != "" && member != last.member {
			// A restarted worker may have lost its pin.
			delete(c.poolPinned, w.key())
		}
		members[w] = c.storePoolPings(w, observed, tried, targets.lookup(c.catalog()))
	}
	c.poolTried = tried
	if c.poolPinned == nil {
		c.poolPinned = map[string]poolPin{}
	}
	confirmedLookup := targets.lookup(c.catalog())
	verifiedSpare := false
	for _, w := range workers {
		prev := c.poolPinned[w.key()]
		if prev.member == "" && current[w] != "" && shownLatency(confirmedLookup(current[w])) > 0 {
			prev.member = current[w]
			prev.memberSince = time.Now()
			prev.revision = w.revision
			c.poolPinned[w.key()] = prev
		}
		spare := c.verifyReserve(ctx, w, members[w], current[w], confirmedLookup)
		prev = c.poolPinned[w.key()]
		prev.reserve = spare
		verifiedSpare = verifiedSpare || spare != ""
		c.poolPinned[w.key()] = prev
	}
	c.updateUDPMembers(workers, members)
	// The numbers as just stored.
	lookup := targets.lookup(c.catalog())
	replaced := 0
	// Pin a verified reserve before a membership refresh can replace the worker.
	if !verifiedSpare {
		replaced, err = c.replaceSilentMembers(ctx, workers, members, lookup)
	}
	if replaced == 0 && err == nil {
		selected := c.pinBestMembers(ctx, workers, members, lookup, pin)
		c.recordPoolChoices(workers, current, selected, lookup)
	}
	return replaced, err
}

// targetIDs maps the endpoint identity of a pool member to its servers' IDs.
type targetIDs map[string][]int

func (c *Controller) targetServers() targetIDs {
	targets := targetIDs{}
	for _, s := range c.catalog() {
		if id := xkeen.ServiceTargetID(s); id != "" {
			targets[id] = append(targets[id], s.ID)
		}
	}
	return targets
}

// lookup finds the servers of a member in the given catalogue by ID.
func (t targetIDs) lookup(catalog []models.Server) func(string) []models.Server {
	byID := make(map[int]models.Server, len(catalog))
	for _, s := range catalog {
		byID[s.ID] = s
	}
	return func(target string) []models.Server {
		var out []models.Server
		for _, id := range t[target] {
			if s, ok := byID[id]; ok {
				out = append(out, s)
			}
		}
		return out
	}
}

func (c *Controller) runningPoolWorkers(ctx context.Context) ([]poolWorker, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return nil, err
	}
	// A manually pinned server can have a proxy reserve without any pool.
	c.drainRecoveredISP(ctx, p)
	used := map[string]string{}
	for _, id := range p.assigned {
		if pool := p.pool(id); pool != nil {
			used[id] = pool.Name
		}
	}
	for id := range c.poolLast {
		if _, active := used[id]; !active {
			delete(c.poolLast, id)
		}
	}
	// Shared worker instances must meet the requirements of every card using them.
	hops := p.poolExitHops()
	c.poolExit.begin(exitEndpoint(p.isp), time.Now())
	exitByWorker := map[string]string{}
	var workers []poolWorker
	for _, raw := range list(p.doc["proxies"]) {
		proxy := object(raw)
		name := str(proxy["name"])
		for pool, label := range used {
			if prefix := nodePrefix + pool + "-"; strings.HasPrefix(name, prefix) {
				port, _ := proxy["port"].(int)
				w := poolWorker{pool: pool, id: strings.TrimPrefix(name, prefix), port: port, name: label, revision: c.poolRevision}
				workers = append(workers, w)
				if tag := hops[name]; tag != "" {
					exitByWorker[w.key()] = tag
				}
			}
		}
	}
	for i := range workers {
		workers[i].exitTag = exitByWorker[workers[i].key()]
	}
	// Let the least recently tested pool use the shared probe budget first.
	sort.SliceStable(workers, func(i, j int) bool {
		return c.poolExit.last[workers[i].key()].Before(c.poolExit.last[workers[j].key()])
	})
	for key := range c.poolExit.last {
		if !slices.ContainsFunc(workers, func(w poolWorker) bool { return w.key() == key }) {
			delete(c.poolExit.last, key)
		}
	}
	for key := range c.poolExit.retry {
		if !slices.ContainsFunc(workers, func(w poolWorker) bool { return w.key() == key }) {
			delete(c.poolExit.retry, key)
		}
	}
	return workers, nil
}

// storePoolPings hands the worker's new answers to the ping history and
// returns its members.
func (c *Controller) storePoolPings(w poolWorker, observed map[string]xkeen.PoolObservation, tried map[string]time.Time, servers func(string) []models.Server) []string {
	var ids []string
	var samples []models.Server
	for member, o := range observed {
		ids = append(ids, member)
		key := w.key() + "/" + member
		tried[key] = c.poolTried[key]
		if o.Tried.IsZero() || !o.Tried.After(c.poolTried[key]) {
			continue
		}
		tried[key] = o.Tried
		for _, s := range servers(member) {
			s.Latency, s.ProbeKind, s.CheckError, s.LastChecked = o.Delay, "https", "", o.Tried
			samples = append(samples, s)
		}
	}
	if len(samples) > 0 && c.recordPings != nil {
		c.recordPings(samples, false)
	}
	sort.Strings(ids)
	return ids
}

// shownLatency is the number the servers of a target show: the best of them.
func shownLatency(servers []models.Server) int {
	best := -1
	for _, s := range servers {
		if s.Latency > 0 && (best < 0 || s.Latency < best) {
			best = s.Latency
		}
	}
	return best
}

// replaceSilentMembers takes the members of «Все локации» the router got no
// answer from twice in a row, or that cannot load a page, out of the pool, so
// the next fastest servers take their places. Nothing changes while no member
// answers: then the trouble is the internet or the probe, not the servers.
func (c *Controller) replaceSilentMembers(ctx context.Context, workers []poolWorker, members map[poolWorker][]string, lookup func(string) []models.Server) (int, error) {
	current := map[string]int{}
	var silent []string
	alive := 0
	for _, w := range workers {
		if w.pool != allPoolID {
			continue
		}
		for _, id := range members[w] {
			servers := lookup(id)
			current[id] = shownLatency(servers)
			switch {
			case len(servers) == 0:
			case current[id] > 0:
				alive++
			case xkeen.PingSilent(servers[0]) || servers[0].LoadError != "":
				silent = append(silent, id)
			}
		}
	}
	if alive == 0 || len(silent) == 0 {
		return 0, nil
	}
	fresh := c.silent.mark(silent)
	if len(fresh) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	if err != nil || p.pool(allPoolID) == nil {
		c.silent.forget(fresh)
		if err != nil {
			c.panelLog("Не удалось прочитать состав пула. Причина — %s", poolUpdateReason(err))
		}
		return 0, err
	}
	// The check of the newcomers takes seconds; the rest of the panel must not
	// wait for it.
	c.vetNewcomers(ctx, *p.pool(allPoolID), current)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.soft = true
	defer func() { c.soft = false }()
	_, err = c.apply(ctx, "", allPoolID, func(next *profile) error {
		if !bytes.Equal(next.raw, p.raw) {
			return errors.New("конфигурация изменилась параллельно")
		}
		return nil
	})
	if err = c.finishPoolUpdate(err); err != nil {
		c.silent.forget(fresh)
		return 0, err
	}
	if c.PoolUpdatePending() {
		// Keep the failed probes in the ranking for the deferred refresh.
		return 0, nil
	}
	return len(fresh), nil
}

// The caller supplies fresh observations. Keep the accepted selection
// through API errors, failed pin attempts, and unconfirmed probe misses.
func (c *Controller) pinBestMembers(ctx context.Context, workers []poolWorker, members map[poolWorker][]string, lookup func(string) []models.Server, pin func(context.Context, xkeen.Runtime, string, int, string) error) map[poolWorker]string {
	pinned := map[string]poolPin{}
	selected := map[poolWorker]string{}
	for _, w := range workers {
		key := w.key()
		if done, shared := pinned[key]; shared {
			selected[w] = done.member
			continue
		}
		previous := c.poolPinned[key]
		if previous.revision != w.revision {
			previous.lead = advantage{}
			previous.revision = w.revision
		}
		now := time.Now()
		measured := usablePoolLookup(lookup, len(members[w]), now)
		if len(members[w]) == 0 {
			if previous.member != "" {
				pinned[key] = previous
			}
			continue
		}
		c.mu.Lock()
		stale := w.revision != c.poolRevision
		scores := c.udp.penalties(members[w], measured, now)
		c.mu.Unlock()
		if stale {
			continue
		}
		best, bestMs := "", 0
		for _, id := range members[w] {
			ms := shownLatency(measured(id))
			if ms <= 0 || w.exitTag != "" && id != previous.member && c.poolExit.failed(id, now) && !confirmedVPNFailure(measured(previous.member)) {
				continue
			}
			faster := ms < bestMs || ms == bestMs && id == previous.member
			if best == "" || scores[id] < scores[best] || scores[id] == scores[best] && faster {
				best, bestMs = id, ms
			}
		}
		best = previous.choose(best, members[w], scores, measured, now)
		if previous.reserve != "" {
			best = previous.reserve
			previous.reserve = ""
		}
		best, proxyRecovery := c.choosePoolExit(ctx, w, previous, best, members[w], scores, measured, now)
		if best == "" {
			continue
		}
		if !previous.at.IsZero() && best == previous.member && time.Since(previous.at) < pinRefresh {
			pinned[key] = previous
			selected[w] = best
			continue
		}
		if previous.member != "" {
			pinned[key] = previous
		}
		// A proxy probe can take several seconds. Serialize the final pin with
		// route edits and check the revision again before calling the worker.
		c.mu.Lock()
		if w.revision != c.poolRevision || ctx.Err() != nil {
			c.mu.Unlock()
			continue
		}
		err := pin(ctx, c.rt, w.id, w.port, best)
		c.mu.Unlock()
		switch {
		case errors.Is(err, xkeen.ErrPoolNoAPI):
			c.upgradePoolWorkers(ctx)
			continue
		case err != nil:
			c.panelLog("Не удалось выбрать сервер пула. Причина — %s", poolUpdateReason(err))
			continue
		}
		// Only an acknowledged pin may be reused or reported as a switch.
		if previous.at.IsZero() || best != previous.member {
			previous.memberSince = time.Now()
		}
		if best != previous.member {
			if proxyRecovery {
				c.poolExit.switched[w.key()] = true
				c.panelLog("Пул %s: выбран сервер, подтвердивший связь через VPN + Proxy", journalLabel(w.name))
			}
			if previous.lead.count >= 3 && previous.lead.candidate == best {
				previous.lastSpeed = now
			}
			previous.lead = advantage{}
		}
		previous.at, previous.member = time.Now(), best
		pinned[key] = previous
		selected[w] = best
	}
	c.poolPinned = pinned
	return selected
}

// upgradePoolWorkers rebuilds the pools once, softly, when their workers were
// started without the routing API by an older panel.
func (c *Controller) upgradePoolWorkers(ctx context.Context) {
	if c.pinUpgrade {
		return
	}
	c.pinUpgrade = true
	c.mu.Lock()
	defer c.mu.Unlock()
	c.soft = true
	defer func() { c.soft = false }()
	if _, err := c.apply(ctx, "", "", nil); c.finishPoolUpdate(err) != nil {
		log.Printf("Не удалось перезапустить ядра пулов с каналом управления: %v", err)
	}
}

// The servers that would come into the pool may have been measured hours ago,
// and many are dead by the time they are needed: every one of them used to
// cost another rebuild of the pool, eight in two minutes on our router. So the
// newcomers are checked first, by the router's check like every server, and
// those that fail go to the back of the pool as well. A few rounds at most;
// whatever is left unchecked the router will judge itself.
const vetRounds = 3

func (c *Controller) vetNewcomers(ctx context.Context, pool MultiPool, current map[string]int) {
	passed := map[string]bool{}
	for round := 0; round < vetRounds && ctx.Err() == nil; round++ {
		var newcomers []models.Server
		for _, s := range pool.members(c.poolNodes(c.catalog())) {
			id := xkeen.ServiceTargetID(s)
			if _, inPool := current[id]; !inPool && !passed[id] && !c.silent.has(id) {
				newcomers = append(newcomers, s)
			}
		}
		if len(newcomers) == 0 {
			return
		}
		checked, err := c.CheckServers(newcomers, xkeen.ProbeOptions{Context: ctx, Timeout: 5 * time.Second, Concurrency: 4, StateDir: c.stateDir})
		if err != nil {
			return
		}
		if c.recordPings != nil {
			c.recordPings(checked, true)
		}
		var failed []string
		for _, s := range checked {
			if id := xkeen.ServiceTargetID(s); s.ProbeKind == "https" && s.Latency > 0 && s.LoadError == "" {
				passed[id] = true
			} else {
				failed = append(failed, id)
			}
		}
		if len(failed) == 0 {
			return
		}
		c.silent.mark(failed)
	}
}
