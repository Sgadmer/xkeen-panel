package cardcontroller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestFailedMatchDialIsNotAKillSwitch(t *testing.T) {
	p := guardFixture()
	worker := object(list(p.doc["proxies"])[0])
	worker["server"], worker["port"] = "127.0.0.1", 51001
	p.isp = ISPSettings{Host: "198.51.100.10", Port: 1080, Protocol: "socks5", AllTraffic: true, Generation: strings.Repeat("e", 32)}
	proxy := p.ispAdapter(str(worker["name"]))
	p.doc["proxies"] = append(list(p.doc["proxies"]), proxy)
	p.assigned[defaultID] = p.assigned["openai"]
	p.doc["proxy-groups"] = append(list(p.doc["proxy-groups"]), map[string]interface{}{
		"name": cardPrefix + defaultID, "type": "select", "proxies": []string{str(proxy["name"])},
	})
	r := &trafficRecorder{}
	r.project(&Controller{}, p)
	const msg = "[TCP] dial XKP-card-default (match Match/) 192.0.2.10:58141 --> 203.0.113.20:7680 error: "
	for _, example := range []struct{ detail, reason string }{
		{"dial tcp 203.0.113.20:7680: connect: connection refused", "refused"},
		{"connect failed: i/o timeout", "timeout"},
		{"context deadline exceeded", "timeout"},
		{"dial tcp4 127.0.0.1:51001: connect: connection refused", "vpn_error"},
		{"dial tcp 127.0.0.1:51002: connect: connection refused", "refused"},
		{"dial tcp 198.51.100.10:1080: i/o timeout", "proxy_error"},
		{"dial tcp 198.51.100.10:1081: i/o timeout", "timeout"},
		{"socks5: authentication failed", "proxy_error"},
		{"EOF", "connection_error"},
		{"failed to connect to a server", "connection_error"},
	} {
		payload := msg + example.detail + " PRIVATE_AUTH_VALUE"
		event, ok := parseGuardLog("warning", payload, p)
		if !ok || event.Reason != example.reason || event.Port != "7680" || event.ServiceID != defaultID {
			t.Errorf("wrong live classification for %q: %+v", example.detail, event)
		}
		entry, ok := r.parse("warning", payload, &event)
		if !ok || entry.Kind != "error" || entry.Reason != example.reason || entry.Exit != nil || entry.Rule != "Match/" {
			t.Errorf("wrong stored classification for %q: %+v", example.detail, entry)
		}
		raw, err := json.Marshal([]any{event, entry})
		if err != nil || strings.Contains(string(raw), "PRIVATE_AUTH_VALUE") || strings.Contains(string(raw), p.isp.Host) {
			t.Fatal("sensitive dial error was exposed")
		}
	}
	ordinary := strings.Replace(msg, "XKP-card-default", "DIRECT", 1) + "i/o timeout"
	entry, ok := r.parse("warning", ordinary, nil)
	if !ok || entry.Kind != "error" || entry.Reason != "timeout" || entry.Exit != nil {
		t.Fatal("unprotected dial was recorded as a completed connection")
	}
	wrongHop := strings.Replace(msg, "XKP-card-default", "XKP-card-openai", 1) + "dial tcp 198.51.100.10:1080: i/o timeout"
	if e, ok := parseGuardLog("error", wrongHop, p); !ok || e.Reason != "timeout" {
		t.Fatal("a VPN-only route was attributed to an unrelated exit proxy")
	}
}

func TestJournalProxyUsesActualAdapter(t *testing.T) {
	p := guardFixture()
	p.isp = ISPSettings{Host: "198.51.100.10", Port: 1080, Protocol: "socks5", AllTraffic: true, Generation: strings.Repeat("a", 32)}
	group := nodePrefix + allPoolID
	member := nodePrefix + strings.Repeat("b", 64)
	proxy := p.ispAdapter(group)
	p.doc["proxies"] = append(list(p.doc["proxies"]), proxy, map[string]interface{}{
		"name": member, "server": "192.0.2.50", "type": "vless", "port": 443,
	})
	// The default card leads to the pool group of one server.
	p.doc["proxy-groups"] = append(list(p.doc["proxy-groups"]),
		map[string]interface{}{"name": cardPrefix + defaultID, "type": "select", "proxies": []string{group}},
		map[string]interface{}{"name": group, "type": "select", "proxies": []string{member}})
	c := &Controller{}
	r := &trafficRecorder{}
	r.project(c, p)
	for _, test := range []struct {
		tag         string
		chain       []string
		proxy, pool bool
	}{
		{str(proxy["name"]), nil, true, false}, {member, []string{group}, false, true}, {"DIRECT", nil, false, false}, {"REJECT", nil, false, false},
	} {
		flow := connectionTracker{Chains: append(append([]string{test.tag}, test.chain...), cardPrefix+defaultID)}
		live := c.connectionRows(context.Background(), p, []connectionTracker{flow})
		payload := "[TCP] 192.0.2.10:50000 --> example.com:443 match Match using XKP-card-default[" + test.tag + "]"
		stored, ok := r.parse("info", payload, nil)
		if !ok || stored.Exit == nil || stored.Exit.ViaProxy != test.proxy || stored.Exit.ViaPool != test.pool ||
			live[0].Exit.ViaProxy != test.proxy || live[0].Exit.ViaPool != test.pool ||
			strings.HasPrefix(stored.Exit.Name, "XKP-") || strings.HasPrefix(live[0].Exit.Name, "XKP-") {
			t.Fatalf("live and stored exits should follow the observed adapter: %s ok=%v stored=%+v live=%+v", test.tag, ok, stored.Exit, live[0].Exit)
		}
	}
}
