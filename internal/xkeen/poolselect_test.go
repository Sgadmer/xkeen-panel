package xkeen

import (
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"xkeen-panel/internal/models"
)

func vlessAt(name, country, host string, port int) models.Server {
	return models.Server{
		Name:     name,
		Country:  country,
		Protocol: "vless",
		Address:  host,
		Port:     port,
		RawURI:   fmt.Sprintf("vless://11111111-2222-3333-4444-555555555555@%s:%d?type=raw&security=reality&pbk=KEY", host, port),
	}
}

// The balancer routes through whatever sits in the pool, so a server from an
// avoided country must never get there — auto_switch_avoid_countries has to
// hold for pool mode too, not just for single-outbound switching.
func TestSelectPoolServersDropsAvoidedCountries(t *testing.T) {
	servers := []models.Server{
		vlessAt("NL-1", "NL", "nl.example", 443),
		vlessAt("RU-1", "RU", "ru.example", 443),
		vlessAt("BY-1", "BY", "by.example", 443),
		vlessAt("DE-1", "DE", "de.example", 443),
	}

	got := SelectPoolServers(servers, PoolSelection{AvoidCountries: []string{"RU", "BY"}})

	if len(got) != 2 {
		t.Fatalf("selected %d servers, want 2", len(got))
	}
	for _, server := range got {
		if server.Country == "RU" || server.Country == "BY" {
			t.Errorf("%s (%s) must not be in the pool", server.Name, server.Country)
		}
	}
}

// A manual override wins over the detected country.
func TestSelectPoolServersHonoursCountryOverride(t *testing.T) {
	server := vlessAt("mystery", "", "x.example", 443)
	server.CountryOverride = "ru"

	if got := SelectPoolServers([]models.Server{server}, PoolSelection{AvoidCountries: []string{"RU"}}); len(got) != 0 {
		t.Errorf("selected %v, want none", got)
	}
}

func TestSelectPoolServersSkipsNonVLESS(t *testing.T) {
	servers := []models.Server{
		vlessAt("NL-1", "NL", "nl.example", 443),
		{Name: "ss", Protocol: "shadowsocks", RawURI: "ss://x@h:1"},
		{Name: "no-uri", Protocol: "vless"},
	}

	if got := SelectPoolServers(servers, PoolSelection{}); len(got) != 1 {
		t.Errorf("selected %d, want only the VLESS entry", len(got))
	}
}

// Every node is probed by observatory separately, so the pool is capped.
func TestSelectPoolServersCapsPoolSize(t *testing.T) {
	var servers []models.Server
	for i := range 30 {
		servers = append(servers, vlessAt(fmt.Sprintf("s%d", i), "NL", fmt.Sprintf("h%d.example", i), 443))
	}

	got := SelectPoolServers(servers, PoolSelection{MaxNodes: 5, ProbeTimeout: 10 * time.Millisecond})
	if len(got) != 5 {
		t.Fatalf("selected %d, want 5", len(got))
	}

	got = SelectPoolServers(servers, PoolSelection{ProbeTimeout: 10 * time.Millisecond})
	if len(got) != DefaultPoolMaxNodes {
		t.Errorf("selected %d with no cap set, want the default %d", len(got), DefaultPoolMaxNodes)
	}
}

// Reachable servers rank ahead of unreachable ones, closest first.
func TestSelectPoolServersPrefersLiveNodes(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port := 0
	fmt.Sscanf(portText, "%d", &port)

	// A transparent router can accept TCP to TEST-NET before discovering
	// that the remote endpoint is unreachable. Keep all three dials local.
	// The listener above binds only 127.0.0.1, never the whole /8.
	servers := []models.Server{
		vlessAt("dead-1", "NL", "127.0.0.2", port),
		vlessAt("live", "NL", host, port),
		vlessAt("dead-2", "NL", "127.0.0.3", port),
	}

	got := SelectPoolServers(servers, PoolSelection{
		MaxNodes:         2,
		ProbeTimeout:     300 * time.Millisecond,
		ProbeConcurrency: 4,
	})

	if len(got) == 0 || got[0].Name != "live" {
		t.Errorf("first pick = %v, want the reachable server first", got)
	}
}

// A failed probe may mean the router's own uplink is down — which is exactly
// when a pool rebuild happens — so an empty pool must never be the result.
func TestSelectPoolServersKeepsUnreachableAsFallback(t *testing.T) {
	servers := []models.Server{
		vlessAt("dead-1", "NL", "192.0.2.1", 9),
		vlessAt("dead-2", "NL", "192.0.2.2", 9),
	}

	got := SelectPoolServers(servers, PoolSelection{
		MaxNodes:         5,
		ProbeTimeout:     200 * time.Millisecond,
		ProbeConcurrency: 2,
	})

	if len(got) != 2 {
		t.Errorf("selected %d, want both kept when nothing answers", len(got))
	}
}

func TestSelectPoolServersEmptyWhenAllAvoided(t *testing.T) {
	servers := []models.Server{vlessAt("RU-1", "RU", "ru.example", 443)}

	if got := SelectPoolServers(servers, PoolSelection{AvoidCountries: []string{"RU"}}); got != nil {
		t.Errorf("selected %v, want nothing", got)
	}
}

// Probe load scales with pool size, so the interval has to scale with it.
func TestProbeIntervalScalesWithPoolSize(t *testing.T) {
	cases := map[int]string{5: "5m", 8: "5m", 9: "5m", 20: "5m", 21: "10m", 40: "10m", 81: "15m"}

	for nodes, want := range cases {
		if got := probeIntervalFor(nodes); got != want {
			t.Errorf("probeIntervalFor(%d) = %q, want %q", nodes, got, want)
		}
	}
	block := observatoryBlock("sub-", 8)
	if block["enableConcurrency"] != true {
		t.Fatalf("observatory probes nodes one by one: %v", block)
	}
}

// A fresh pool worker must not drop traffic before its first probe round: the
// balancer falls back to a member, never to the worker's blackhole.
func TestMultiPoolFallsBackToMember(t *testing.T) {
	servers := []models.Server{vlessAt("A", "DE", "a.example", 443), vlessAt("B", "NL", "b.example", 443)}
	profile, err := MultiPoolProfile(servers)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Outbounds   []struct{ Tag string }
		Routing     struct{ Balancers []map[string]interface{} }
		Observatory map[string]interface{}
	}
	if err := json.Unmarshal(profile.RawProfile, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Routing.Balancers) != 1 || doc.Routing.Balancers[0]["fallbackTag"] != doc.Outbounds[0].Tag {
		t.Fatalf("fallback is not the first member: %+v", doc.Routing.Balancers)
	}
	if doc.Observatory["enableConcurrency"] != true {
		t.Fatalf("pool worker probes one node at a time: %v", doc.Observatory)
	}
	again, _ := MultiPoolProfile([]models.Server{servers[1], servers[0]})
	if string(again.RawProfile) != string(profile.RawProfile) {
		t.Fatal("member order changed the worker generation")
	}
	config, err := serviceWorkerConfig(profile, nil, serviceWorkerKey{Port: 20000, User: "00000000-0000-4000-8000-000000000000", Cert: "x", Key: "y"})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range asSlice(mapOf(config["routing"])["balancers"]) {
		fallback, _ := mapOf(raw)["fallbackTag"].(string)
		if fallback == "" || fallback == workerBlock {
			t.Fatalf("worker balancer falls back to %q", fallback)
		}
	}
}

func TestSelectPoolServersCollapsesDuplicateEndpoints(t *testing.T) {
	notice := vlessAt("🔜📅 4 декабря 2026", "", "de.example", 443)
	notice.ID = 1
	real := vlessAt("Germany #1", "DE", "de.example", 443)
	real.ID = 2
	news := vlessAt("TG news", "", "de.example", 443)
	news.ID = 3
	other := vlessAt("NL-1", "NL", "nl.example", 443)
	other.ID = 4

	got := SelectPoolServers([]models.Server{notice, real, news, other}, PoolSelection{MaxNodes: 10})

	if len(got) != 2 {
		t.Fatalf("selected %d servers, want one per endpoint", len(got))
	}
	if got[0].Name != "Germany #1" {
		t.Errorf("representative = %q, want the entry that names a country", got[0].Name)
	}

	reps := NodeRepresentatives([]models.Server{notice, real, news})
	if reps[NodeKeyOfServer(real)] != real.ID {
		t.Errorf("NodeRepresentatives picked %d, want %d", reps[NodeKeyOfServer(real)], real.ID)
	}
}
