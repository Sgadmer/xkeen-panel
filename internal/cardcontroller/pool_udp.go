package cardcontroller

import (
	"context"
	"errors"
	"sort"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// State is volatile. A target ID covers the complete outbound configuration,
// so aliases in several active pools only require one pair of measurements.
const (
	udpEvery  = time.Minute
	udpRetry  = 20 * time.Second
	udpMaxAge = 6 * time.Minute
)

type udpHistory struct {
	at         time.Time
	quic, stun udpLoss
	limited    bool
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
	return udpHistory{at: now, quic: h.quic.next(r.QUIC), stun: h.stun.next(r.STUN), limited: r.VisionBlocksQUIC}
}

// The owner sees only check types, status and time. Never send the test
// payloads, addresses or profile to the browser.
type UDPStatus struct {
	QUIC string    `json:"quic"`
	STUN string    `json:"stun"`
	At   time.Time `json:"checked_at"`
}
type udpEntry struct {
	worker  poolWorker
	tried   time.Time
	history udpHistory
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
			quic := h.quic.label()
			if h.limited {
				quic = "blocked"
			}
			out[id] = &UDPStatus{quic, h.stun.label(), h.at}
		} else {
			out[id] = &UDPStatus{QUIC: "pending", STUN: "pending"}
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
		interval := udpEvery
		if e.history.quic.misses == 1 || e.history.stun.misses == 1 {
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
	total, quic, stun, limited := len(c.udp.entries), 0, 0, 0
	report := ok && !c.udp.reported && total > 0
	if report {
		for _, entry := range c.udp.entries {
			h := entry.history
			if !h.fresh(now) {
				report = false
				break
			}
			if h.quic.misses == 0 {
				quic++
			}
			if h.stun.misses == 0 {
				stun++
			}
			if h.limited {
				limited++
			}
		}
	}
	if report {
		c.udp.reported = true
	}
	c.mu.Unlock()
	if report {
		c.panelLog("Проверка UDP в активных пулах · серверов %d · QUIC %d · STUN %d · ограничение UDP/443 в профиле %d", total, quic, stun, limited)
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
		results, err := xkeen.CheckPoolUDP(ctx, c.rt, w.id, w.port, ids)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, xkeen.ErrPoolUDPBusy) {
			continue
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
	var quicOK, quicBad, stunOK, stunBad bool
	for _, id := range ids {
		h := u.entries[id].history
		if !h.fresh(now) || shownLatency(lookup(id)) <= 0 {
			continue
		}
		quicOK = quicOK || h.quic.answered
		stunOK = stunOK || h.stun.answered
		quicBad = quicBad || h.quic.misses >= 2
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
		if quicOK && quicBad {
			scores[id] += 3 * h.quic.penalty()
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
