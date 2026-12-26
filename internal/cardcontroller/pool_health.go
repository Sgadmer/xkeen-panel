package cardcontroller

import (
	"bytes"
	"context"
	"errors"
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

// poolWorker is a pool group of the core in use by some card. id is the
// pool's identity (the group is nodePrefix+id); port is unused (zero).
type poolWorker struct {
	pool, id string
	port     int
	name     string
	revision uint64
	exitTag  string
	// compat marks a pool's proxy twin (see compatPoolID).
	compat bool
	// exitCard is set for the twin of a device's own proxy (device_exits.go).
	exitCard string
	// exitID is the saved card of the proxy a twin serves.
	exitID string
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

// MaintainPools runs every few seconds from one goroutine. What the core's
// own check of every pool group measured goes into the servers' ping history
// (see xkeen/ping.go), a member of «Все локации» that did not answer twice in
// a row is replaced, and every pool prefers responsive UDP paths, then the
// best HTTPS median. It returns how many members were replaced.
//
// Moving a pool group to another member is soft by nature: new connections
// use the new member at once, connections already open keep running through
// the member they started on until they end.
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
	c.mu.Lock()
	api := c.poolAPI
	c.mu.Unlock()
	if observe == nil {
		observe = func(ctx context.Context, w poolWorker) (string, map[string]xkeen.PoolObservation, error) {
			return api.poolState(ctx, nodePrefix+w.id)
		}
	}
	if pin == nil {
		pin = func(ctx context.Context, w poolWorker, member string) error {
			return api.selectPoolMember(ctx, nodePrefix+w.id, member)
		}
	}
	// Identities are computed once per round: on a router they cost.
	targets := c.targetServers()
	for _, w := range workers {
		member, observed, err := observe(ctx, w)
		if err != nil {
			// Without the core's numbers nothing is decided this round.
			c.panelLog("Не удалось прочитать проверку пула %s. Причина — %s", journalLabel(w.name), poolUpdateReason(err))
			return 0, err
		}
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
		// A twin keeps what the core uses: unchecked is not refused.
		if prev.member == "" && current[w] != "" && (w.compat || shownLatency(confirmedLookup(current[w])) > 0) {
			prev.member = current[w]
			prev.memberSince = time.Now()
			prev.revision = w.revision
			c.poolPinned[w.key()] = prev
		}
		if w.compat {
			// A twin's reserve must be proven with the proxy (pool_compat.go),
			// not merely answer through the VPN.
			continue
		}
		spare := c.verifyReserve(ctx, w, members[w], current[w], confirmedLookup)
		prev = c.poolPinned[w.key()]
		prev.reserve = spare
		verifiedSpare = verifiedSpare || spare != ""
		c.poolPinned[w.key()] = prev
	}
	// A twin holds the servers of its pool and more; the UDP check stays with
	// the pools that carry VPN-only traffic.
	c.updateUDPMembers(slices.DeleteFunc(slices.Clone(workers), func(w poolWorker) bool { return w.compat }), members)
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
		for _, w := range workers {
			if w.compat {
				c.mu.Lock()
				scores := c.udp.penalties(members[w], lookup, time.Now())
				c.mu.Unlock()
				c.sweepCompat(ctx, w, members[w], c.poolPinned[w.key()].member, scores, lookup)
				c.investigateTwin(ctx, w, members[w], lookup)
			}
		}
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
	used := map[string]string{}
	for _, id := range p.assigned {
		if pool := p.pool(id); pool != nil {
			used[id] = pool.Name
		}
	}
	twins := map[string]bool{}
	for base := range p.compatNeeded() {
		used[compatPoolID(base)] = compatPoolName
		twins[compatPoolID(base)] = true
	}
	devices := p.deviceTwins()
	for id := range devices {
		used[id], twins[id] = compatPoolName, true
	}
	c.beginDeviceStates(p.devices)
	for id := range c.poolLast {
		if _, active := used[id]; !active {
			delete(c.poolLast, id)
		}
	}
	// Shared worker instances must meet the requirements of every card using them.
	hops := p.poolExitHops()
	fresh := c.poolExit.endpoint != exitEndpoint(p.isp)
	c.poolExit.begin(exitEndpoint(p.isp), time.Now())
	if fresh && c.exitCandidate.endpoint == c.poolExit.endpoint {
		for id, v := range c.exitCandidate.cache {
			c.poolExit.remember(id, v)
		}
	}
	exitByWorker := map[string]string{}
	var workers []poolWorker
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := object(raw)
		name := str(group["name"])
		id, ok := strings.CutPrefix(name, nodePrefix)
		label, active := used[id]
		if !ok || !active || str(group["type"]) != "select" {
			continue
		}
		w := poolWorker{pool: id, id: id, name: label, revision: c.poolRevision, compat: twins[id], exitCard: devices[id].card}
		if w.exitID = w.exitCard; w.compat && w.exitID == "" {
			w.exitID = p.isp.Generation
		}
		workers = append(workers, w)
		if tag := hops[name]; tag != "" {
			exitByWorker[w.key()] = tag
		}
		if w.exitCard != "" {
			exitByWorker[w.key()] = ispTag(deviceNode, w.exitCard, name)
		}
	}
	c.poolAPI = p.api
	c.poolRoutes = p.routeListeners()
	for i := range workers {
		workers[i].exitTag = exitByWorker[workers[i].key()]
	}
	// Let the least recently tested pool use the shared probe budget first.
	sort.SliceStable(workers, func(i, j int) bool {
		return c.exitState(workers[i]).last[workers[i].key()].Before(c.exitState(workers[j]).last[workers[j].key()])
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
	return len(fresh), nil
}

// The caller supplies fresh observations. Keep the accepted selection
// through API errors, failed pin attempts, and unconfirmed probe misses.
func (c *Controller) pinBestMembers(ctx context.Context, workers []poolWorker, members map[poolWorker][]string, lookup func(string) []models.Server, pin func(context.Context, poolWorker, string) error) map[poolWorker]string {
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
			// The next round decides. Forgetting the choice here would make a
			// pause look new, and be announced, after every reload.
			if previous.member != "" {
				pinned[key] = previous
			}
			continue
		}
		if w.compat {
			best, recovery := c.chooseCompat(ctx, w, previous, members[w], scores, measured, now)
			if member, ok := c.pinChoice(ctx, w, previous, best, recovery, pin, pinned); ok {
				selected[w] = member
			}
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
		err := pin(ctx, w, best)
		c.mu.Unlock()
		if err != nil {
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
