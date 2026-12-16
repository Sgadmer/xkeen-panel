package trafficjournal

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/trafficlog"
)

func managerFixture(t *testing.T) (*Manager, Volume, *atomic.Bool) {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "settings")
	disk := filepath.Join(root, "external")
	for _, path := range []string{data, disk} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	manager := New(context.Background(), data)
	manager.memory = func() (int64, int64) { return 1 << 30, 512 << 20 }
	available := &atomic.Bool{}
	available.Store(true)
	volume := Volume{ID: "external-fixture", Label: "External test", MountPath: disk, FreeBytes: 1 << 30, TotalBytes: 2 << 30, Available: true, SuggestedPath: filepath.Join(disk, "journal")}
	manager.volumes = func() []Volume { copy := volume; copy.Available = available.Load(); return []Volume{copy} }
	t.Cleanup(func() {
		if store := manager.store.Swap(nil); store != nil {
			_ = store.Close()
		}
	})
	return manager, volume, available
}

func TestHistoryManagerDisabledAllocatesNoArchive(t *testing.T) {
	manager, volume, _ := managerFixture(t)
	if manager.ArchiveOpen() || manager.Status().Enabled {
		t.Fatal("advanced history must default off")
	}
	manager.Record(trafficlog.Entry{At: time.Now(), Kind: "connection", Device: "192.0.2.10", Host: "example.com"})
	if _, err := os.Stat(volume.SuggestedPath); !os.IsNotExist(err) {
		t.Fatal("disabled history created a directory")
	}
	page, _, err := manager.Query(context.Background(), trafficlog.Query{Limit: 50})
	if err != nil || len(page.Events) != 0 {
		t.Fatal("disabled history queried or returned a database")
	}
}

func TestHistoryManagerRequiresSelectedMountedExternalStorage(t *testing.T) {
	manager, volume, available := managerFixture(t)
	enabled := true
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled}); err == nil {
		t.Fatal("enabled without selecting a disk")
	}
	outside := filepath.Join(filepath.Dir(volume.MountPath), "internal")
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &outside}); err == nil {
		t.Fatal("accepted internal storage")
	}
	available.Store(false)
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err == nil {
		t.Fatal("accepted an unavailable disk")
	}
	if _, err := os.Stat(volume.SuggestedPath); !os.IsNotExist(err) {
		t.Fatal("unavailable storage caused fallback creation")
	}
	available.Store(true)
	manager.memory = func() (int64, int64) { return 64 << 20, 12 << 20 }
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err == nil {
		t.Fatal("opened database under memory pressure")
	}
}

func TestHistoryDestinationRejectsSymlinkEscape(t *testing.T) {
	_, volume, _ := managerFixture(t)
	outside := t.TempDir()
	link := filepath.Join(volume.MountPath, "elsewhere")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks unavailable on this test host")
	}
	if _, err := resolveDestination(volume, filepath.Join(link, "journal")); err == nil {
		t.Fatal("journal escaped the selected device through a symlink")
	}
}

func TestHistoryManagerPersistsSelectionAndStableIdentity(t *testing.T) {
	if !trafficlog.Supported() {
		t.Skip(trafficlog.SupportReason())
	}
	manager, volume, _ := managerFixture(t)
	enabled := true
	currentIP := "192.0.2.10"
	manager.SetDeviceProvider(func() []DeviceIdentity {
		return []DeviceIdentity{{IP: currentIP, MAC: "02:00:00:00:00:10", Name: "Example phone"}}
	})
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err != nil {
		t.Fatal(err)
	}
	manager.Record(trafficlog.Entry{At: time.Now(), Kind: "connection", Device: currentIP, Host: "chat.example", Network: "TCP", Route: []string{"Example VPN", "Original server"}, Exit: &trafficlog.Exit{Kind: "server", Name: "Original server", Country: "US"}})
	currentIP = "192.0.2.11"
	manager.refreshDevices()
	manager.Record(trafficlog.Entry{At: time.Now(), Kind: "connection", Device: currentIP, Host: "chat.example", Network: "TCP", Route: []string{"Example VPN", "New server"}, Exit: &trafficlog.Exit{Kind: "server", Name: "New server", Country: "DE"}})
	if err := manager.store.Load().Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, _, err := manager.Query(context.Background(), trafficlog.Query{Device: "mac:02:00:00:00:00:10", Limit: 50})
	if err != nil || len(page.Events) != 2 {
		t.Fatalf("stable identity lost after DHCP change: %v %d", err, len(page.Events))
	}
	if page.Events[0].Exit.Name != "New server" || page.Events[1].Exit.Name != "Original server" {
		t.Fatal("historical routes were rewritten")
	}
	wrongID := "missing-device"
	if _, err := manager.Apply(context.Background(), Patch{StorageID: &wrongID}); err == nil || !manager.ArchiveOpen() {
		t.Fatal("invalid setting interrupted the previous writer")
	}
	enabled = false
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if manager.ArchiveOpen() {
		t.Fatal("disabled journal kept a database open")
	}
	reloaded := New(context.Background(), filepath.Dir(manager.configPath))
	reloaded.volumes = manager.volumes
	reloaded.memory = manager.memory
	if reloaded.config.Path != volume.SuggestedPath || reloaded.config.Enabled {
		t.Fatal("saved selection/default-off state did not survive restart")
	}
	enabled = true
	if _, err := manager.Apply(context.Background(), Patch{Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	page, _, err = manager.Query(context.Background(), trafficlog.Query{Device: "mac:02:00:00:00:00:10", Limit: 50})
	if err != nil || len(page.Events) != 2 {
		t.Fatal("saved history was erased when the journal reopened")
	}
}

func TestHistoryManagerSeparatesReasonsAndProxyRetries(t *testing.T) {
	m, volume, _ := managerFixture(t)
	if trafficlog.Supported() {
		enabled := true
		if _, err := m.Apply(t.Context(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err != nil {
			t.Fatal(err)
		}
	}
	e := flow("192.0.2.20", "example.org", "default", "server", time.Now().UTC().Truncate(15*time.Second))
	e.Kind, e.Reason = "error", "timeout"
	m.Record(e)
	e.Reason = "refused"
	m.Record(e)
	e.Reason = "timeout"
	m.Record(e)
	e.Exit.ViaProxy = true
	m.Record(e)
	e.Exit = &trafficlog.Exit{Kind: "reject", ViaProxy: true}
	e.Reason = "PRIVATE_MESSAGE"
	m.Record(e)
	e.Kind, e.Reason = "kill_switch", "guard_reject"
	m.Record(e)
	check := func(page trafficlog.Page) {
		t.Helper()
		if len(page.Events) != 5 {
			t.Fatalf("unexpected retry groups: %+v", page.Events)
		}
		counts := map[string]int{}
		for _, row := range page.Events {
			if row.Kind == "error" && row.Exit != nil && row.Exit.Kind == "reject" {
				t.Fatal("error was shown as a rejection")
			}
			key := row.Reason
			if row.Exit != nil && row.Exit.ViaProxy {
				key += "-proxy"
			}
			counts[key] += row.Count
		}
		if counts["timeout"] != 2 || counts["refused"] != 1 || counts["timeout-proxy"] != 1 || counts[""] != 1 || counts["guard_reject"] != 1 {
			t.Fatalf("mixed retry counts: %+v", counts)
		}
	}
	recent, _ := m.QueryRecent(trafficlog.Query{})
	check(recent)
	if sites := m.Sites(trafficlog.Query{}); len(sites) != 1 || sites[0].Errors != 5 || sites[0].Blocked != 1 {
		t.Fatalf("site totals: %+v", sites)
	}
	if store := m.store.Load(); store != nil {
		if err := store.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
		page, _, err := m.Query(t.Context(), trafficlog.Query{})
		if err != nil {
			t.Fatal(err)
		}
		check(page)
	}
}

func TestHistoryManagerCoalescesShortRetriesWithoutExtendingOldRows(t *testing.T) {
	if !trafficlog.Supported() {
		t.Skip(trafficlog.SupportReason())
	}
	m, volume, _ := managerFixture(t)
	enabled := true
	if _, err := m.Apply(context.Background(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Minute).Add(2 * time.Second)
	entry := trafficlog.Entry{At: at, Kind: "quic", Device: "192.0.2.10", Host: "192.0.2.20", Port: "443", Network: "UDP", Route: []string{"Блокировка QUIC"}}
	m.Record(entry)
	entry.At = at.Add(time.Second)
	m.Record(entry)
	entry.At = at.Add(16 * time.Second)
	m.Record(entry)
	if err := m.store.Load().Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, _, err := m.Query(context.Background(), trafficlog.Query{Limit: 10})
	if err != nil || len(page.Events) != 2 {
		t.Fatal("retries did not produce independent short windows")
	}
	if !page.Events[1].At.Equal(at) || page.Events[1].Count != 2 || page.Events[0].Count != 1 {
		t.Fatal("retry aggregation moved an old row forward or lost its count")
	}
}

func TestPoolSwitchJournalAndPresets(t *testing.T) {
	m, volume, _ := managerFixture(t)
	if trafficlog.Supported() {
		enabled := true
		if _, err := m.Apply(t.Context(), Patch{Enabled: &enabled, StorageID: &volume.ID, Path: &volume.SuggestedPath}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().UTC().Truncate(time.Second)
	conn := flow("192.0.2.20", "app.example.com", "example", "server", at.Add(-time.Second))
	m.Record(conn)
	change := trafficlog.PoolSwitch{Pool: "Север", From: "Рига", To: "Осло"}
	e := trafficlog.Entry{At: at, Kind: "pool_switch", Reason: "faster", PoolSwitch: &change, Count: 1}
	m.Record(e)
	// A repeated transition is a second event even within the same second.
	m.Record(e)
	change.To = "Позже"
	for _, reason := range []string{"unavailable", "auto_select", "pool_update"} {
		e.Reason = reason
		m.Record(e)
	}
	e.Reason = "PRIVATE_MESSAGE"
	m.Record(e)
	if len(m.repeats) != 0 {
		t.Fatal("pool changes entered the connection retry cache")
	}
	if sites := m.Sites(trafficlog.Query{}); len(sites) != 1 || sites[0].Host != conn.Host || sites[0].Count != 1 || sites[0].VPN != 1 {
		t.Fatalf("switches changed site or connection totals: %+v", sites)
	}
	if len(m.Sites(trafficlog.Query{Kind: "pool_switch"})) != 0 {
		t.Fatal("pool switch appeared as a site")
	}
	verify := func(query func(trafficlog.Query) (trafficlog.Page, []trafficlog.Device)) {
		t.Helper()
		page, devices := query(trafficlog.Query{})
		if len(page.Events) != 6 || len(devices) != 1 || devices[0].IP != conn.Device || !devices[0].LastSeen.Equal(conn.At) {
			t.Fatalf("unexpected journal size or device data: %d %+v", len(page.Events), devices)
		}
		page, _ = query(trafficlog.Query{Kind: "pool_switch"})
		if len(page.Events) != 5 {
			t.Fatalf("unexpected switches: %+v", page.Events)
		}
		seen := map[string]bool{}
		for i, reason := range []string{"pool_update", "auto_select", "unavailable", "faster", "faster"} {
			event := page.Events[i]
			if event.ID == "" || seen[event.ID] || !event.At.Equal(at) || event.Count != 1 || event.Reason != reason ||
				event.PoolSwitch == nil || event.PoolSwitch.Pool != "Север" || event.DeviceID != "" || event.Device != "" ||
				event.Network != "" || event.Host != "" || event.Exit != nil || event.Route == nil || len(event.Route) != 0 {
				t.Fatalf("invalid switch: %+v", event)
			}
			seen[event.ID] = true
		}
		page.Events[3].PoolSwitch.To = "Changed by reader"
		for q, want := range map[trafficlog.Query]int{
			{Kind: "connection"}:                   1,
			{Device: conn.Device}:                  1,
			{Service: conn.ServiceID}:              1,
			{Kind: "pool_switch", Search: "севЕР"}: 5,
			{Search: "РИГА"}:                       5,
			{Search: "осло"}:                       2,
			{Search: "позже"}:                      3,
			{Kind: "pool_switch", Before: at}:      0,
		} {
			if p, _ := query(q); len(p.Events) != want {
				t.Errorf("query %+v: got %d events, want %d", q, len(p.Events), want)
			}
		}
	}
	verify(m.QueryRecent)
	if store := m.store.Load(); store != nil {
		if err := store.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
		verify(func(q trafficlog.Query) (trafficlog.Page, []trafficlog.Device) {
			p, devices, err := m.Query(t.Context(), q)
			if err != nil {
				t.Fatal(err)
			}
			return p, devices
		})
	}

	dir := t.TempDir()
	preset := Preset{ID: "switches", Name: "Смена сервера", Source: "recent", View: "list", Kind: "pool_switch"}
	if _, err := NewPresets(dir).Replace([]Preset{preset}); err != nil {
		t.Fatal(err)
	}
	if saved := NewPresets(dir).List(); len(saved) != 1 || saved[0] != preset {
		t.Fatalf("switch filter lost after restart: %+v", saved)
	}
}
