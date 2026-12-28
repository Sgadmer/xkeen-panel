package cardcontroller

import (
	"context"
	"slices"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const speedCooldown = 10 * time.Minute

type advantage struct {
	candidate              string
	count                  int
	currentAt, candidateAt time.Time
}

// clearlyFaster: a difference the owner would notice, not one of measurement.
func clearlyFaster(current, candidate int) bool {
	return candidate > 0 && current-candidate >= 50 && 4*int64(candidate) <= 3*int64(current)
}

func (a *advantage) confirm(id string, current, candidate int, t, u, last, now time.Time) bool {
	if id == "" || !clearlyFaster(current, candidate) || t.IsZero() || u.IsZero() || t.After(now) || u.After(now) {
		*a = advantage{}
		return false
	}
	if a.candidate != id {
		*a = advantage{candidate: id}
	}
	if t.After(a.currentAt) && u.After(a.candidateAt) {
		a.currentAt, a.candidateAt = t, u
		a.count++
	}
	return a.count >= 3 && (last.IsZero() || now.Sub(last) >= speedCooldown)
}

func pingTime(ss []models.Server) time.Time {
	var latest time.Time
	ms := shownLatency(ss)
	for _, s := range ss {
		if s.Latency == ms && s.LastChecked.After(latest) {
			latest = s.LastChecked
		}
	}
	return latest
}

func usablePoolLookup(lookup func(string) []models.Server, size int, now time.Time) func(string) []models.Server {
	age := 7 * time.Minute
	if size > 20 {
		age = 12 * time.Minute
	}
	if size > 40 {
		age = 17 * time.Minute
	}
	return func(id string) []models.Server {
		var active []models.Server
		for _, s := range lookup(id) {
			if s.LastChecked.IsZero() || s.LastChecked.After(now) || now.Sub(s.LastChecked) > age {
				continue
			}
			active = append(active, s)
		}
		return active
	}
}

// One goroutine owns the choice and the worker API. Read neither an old
// observation nor an old positive latency as a confirmed failure.
func (p *poolPin) choose(best string, ids []string, score map[string]int, lookup func(string) []models.Server, now time.Time) string {
	old := p.member
	if old == "" || !slices.Contains(ids, old) {
		p.lead = advantage{}
		return best
	}
	if old == best || best == "" {
		p.lead = advantage{}
		return old
	}
	a, b := lookup(old), lookup(best)
	if len(a) == 0 {
		p.lead = advantage{}
		return old
	}
	if shownLatency(a) <= 0 {
		p.lead = advantage{}
		if xkeen.PingSilent(a[0]) || a[0].LoadError != "" {
			return best
		}
		return old
	}
	if score[old] == 2 && score[best] == 0 {
		p.lead = advantage{}
		return best
	}
	if score[old] != score[best] {
		p.lead = advantage{}
		return old
	}
	if p.lead.confirm(best, shownLatency(a), shownLatency(b), pingTime(a), pingTime(b), p.lastSpeed, now) {
		return best
	}
	return old
}

// Only a confirmed failed first hop requests a pool check. This wakeup is
// independent of the regular tick. The receiving loop re-reads active workers.
func (c *Controller) PoolWake() <-chan struct{} { return c.poolWake }
func (c *Controller) requestReserve(tag string) {
	if c.poolWake == nil || tag == "" {
		return
	}
	c.mu.Lock()
	if c.urgent == nil {
		c.urgent = map[string]uint64{}
	}
	c.urgent[tag] = c.poolRevision
	c.mu.Unlock()
	select {
	case c.poolWake <- struct{}{}:
	default:
	}
}

// Recheck the active member and an eligible reserve together, using an
// isolated core and independent download targets. A busy probe or a common
// outage is inconclusive. Never write a failure for all members on that basis.
func (c *Controller) verifyReserve(ctx context.Context, w poolWorker, ids []string, current string, lookup func(string) []models.Server) string {
	if current == "" || !slices.Contains(ids, current) || len(ids) < 2 || c.recordPings == nil {
		return ""
	}
	c.mu.Lock()
	tag := nodePrefix + w.id
	rev, asked := c.urgent[tag]
	delete(c.urgent, tag)
	c.mu.Unlock()
	old := lookup(current)
	if len(old) == 0 {
		return ""
	}
	urgent := asked && rev == w.revision
	if !urgent && (old[0].Latency > 0 || old[0].LastChecked.IsZero() || !old[0].LastChecked.After(c.poolPinned[w.key()].verified)) {
		return ""
	}
	var spare string
	now := time.Now()
	candidates := usablePoolLookup(lookup, len(ids), now)
	c.mu.Lock()
	scores := c.udp.penalties(ids, candidates, now)
	c.mu.Unlock()
	for _, id := range ids {
		if ms := shownLatency(candidates(id)); id != current && ms > 0 && (spare == "" || scores[id] < scores[spare] || scores[id] == scores[spare] && ms < shownLatency(candidates(spare))) {
			spare = id
		}
	}
	if spare == "" {
		return ""
	}
	check, stop := context.WithTimeout(ctx, 23*time.Second)
	defer stop()
	tested, err := c.CheckServers([]models.Server{old[0], lookup(spare)[0]}, xkeen.ProbeOptions{Context: check, Timeout: 8 * time.Second, Concurrency: 2, StateDir: c.stateDir})
	if err != nil || len(tested) != 2 || check.Err() != nil {
		return ""
	}
	c.mu.Lock()
	stale := c.poolRevision != w.revision
	c.mu.Unlock()
	if stale || xkeen.ServiceTargetID(tested[0]) != current || xkeen.ServiceTargetID(tested[1]) != spare {
		return ""
	}
	pin := c.poolPinned[w.key()]
	pin.verified = time.Now()
	c.poolPinned[w.key()] = pin
	good := func(s models.Server) bool { return s.Latency > 0 && s.LoadError == "" && s.ProbeKind == "https" }
	if !good(tested[0]) && !good(tested[1]) {
		return ""
	}
	c.recordPings(tested, true)
	if !good(tested[0]) && good(tested[1]) {
		return spare
	}
	return ""
}
