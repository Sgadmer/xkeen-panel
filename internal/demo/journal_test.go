package demo

import "testing"

func TestDemoJournalPoolSwitch(t *testing.T) {
	all := demoJournal("", "", "", "")
	if len(all) != demoJournalSettings()["recent_count"] {
		t.Fatal("incorrect recent counter")
	}
	for _, search := range []string{"", "все локации", "ХЕЛЬСИНКИ", "Стокгольм"} {
		rows := demoJournal("", "", "pool_switch", search)
		if len(rows) != 1 || rows[0]["pool_switch"] == nil || rows[0]["host"] != nil || rows[0]["device"] != nil {
			t.Fatalf("unexpected pool event for %q", search)
		}
	}
	if len(demoJournal("mac:02:00:00:00:00:01", "", "pool_switch", "")) != 0 ||
		len(demoJournal("", "youtube", "pool_switch", "")) != 0 ||
		len(demoJournal("", "", "pool_switch", "example.com")) != 0 {
		t.Fatal("global event appeared under a device, service or site")
	}
}
