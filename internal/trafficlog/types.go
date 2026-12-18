// Package trafficlog is an optional, bounded journal of routing metadata.
// Importing it opens no files and starts no goroutines. Open is explicit.
package trafficlog

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultMaxEvents       = 200000
	DefaultMaxDeviceEvents = 50000
	DefaultMaxBytes        = int64(256 << 20)
	MaxEntryBytes          = 4096
)

type Limits struct {
	Retention       time.Duration `json:"-"`
	MaxEvents       int           `json:"max_events"`
	MaxDeviceEvents int           `json:"max_device_events"`
	MaxBytes        int64         `json:"max_bytes"`
}

func DefaultLimits() Limits {
	return Limits{24 * time.Hour, DefaultMaxEvents, DefaultMaxDeviceEvents, DefaultMaxBytes}
}

func (l Limits) Validate() error {
	if l.Retention <= 0 || l.Retention > 24*time.Hour || l.MaxEvents < 1 || l.MaxEvents > 1000000 || l.MaxDeviceEvents < 1 || l.MaxDeviceEvents > l.MaxEvents || l.MaxBytes < 4<<20 || l.MaxBytes > 2<<30 {
		return errors.New("недопустимые ограничения истории соединений")
	}
	return nil
}

type Exit struct {
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
	Country  string `json:"country,omitempty"`
	Source   string `json:"source,omitempty"`
	ViaProxy bool   `json:"via_proxy,omitempty"`
	ViaPool  bool   `json:"via_pool,omitempty"`
}

// PoolSwitch records a change of the selected server, independent of a flow.
type PoolSwitch struct {
	FromMS int    `json:"from_ms,omitempty"`
	ToMS   int    `json:"to_ms,omitempty"`
	Pool   string `json:"pool"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

type Entry struct {
	ID         string      `json:"id"`
	At         time.Time   `json:"at"`
	Kind       string      `json:"kind"`
	Reason     string      `json:"reason,omitempty"`
	DeviceID   string      `json:"device_id"`
	Device     string      `json:"device"`
	DeviceName string      `json:"device_name,omitempty"`
	ServiceID  string      `json:"service_id,omitempty"`
	Host       string      `json:"host,omitempty"`
	Port       string      `json:"port,omitempty"`
	Network    string      `json:"network,omitempty"`
	Route      []string    `json:"route"`
	Rule       string      `json:"rule,omitempty"`
	Exit       *Exit       `json:"exit,omitempty"`
	PoolSwitch *PoolSwitch `json:"pool_switch,omitempty"`
	Count      int         `json:"count"`
}

// ValidKind accepts a concrete event kind. An empty filter selects all kinds.
func ValidKind(kind string) bool {
	switch kind {
	case "connection", "kill_switch", "quic", "error", "pool_switch":
		return true
	}
	return false
}

func clean(v string, n int) string {
	if !utf8.ValidString(v) || strings.Contains(v, "://") {
		return ""
	}
	v = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, v)
	if len(v) > n {
		v = v[:n]
		for !utf8.ValidString(v) {
			v = v[:len(v)-1]
		}
	}
	return strings.Clone(strings.TrimSpace(v))
}

// NormalizeOutcome is shared by the in-memory journal and the disk writer.
// Keep only known codes for this event kind, never a diagnostic message.
func (e *Entry) NormalizeOutcome() {
	if e.Kind != "pool_switch" {
		e.PoolSwitch = nil
	}
	switch e.Kind {
	case "pool_switch":
		// Keep a snapshot of the labels only. Never assign the switch to a
		// device, destination, service or network connection.
		change := e.PoolSwitch
		*e = Entry{ID: e.ID, At: e.At, Kind: e.Kind, Reason: e.Reason, Count: 1, Route: []string{}}
		switch e.Reason {
		case "faster", "unavailable", "udp_unavailable", "proxy_unavailable", "pool_update", "auto_select":
		default:
			e.Reason = ""
			return
		}
		if change != nil {
			if name := clean(change.Pool, 160); name != "" {
				e.PoolSwitch = &PoolSwitch{FromMS: max(change.FromMS, 0), ToMS: max(change.ToMS, 0), Pool: name, From: clean(change.From, 160), To: clean(change.To, 160)}
			}
		}
		return
	case "error":
		switch e.Reason {
		case "timeout", "refused", "vpn_error", "proxy_error", "connection_error":
		default:
			e.Reason = ""
		}
		// A failed dial is not an explicit rejection by a routing rule.
		if e.Exit != nil && e.Exit.Kind == "reject" {
			e.Exit = nil
			if n := len(e.Route); n > 0 && e.Route[n-1] == "Блокировка" {
				e.Route = e.Route[:n-1]
			}
		}
	case "kill_switch":
		if e.Reason != "guard_reject" {
			e.Reason = ""
		}
	case "quic":
		if e.Reason != "protocol_guard" {
			e.Reason = ""
		}
	default:
		e.Reason = ""
	}
	if e.Exit != nil && e.Exit.Kind != "server" && e.Exit.ViaProxy {
		exit := *e.Exit
		exit.ViaProxy = false
		e.Exit = &exit
	}
}

type Options struct {
	Limits Limits
	// Validate must verify that path is on the intended mounted writable disk.
	// It is called before mkdir/Open and before every write transaction.
	Validate func(path string) error
	// Now is only needed for deterministic expiry tests.
	Now func() time.Time
	// Zero values select a 1024-entry queue and a two-second write interval.
	QueueSize     int
	FlushInterval time.Duration
}

type Status struct {
	Running          bool       `json:"running"`
	StorageAvailable bool       `json:"storage_available"`
	Events           int64      `json:"events"`
	Bytes            int64      `json:"bytes"`
	Dropped          uint64     `json:"dropped"`
	Evicted          uint64     `json:"evicted"`
	Expired          uint64     `json:"expired"`
	OldestAt         *time.Time `json:"oldest_at,omitempty"`
	LatestAt         *time.Time `json:"latest_at,omitempty"`
	Error            string     `json:"error,omitempty"`
	RetentionHours   int        `json:"retention_hours"`
	MaxEvents        int        `json:"max_events"`
	MaxDeviceEvents  int        `json:"max_device_events"`
	MaxBytes         int64      `json:"max_bytes"`
	QueueCapacity    int        `json:"queue_capacity"`
	Queued           int        `json:"queued"`
}

type Query struct {
	Device  string
	Service string
	Kind    string
	Search  string
	Cursor  string
	Limit   int
	// Optional time bounds: records at or after Since, and before Before.
	Since  time.Time
	Before time.Time
}

type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	IP       string    `json:"ip"`
	LastSeen time.Time `json:"last_seen"`
}

type Page struct {
	Events     []Entry `json:"events"`
	NextCursor string  `json:"next_cursor,omitempty"`
	HasMore    bool    `json:"has_more"`
	Status     Status  `json:"status"`
}

// Open initializes an explicit disk journal. Disabled installations must never
// call Open; they need no SQLite connection, buffers or background writer.
func Open(ctx context.Context, path string, options Options) (*Store, error) {
	return openStore(ctx, path, options)
}
