package cardcontroller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/landns"
)

func TestDNSJournalRing(t *testing.T) {
	var j dnsJournal
	if len(j.entries()) != 0 {
		t.Fatal("new journal must be empty")
	}
	j.add("claude.ai", 1, landns.Route{Kind: landns.Proxy, Label: "claude"}, landns.Success, 40*time.Millisecond)
	j.add("router.lan", 28, landns.Route{Kind: landns.Local, Label: "direct"}, landns.Cached, 0)
	j.add("blocked.example", 65, landns.Route{Label: "claude"}, landns.NoRoute, 0)
	j.add("slow.example", 99, landns.Route{Kind: landns.VPN, Label: "default"}, landns.Timeout, 8*time.Second)
	got := j.entries()
	want := []DNSJournalEntry{
		{Name: "slow.example", Type: "TYPE99", Path: "vpn", Card: "default", Result: "timeout", Millis: 8000},
		{Name: "blocked.example", Type: "HTTPS", Path: "none", Card: "claude", Result: "no_route"},
		{Name: "router.lan", Type: "AAAA", Path: "local", Result: "cached"},
		{Name: "claude.ai", Type: "A", Path: "proxy", Card: "claude", Result: "ok", Millis: 40},
	}
	for i := range want {
		got[i].Time = time.Time{}
		if got[i] != want[i] {
			t.Fatalf("entry %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	for i := range dnsJournalSize + 7 {
		j.add("n"+strconv.Itoa(i)+".example", 1, landns.Route{Kind: landns.VPN}, landns.Success, 0)
	}
	got = j.entries()
	if len(got) != dnsJournalSize || got[0].Name != "n"+strconv.Itoa(dnsJournalSize+6)+".example" || got[dnsJournalSize-1].Name != "n7.example" {
		t.Fatalf("ring must keep the newest %d, newest first: %s … %s", dnsJournalSize, got[0].Name, got[len(got)-1].Name)
	}
	j.add(strings.Repeat("a", 300), 1, landns.Route{}, landns.Upstream, 0)
	if e := j.entries()[0]; len(e.Name) != 253 || e.Path != "none" || e.Result != "failed" {
		t.Fatalf("bounded name and failure: %+v", e)
	}
	j.clear()
	if len(j.entries()) != 0 {
		t.Fatal("clear must empty the journal")
	}
}

func TestDNSJournalAPI(t *testing.T) {
	c := &Controller{}
	c.lanDNS.journal.add("claude.ai", 1, landns.Route{Kind: landns.Proxy, Label: "claude"}, landns.Success, 0)
	r := chi.NewRouter()
	c.MountDNSJournal(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dns/journal", nil))
	var body struct {
		Entries []DNSJournalEntry `json:"entries"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.Entries) != 1 || body.Entries[0].Path != "proxy" {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "192.168.") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("journal must not be cached and carries no client addresses")
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/dns/journal", nil))
	if rec.Code != http.StatusNoContent || len(c.lanDNS.journal.entries()) != 0 {
		t.Fatalf("DELETE: %d", rec.Code)
	}
}
