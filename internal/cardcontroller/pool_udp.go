package cardcontroller

import (
	"context"
	"sort"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// State is volatile. A target ID covers the complete outbound configuration,
// so aliases in several active pools only require one measurement.
const (
	udpEvery   = time.Minute
	udpRetry   = 20 * time.Second
	udpReserve = 5 * time.Minute
	udpMaxAge  = 8 * time.Minute
)

type udpHistory struct {
	at   time.Time
	stun udpLoss
}
type udpLoss struct {
	misses   int
	answered bool
}

func (l udpLoss) next(ok bool) udpLoss {
	if ok {
		return udpLoss{answered: true}
	}
	if l.misses > 0 {
		return udpLoss{misses: 2}
	}
	return udpLoss{misses: 1, answered: l.answered}
}
func (l udpLoss) label() string {
	switch l.misses {
	case 1:
		return "retry"
	case 2:
		return "failed"
	}
	return "ok"
}
func (h udpHistory) fresh(now time.Time) bool {
	return !h.at.IsZero() && !now.Before(h.at) && now.Sub(h.at) < udpMaxAge
}
func (h udpHistory) next(now time.Time, r xkeen.PoolUDPResult) udpHistory {
	if !h.fresh(now) {
		h = udpHistory{}
	}
	return udpHistory{at: now, stun: h.stun.next(r.STUN)}
}

// The owner sees only check types, status and time. Never send the test
// payloads, addresses or profile to the browser.
type UDPStatus struct {
	STUN string    `json:"stun"`
	At   time.Time `json:"checked_at"`
}
type udpEntry struct {
	selected bool
	worker   poolWorker
	tried    time.Time
	history  udpHistory
}
type poolUDP struct {
	entries     map[string]udpEntry
	unavailable bool
	reported    bool
}

func (c *Controller) PoolUDPStatus() map[string]*UDPStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	out := map[string]*UDPStatus{}
	for id, e := range c.udp.entries {
		if e.worker.revision != c.poolRevision {
			continue
		}
		h := e.history
		if h.fresh(now) {
			out[id] = &UDPStatus{h.stun.label(), h.at}
		} else if !h.at.IsZero() {
			out[id] = &UDPStatus{STUN: "stale", At: h.at}
		} else {
			out[id] = &UDPStatus{STUN: "pending"}
		}
	}
	return out
}

// Only the current, actually observed pool members enter the queue. Keep a
// shared target's history between soft worker replacements, but never accept
// an in-flight result from the previous revision.
func (c *Controller) updateUDPMembers(workers []poolWorker, members map[poolWorker][]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := map[string]udpEntry{}
	selected := map[string]bool{}
	for _, w := range workers {
		selected[c.poolPinned[w.key()].member] = true
	}
	for _, w := range workers {
		if w.revision != c.poolRevision {
			return
		}
		for _, id := range members[w] {
			if entry, exists := next[id]; exists && entry.worker.key() <= w.key() {
				continue
			}
			item := c.udp.entries[id]
			item.worker = w
			item.selected = selected[id]
			next[id] = item
		}
	}
	if len(next) == 0 {
		c.udp.reported = false
	}
	c.udp.entries = next
}

func (u *poolUDP) batch(now time.Time, revision uint64) (poolWorker, []string) {
	var due []string
	for id, e := range u.entries {
		if e.worker.revision != revision {
			continue
		}
		interval := udpReserve
		if e.selected {
			interval = udpEvery
		}
		if e.history.stun.misses == 1 {
			interval = udpRetry
		}
		if e.tried.IsZero() || now.Sub(e.tried) >= interval {
			due = append(due, id)
		}
	}
	sort.Slice(due, func(i, j int) bool {
		a, b := u.entries[due[i]].tried, u.entries[due[j]].tried
		if a.Equal(b) {
			return due[i] < due[j]
		}
		return a.Before(b)
	})
	if len(due) == 0 {
		return poolWorker{}, nil
	}
	w := u.entries[due[0]].worker
	var ids []string
	for _, id := range due {
		if u.entries[id].worker == w {
			ids = append(ids, id)
		}
		if len(ids) == xkeen.PoolUDPBatch {
			break
		}
	}
	return w, ids
}

func (c *Controller) finishUDP(w poolWorker, ids []string, results []xkeen.PoolUDPResult, now time.Time) {
	c.mu.Lock()
	if c.poolRevision != w.revision {
		c.mu.Unlock()
		return
	}
	ok := len(ids) == len(results)
	for i, id := range ids {
		e, active := c.udp.entries[id]
		if !active || e.worker != w {
			continue
		}
		e.tried = now
		if ok {
			e.history = e.history.next(now, results[i])
		}
		c.udp.entries[id] = e
	}
	notify := c.udp.unavailable == ok
	c.udp.unavailable = !ok
	total, stun := len(c.udp.entries), 0
	report := ok && !c.udp.reported && total > 0
	if report {
		for _, entry := range c.udp.entries {
			h := entry.history
			if !h.fresh(now) {
				report = false
				break
			}
			if h.stun.misses == 0 {
				stun++
			}

		}
	}
	if report {
		c.udp.reported = true
	}
	c.mu.Unlock()
	if report {
		c.panelLog("Проверка UDP в активных пулах · серверов %d · STUN %d", total, stun)
	}
	if notify {
		if ok {
			c.panelLog("Проверки UDP в пулах возобновились")
		} else {
			c.panelLog("Не удалось выполнить проверку UDP пула. Результаты серверов не изменены")
		}
	}
}

// Run separately from the HTTPS/pin loop. A stalled path must not prevent
// recovery of the production pool or hold the settings lock.
func (c *Controller) RunPoolUDP(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		c.mu.Lock()
		w, ids := c.udp.batch(time.Now(), c.poolRevision)
		c.mu.Unlock()
		if len(ids) == 0 {
			continue
		}
		routes, ok := c.memberRoutes(ids)
		if !ok {
			continue
		}
		probe := c.probePoolUDP
		if probe == nil {
			probe = checkMembersUDP
		}
		results, err := probe(ctx, routes)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			results = nil
		}
		c.finishUDP(w, ids, results, time.Now())
	}
}

// Only compare like-for-like probes that work through at least one HTTPS-
// eligible member of this pool. Loss of a common control site is neutral.
func (u *poolUDP) penalties(ids []string, lookup func(string) []models.Server, now time.Time) map[string]int {
	scores := map[string]int{}
	var stunOK, stunBad bool
	for _, id := range ids {
		h := u.entries[id].history
		if !h.fresh(now) || shownLatency(lookup(id)) <= 0 {
			continue
		}
		stunOK = stunOK || h.stun.answered && h.stun.misses == 0
		stunBad = stunBad || h.stun.misses >= 2
	}
	// Until there is both a working alternative and a confirmed failure,
	// keep the existing HTTPS order. A pending result must not jump ahead
	// of a confirmed working alternative when replacing a failed member.
	for _, id := range ids {
		h := u.entries[id].history
		if !h.fresh(now) {
			h = udpHistory{}
		}
		if stunOK && stunBad {
			scores[id] += h.stun.penalty()
		}
	}
	return scores
}
func (l udpLoss) penalty() int {
	if l.answered {
		return 0
	}
	if l.misses >= 2 {
		return 2
	}
	return 1
}
