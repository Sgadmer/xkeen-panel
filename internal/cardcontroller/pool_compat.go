package cardcontroller

import (
	"context"
	"slices"
	"sort"
	"time"

	"xkeen-panel/internal/models"
)

// A pool's proxy twin (see compatPoolID) carries only the cards with the exit
// proxy. The panel selects in it only a server whose whole chain «server →
// exit proxy → internet» it has checked itself, through that server's own
// entrance. While no server is proven the twin selects REJECT: the cards with
// the proxy pause, nothing else changes, and the background check goes on and
// lifts the pause by itself.
const (
	// compatBlock is the twin's choice while no server is proven.
	compatBlock = "REJECT"
	// compatReserves servers besides the current one are kept proven, so a
	// failed chain is replaced at once, without a search.
	compatReserves = 3
	// A reserve is checked again this long after its last success, well
	// before the success expires (exitSuccessAge).
	compatReserveRefresh = 3 * time.Minute
	// A refused server is not tried again for this long (the cache keeps a
	// verdict as long, see poolExitState.begin).
	compatRefusedHold = 10 * time.Minute
)

// proven: a fresh positive chain check.
func (s *poolExitState) proven(id string, now time.Time) bool {
	v := s.cache[id]
	return v.ok && v.fresh(now)
}

// refused: a recent negative chain check.
func (s *poolExitState) refused(id string, now time.Time) bool {
	v := s.cache[id]
	return !v.ok && !v.at.IsZero() && !v.at.After(now) && now.Sub(v.at) < compatRefusedHold
}

// rankProven lists the proven members, best first: fewer UDP penalties, then
// the lower VPN latency.
func (s *poolExitState) rankProven(ids []string, skip string, score map[string]int, lookup func(string) []models.Server, now time.Time) []string {
	var out []string
	for _, id := range ids {
		if id != skip && s.proven(id, now) {
			out = append(out, id)
		}
	}
	sortByRoute(out, score, lookup)
	return out
}

// rankUntested lists the members never checked (or whose verdict expired),
// responsive ones first.
func (s *poolExitState) rankUntested(ids []string, skip string, score map[string]int, lookup func(string) []models.Server, now time.Time) []string {
	var out []string
	for _, id := range ids {
		if id != skip && !s.proven(id, now) && !s.refused(id, now) {
			out = append(out, id)
		}
	}
	sortByRoute(out, score, lookup)
	return out
}

func sortByRoute(ids []string, score map[string]int, lookup func(string) []models.Server) {
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		al, bl := shownLatency(lookup(a)), shownLatency(lookup(b))
		if (al > 0) != (bl > 0) {
			return al > 0
		}
		if score[a] != score[b] {
			return score[a] < score[b]
		}
		return al < bl
	})
}

// chooseCompat picks the twin's member. It keeps a working current server
// (no hopping for speed: the proxy dominates the chain), replaces a failed
// one with a proven reserve, and selects compatBlock when no member is
// proven. recovery reports a switch made because the chain failed.
func (c *Controller) chooseCompat(ctx context.Context, w poolWorker, previous poolPin, ids []string, score map[string]int, lookup func(string) []models.Server, now time.Time) (choice string, recovery bool) {
	s := c.exitState(w)
	cur := previous.member
	if !slices.Contains(ids, cur) {
		cur = ""
	}
	failed := cur == ""
	if cur != "" {
		health := c.cachedExitHealth(w, previous.memberSince, now)
		switch health.state {
		case "ok":
			s.remember(cur, exitVerdict{at: health.at, ok: true})
		case "bad":
			// The path check failed twice; a newer success outweighs it.
			v := s.cache[cur]
			failed = !(v.ok && v.at.After(health.at))
		}
		failed = failed || s.refused(cur, now)
	}
	if !failed {
		return cur, false
	}
	reserves := s.rankProven(ids, cur, score, lookup, now)
	if previous.member == compatBlock {
		// Paused: resume on a proven server; the background check finds one.
		if len(reserves) > 0 {
			return reserves[0], true
		}
		return compatBlock, false
	}
	// The current chain failed, or its server left the pool. Check it again
	// together with the best reserves in one batch: a blip does not move the
	// cards, and the reserve taken is proven this very moment.
	var batch []string
	if cur != "" {
		batch = append(batch, cur)
	}
	batch = append(batch, reserves...)
	batch = append(batch, s.rankUntested(ids, cur, score, lookup, now)...)
	if len(batch) > exitCheckBatch {
		batch = batch[:exitCheckBatch]
	}
	if len(batch) == 0 {
		return compatBlock, false // every server refused the proxy lately
	}
	results, checked := c.probeExitMembers(ctx, w, batch)
	if !checked {
		// No check this round (the probe budget, a reload). A server already
		// refused is left for a proven reserve; otherwise wait for the check.
		if (cur == "" || s.refused(cur, now)) && len(reserves) > 0 {
			return reserves[0], true
		}
		return cur, false // "" keeps the core's choice for now
	}
	for i, id := range batch {
		if results[i] {
			return id, id != cur
		}
	}
	if rest := s.rankProven(ids, cur, score, lookup, time.Now()); len(rest) > 0 {
		return rest[0], true
	}
	// Nothing checked works with the proxy: pause the cards with the proxy
	// until the background check proves a server.
	return compatBlock, false
}

// sweepCompat is the background check of a twin: at most one batch a round,
// within the shared probe budget (exitProbeGap). It keeps the current server
// and compatReserves reserves proven, then checks the servers never checked
// or whose verdict expired, responsive ones first.
func (c *Controller) sweepCompat(ctx context.Context, w poolWorker, ids []string, current string, score map[string]int, lookup func(string) []models.Server) {
	s := c.exitState(w)
	now := time.Now()
	if now.Before(s.next) || len(ids) == 0 || ctx.Err() != nil {
		return
	}
	var batch []string
	add := func(id string) {
		if len(batch) < exitCheckBatch && id != "" && !slices.Contains(batch, id) {
			batch = append(batch, id)
		}
	}
	due := func(id string) bool {
		v := s.cache[id]
		refresh := compatReserveRefresh
		if w.exitCard != "" && id == current {
			refresh = deviceRecheck
		}
		return !s.proven(id, now) || now.Sub(v.at) >= refresh
	}
	if slices.Contains(ids, current) && due(current) && !s.refused(current, now) {
		add(current)
	}
	reserves := s.rankProven(ids, current, score, lookup, now)
	for _, id := range reserves[:min(len(reserves), compatReserves)] {
		if due(id) {
			add(id)
		}
	}
	for _, id := range s.rankUntested(ids, current, score, lookup, now) {
		add(id)
	}
	if len(batch) > 0 {
		c.probeExitMembers(ctx, w, batch)
	}
}

// pinChoice selects the twin's choice in the core, like pinBestMembers does
// for a pool, and reports the member to record (none for compatBlock).
func (c *Controller) pinChoice(ctx context.Context, w poolWorker, previous poolPin, best string, recovery bool, pin func(context.Context, poolWorker, string) error, pinned map[string]poolPin) (string, bool) {
	key := w.key()
	if best == "" {
		if previous.member != "" {
			pinned[key] = previous
		}
		return "", false
	}
	if !previous.at.IsZero() && best == previous.member && time.Since(previous.at) < pinRefresh {
		pinned[key] = previous
		return best, best != compatBlock
	}
	if previous.member != "" {
		pinned[key] = previous
	}
	// Serialize the pin with route edits, as for a pool.
	c.mu.Lock()
	if w.revision != c.poolRevision || ctx.Err() != nil {
		c.mu.Unlock()
		return "", false
	}
	err := pin(ctx, w, best)
	c.mu.Unlock()
	if err != nil {
		c.panelLog("Не удалось выбрать сервер пула. Причина — %s", poolUpdateReason(err))
		return "", false
	}
	if previous.at.IsZero() || best != previous.member {
		previous.memberSince = time.Now()
	}
	if best != previous.member {
		switch {
		case best == compatBlock:
			c.panelLog("Пул %s: ни один сервер не подтвердил связь через VPN + Proxy. Карточки с прокси приостановлены, проверка серверов продолжается", journalLabel(w.name))
		case recovery:
			c.exitState(w).switched[key] = true
			c.panelLog("Пул %s: выбран сервер, подтвердивший связь через VPN + Proxy", journalLabel(w.name))
		}
		previous.lead = advantage{}
	}
	previous.at, previous.member = time.Now(), best
	pinned[key] = previous
	return best, best != compatBlock
}
