package cardcontroller

import (
	"regexp"
	"strings"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/trafficlog"
)

// A pool can get a new process without changing the selected server. Compare
// the actual member identities, not worker tags, ports, or mutable nicknames.
type poolSelection struct {
	worker, member, label string
}

var sensitivePoolLabel = regexp.MustCompile("(?i)@|[?&=]|[a-z0-9_-]{32,}|(?:[0-9]{1,3}\\.){3}[0-9]{1,3}|(?:[0-9a-f]{0,4}:){2,}|(?:password|token|bearer)\\b")

func journalLabel(name string) string {
	name = publicRouteName(strings.TrimSpace(name), nil)
	if sensitivePoolLabel.MatchString(name) {
		return ""
	}
	return name
}

func memberLabel(servers []models.Server) string {
	for _, s := range servers {
		source, name := journalLabel(s.SourceName), journalLabel(s.Name)
		if name != "" {
			if source != "" && source != name {
				return source + " (" + name + ")"
			}
			return name
		}
	}
	return ""
}

func poolChangeReason(prev, next poolSelection, lookup func(string) []models.Server) string {
	old := lookup(prev.member)
	a, b := shownLatency(old), shownLatency(lookup(next.member))
	if len(old) != 0 && (old[0].LoadError != "" || a < 0 && old[0].Latency < 0) {
		return "unavailable"
	}
	if prev.worker != next.worker {
		return "pool_update"
	}
	if b > 0 && a > b {
		return "faster"
	}
	return "auto_select"
}

// Called only by the pool observer, after a successful pin or a confirmed
// worker observation. Discard stale measurements if a reload raced this round.
func (c *Controller) recordPoolChoices(workers []poolWorker, observed, selected map[poolWorker]string, lookup func(string) []models.Server) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.poolLast == nil {
		c.poolLast = map[string]poolSelection{}
	}
	for _, w := range workers {
		if w.revision != c.poolRevision {
			continue
		}
		member, ok := selected[w]
		if !ok {
			continue
		}
		// An empty successful pin releases the override. Wait for the next
		// observation before trusting an automatic choice from that worker.
		if member == "" {
			continue
		}
		next := poolSelection{worker: w.id, member: member, label: memberLabel(lookup(member))}
		prev := c.poolLast[w.pool]
		c.poolLast[w.pool] = next
		if prev.member == "" && observed[w] != "" {
			prev = poolSelection{worker: w.id, member: observed[w], label: memberLabel(lookup(observed[w]))}
		}
		if prev.member != "" && prev.member != member {
			c.poolChanged.Store(time.Now().Unix())
			c.probeEpoch.Add(1)
		}
		r := c.traffic
		if prev.member == "" || prev.member == member || r == nil || r.record == nil || r.active == nil || !r.active() {
			continue
		}
		label := journalLabel(w.name)
		if label == "" {
			label = "VPN"
		}
		reason := poolChangeReason(prev, next, lookup)
		if reason != "unavailable" && prev.worker == next.worker {
			scores := c.udp.penalties([]string{prev.member, next.member}, lookup, time.Now())
			if scores[prev.member] > scores[next.member] {
				reason = "udp_unavailable"
			}
		}
		if c.silent.has(prev.member) && w.pool == allPoolID {
			reason = "unavailable"
		}
		if c.exitState(w).switched[w.key()] {
			reason = "proxy_unavailable"
		}
		r.record(trafficlog.Entry{
			At: time.Now().UTC(), Count: 1, Kind: "pool_switch", Reason: reason, Route: []string{},
			PoolSwitch: &trafficlog.PoolSwitch{Pool: label, From: prev.label, To: next.label, FromMS: max(0, shownLatency(lookup(prev.member))), ToMS: max(0, shownLatency(lookup(member)))},
		})
	}
}
