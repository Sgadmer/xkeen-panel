package cardcontroller

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// compatFixture is a twin of eight members a…h, all answering through the
// VPN, a fastest; the current one is a.
func compatFixture(t *testing.T) (*Controller, poolWorker, poolPin, []string, func(string) []models.Server, time.Time) {
	t.Helper()
	c, w, old, _, now := exitTestFixture(t)
	w.compat = true
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	c.poolRoutes = fixtureMemberRoutes(ids...)
	lookup := func(id string) []models.Server {
		return []models.Server{{Name: id, Latency: 100 + int(id[0]-'a'), LastChecked: now}}
	}
	return c, w, old, ids, lookup, now
}

// recordingProbe answers the chain check: only the members in accept work
// with the proxy. It records every batch.
func recordingProbe(c *Controller, accept ...string) *[][]string {
	var batches [][]string
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		ids := routeMembers(routes)
		batches = append(batches, ids)
		out := make([]bool, len(ids))
		for i, id := range ids {
			out[i] = slices.Contains(accept, id)
		}
		return out, nil
	}
	return &batches
}

// A working current server stays: no checks, no hopping for speed.
func TestCompatKeepsWorkingServer(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	batches := recordingProbe(c)
	setExitPathSample(t, c, w, "ok", now.Add(-time.Second))
	c.poolExit.remember("b", exitVerdict{at: now.Add(-time.Second), ok: true})
	if got, recovery := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now); got != "a" || recovery || len(*batches) != 0 {
		t.Fatalf("got %q recovery %v, %d checks", got, recovery, len(*batches))
	}
	if !c.poolExit.proven("a", now) {
		t.Fatal("the live chain check did not count as proof")
	}
}

// The incident of 2026-12-20/21: the current chain fails. The current server
// is checked again with the proven reserves in one batch and the first
// working reserve takes over within the same round.
func TestCompatReplacesFailedChainWithProvenReserve(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	for _, id := range []string{"f", "g"} {
		c.poolExit.remember(id, exitVerdict{at: now.Add(-time.Minute), ok: true})
	}
	batches := recordingProbe(c, "g")
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	got, recovery := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now)
	if got != "g" || !recovery {
		t.Fatalf("got %q recovery %v", got, recovery)
	}
	if len(*batches) != 1 || !reflect.DeepEqual((*batches)[0][:3], []string{"a", "f", "g"}) || len((*batches)[0]) != exitCheckBatch {
		t.Fatalf("expected the current server and the proven reserves first, got %v", *batches)
	}
}

// A blip: the current chain answers the confirming check, nothing moves.
func TestCompatBlipDoesNotMoveCards(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	c.poolExit.remember("b", exitVerdict{at: now.Add(-time.Minute), ok: true})
	recordingProbe(c, "a", "b")
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	if got, recovery := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now); got != "a" || recovery {
		t.Fatalf("got %q recovery %v", got, recovery)
	}
}

// Nothing checked works with the proxy: the twin pauses its cards (REJECT),
// and resumes by itself once the background check proves a server.
func TestCompatPausesAndResumesByItself(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	batches := recordingProbe(c)
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	got, _ := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now)
	if got != compatBlock || len(*batches) != 1 {
		t.Fatalf("got %q after %v", got, *batches)
	}
	paused := poolPin{member: compatBlock, at: now, memberSince: now}
	// Paused, nothing proven: stay paused and leave the search to the sweep.
	if got, _ := c.chooseCompat(t.Context(), w, paused, ids, nil, lookup, now); got != compatBlock || len(*batches) != 1 {
		t.Fatalf("got %q, checks %v", got, *batches)
	}
	// The sweep goes on with the servers not yet checked.
	c.poolExit.next = time.Time{}
	accept := recordingProbe(c, "f")
	c.sweepCompat(t.Context(), w, ids, compatBlock, nil, lookup)
	if len(*accept) != 1 || !reflect.DeepEqual((*accept)[0], []string{"e", "f", "g", "h"}) {
		t.Fatalf("sweep checked %v", *accept)
	}
	if got, recovery := c.chooseCompat(t.Context(), w, paused, ids, nil, lookup, time.Now()); got != "f" || !recovery {
		t.Fatalf("did not resume on the proven server: %q", got)
	}
}

// A manual choice is not the twin's business, and a twin never takes a
// server that refused the proxy lately, even the fastest one.
func TestCompatNeverTakesRefusedServer(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	for _, id := range ids[1:] {
		c.poolExit.remember(id, exitVerdict{at: now.Add(-time.Minute), ok: id == "h"})
	}
	batches := recordingProbe(c, "h")
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	got, _ := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now)
	if got != "h" {
		t.Fatalf("got %q", got)
	}
	for _, b := range *batches {
		for _, id := range b {
			if id != "a" && id != "h" {
				t.Fatalf("a refused server was checked again within the hold: %v", *batches)
			}
		}
	}
}

// The current server leaves the pool: the next one is chosen from checked
// servers, never a guess outside the pool.
func TestCompatCurrentLeftPool(t *testing.T) {
	c, w, old, ids, lookup, now := compatFixture(t)
	old.member = "gone"
	recordingProbe(c, "c")
	got, recovery := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, now)
	if got != "c" || !recovery {
		t.Fatalf("got %q recovery %v", got, recovery)
	}
	// Without the probe budget nothing is pinned this round.
	c.poolExit.cache = map[string]exitVerdict{}
	c.poolExit.next = time.Now().Add(time.Minute)
	if got, _ := c.chooseCompat(t.Context(), w, old, ids, nil, lookup, time.Now()); got != "" {
		t.Fatalf("pinned %q without a check", got)
	}
}

// The background check keeps the current server and up to three reserves
// proven, then checks the rest, at most one batch per round and within the
// shared budget.
func TestCompatSweepOrderAndBudget(t *testing.T) {
	c, w, _, ids, lookup, now := compatFixture(t)
	old := now.Add(-compatReserveRefresh - time.Second)
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		c.poolExit.remember(id, exitVerdict{at: old, ok: true})
	}
	c.poolExit.remember("h", exitVerdict{at: now.Add(-time.Minute), ok: false})
	batches := recordingProbe(c, "a", "b", "c", "d", "e")
	c.sweepCompat(t.Context(), w, ids, "a", nil, lookup)
	if len(*batches) != 1 || !reflect.DeepEqual((*batches)[0], []string{"a", "b", "c", "d"}) {
		t.Fatalf("first batch %v", *batches)
	}
	// The shared budget: no second batch within exitProbeGap.
	c.sweepCompat(t.Context(), w, ids, "a", nil, lookup)
	if len(*batches) != 1 {
		t.Fatal("the sweep ignored the probe gap")
	}
	c.poolExit.next = time.Time{}
	c.sweepCompat(t.Context(), w, ids, "a", nil, lookup)
	if len(*batches) != 2 || !reflect.DeepEqual((*batches)[1], []string{"f", "g"}) {
		t.Fatalf("second batch %v (h refused lately must wait)", *batches)
	}
	// Everything fresh: no traffic at all.
	c.poolExit.next = time.Time{}
	c.sweepCompat(t.Context(), w, ids, "a", nil, lookup)
	if len(*batches) != 2 {
		t.Fatalf("a fresh twin was checked again: %v", *batches)
	}
}

// A twin pin selects REJECT in the core by name; journal records no server.
func TestCompatPinChoiceRecordsPause(t *testing.T) {
	c, w, old, _, _, _ := compatFixture(t)
	var pinnedTo []string
	pin := func(_ context.Context, _ poolWorker, member string) error {
		pinnedTo = append(pinnedTo, member)
		return nil
	}
	pinned := map[string]poolPin{}
	if member, record := c.pinChoice(t.Context(), w, old, compatBlock, false, pin, pinned); member != compatBlock || record {
		t.Fatalf("pause recorded as a server: %q %v", member, record)
	}
	if !reflect.DeepEqual(pinnedTo, []string{compatBlock}) || pinned[w.key()].member != compatBlock {
		t.Fatalf("pins %v, state %+v", pinnedTo, pinned[w.key()])
	}
	if member, record := c.pinChoice(t.Context(), w, pinned[w.key()], "c", true, pin, pinned); member != "c" || !record || !c.poolExit.switched[w.key()] {
		t.Fatal("resume not recorded as a proxy recovery")
	}
}
