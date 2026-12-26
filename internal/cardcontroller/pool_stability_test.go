package cardcontroller

import (
	"context"
	"testing"
	"time"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestStabilityThresholds(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		from, to int
		ok       bool
	}{{120, 80, false}, {300, 240, false}, {200, 150, true}, {150, 90, true}, {200, 151, false}, {400, 300, true}} {
		a := advantage{}
		for i := range 3 {
			at := now.Add(time.Duration(i) * time.Minute)
			if a.confirm("B", tc.from, tc.to, at, at, time.Time{}, at) != (i == 2 && tc.ok) {
				t.Fatal(tc, i)
			}
			if i == 0 {
				for range 30 {
					if a.confirm("B", tc.from, tc.to, at, at, time.Time{}, at) {
						t.Fatal("duplicate")
					}
				}
			}
		}
	}
	a := advantage{}
	for i, id := range []string{"b", "b", "c", "c", "c"} {
		at := now.Add(time.Duration(i) * time.Minute)
		if a.confirm(id, 200, 140, at, at, now, at) {
			t.Fatal("cooldown")
		}
	}
	if !a.confirm("c", 200, 140, now.Add(10*time.Minute), now.Add(10*time.Minute), now, now.Add(10*time.Minute)) {
		t.Fatal("boundary")
	}
	if a.confirm("c", 200, 151, now, now, time.Time{}, now) || a.count != 0 {
		t.Fatal("advantage lost")
	}
}
func TestReserveIndependentCheck(t *testing.T) {
	a, b := poolServer("A", "DE", "10001"), poolServer("B", "DE", "10002")
	a.Latency, b.Latency = 91, 110
	a.LastChecked, b.LastChecked = time.Now(), time.Now()
	ai, bi := xkeen.ServiceTargetID(a), xkeen.ServiceTargetID(b)
	lookup := func(id string) []models.Server {
		if id == ai {
			return []models.Server{a}
		}
		return []models.Server{b}
	}
	w := poolWorker{id: "pool", pool: "group"}
	tag := nodePrefix + w.id // the pool group
	common := true
	c := &Controller{poolWake: make(chan struct{}, 1), poolPinned: map[string]poolPin{w.key(): {member: ai}}, recordPings: func([]models.Server, bool) {
		if common {
			t.Fatal("common failure recorded")
		}
	}}
	c.probe = func(_ xkeen.Runtime, ss []models.Server, _ xkeen.ProbeOptions) ([]models.Server, error) {
		for i := range ss {
			ss[i].ProbeKind = "https"
			ss[i].Latency = -1
		}
		if !common {
			ss[1].Latency = 200
		}
		return ss, nil
	}
	c.requestReserve(tag)
	if got := c.verifyReserve(context.Background(), w, []string{ai, bi}, ai, lookup); got != "" {
		t.Fatal("common failure")
	}
	common = false
	c.requestReserve(tag)
	if got := c.verifyReserve(context.Background(), w, []string{ai, bi}, ai, lookup); got != bi {
		t.Fatal("failed to verify spare")
	}
}
