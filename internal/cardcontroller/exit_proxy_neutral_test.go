package cardcontroller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type exitLookupTransport func(*http.Request) (*http.Response, error)

func (f exitLookupTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestExitObservationUsesMeasuredIPForLocation(t *testing.T) {
	const observed = "192.0.2.21"
	resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("loc=US\nip=" + observed + "\n"))}
	got, err := readEgressTrace(resp)
	if err != nil || got.IP != observed || got.CountryCode != "US" {
		t.Fatal("trace observation lost country or IP")
	}
	for _, test := range []struct {
		raw       string
		code      int
		city, org string
	}{
		{`{"ip":"192.0.2.21","country":"US","city":"Example city","org":"AS64500 Example ISP"}`, 200, "Example city", "AS64500 Example ISP"},
		{`{"ip":"192.0.2.21","country":"DE","city":"Other city","org":"Example ISP"}`, 200, "", "Example ISP"},
		{`{"ip":"192.0.2.22","country":"US","city":"Wrong","org":"Wrong"}`, 200, "", ""},
		{"too many requests", 429, "", ""},
	} {
		copy := got
		client := http.Client{Transport: exitLookupTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != "https://ipinfo.io/"+observed+"/json" || req.URL.User != nil || req.Header.Get("Authorization") != "" || req.Header.Get("Proxy-Authorization") != "" {
				t.Fatal("lookup was not limited to the measured IP")
			}
			return &http.Response{StatusCode: test.code, Body: io.NopCloser(strings.NewReader(test.raw))}, nil
		})}
		populateExitNetwork(context.Background(), &client, &copy)
		if copy.City != test.city || copy.Provider != test.org || copy.CountryCode != "US" || copy.IP != observed {
			t.Fatalf("unexpected observation %+v", copy)
		}
	}
}

func TestProxyRejectionRequiresReachableNeutralRoute(t *testing.T) {
	// Pretend to be the card's private entrance and verify the SOCKS5
	// negotiation is delivered to the configured ISP IP inside that route.
	listen, route := fakeEntrance(t)
	defer listen.Close()
	handshake := make(chan bool, 1)
	go func() {
		ok := false
		defer func() { handshake <- ok }()
		stream, err := listen.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		stream.SetDeadline(time.Now().Add(3 * time.Second))
		if dest, accepted := acceptEntrance(stream); !accepted || dest != netip.MustParseAddrPort("192.0.2.12:10000") {
			return
		}
		var pre [2]byte
		if _, err = io.ReadFull(stream, pre[:]); err != nil || pre[0] != 5 {
			return
		}
		methods := make([]byte, int(pre[1]))
		if _, err = io.ReadFull(stream, methods); err != nil {
			return
		}
		if _, err = stream.Write([]byte{5, 2}); err != nil {
			return
		}
		if _, err = io.ReadFull(stream, pre[:]); err != nil || pre[0] != 1 {
			return
		}
		login := make([]byte, int(pre[1]))
		if _, err = io.ReadFull(stream, login); err != nil || string(login) != "fixture-user" {
			return
		}
		if _, err = io.ReadFull(stream, pre[:1]); err != nil {
			return
		}
		passwd := make([]byte, int(pre[0]))
		if _, err = io.ReadFull(stream, passwd); err != nil || string(passwd) != "fixture-secret" {
			return
		}
		_, err = stream.Write([]byte{1, 1})
		ok = err == nil
	}()
	id := strings.Repeat("1", 64)
	node := map[string]interface{}{"name": route.Node, "type": "vless", "server": "192.0.2.1", "port": 443, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
	p := profile{doc: map[string]interface{}{"proxies": []interface{}{node}, "listeners": []interface{}{route.entry()}}, assigned: map[string]string{defaultID: id}}
	s := ISPSettings{Protocol: "socks5", Host: "192.0.2.12", Port: 10000, Username: "fixture-user", Password: "fixture-secret"}
	c := new(Controller)
	_, err := c.probeNeutralExit(context.Background(), p, s)
	if !errors.Is(err, errExitProxyUnreachable) || strings.Contains(err.Error(), s.Password) {
		t.Fatalf("unsafe or unclassified refusal: %v", err)
	}
	if !<-handshake {
		t.Fatal("proxy rejection was not actually measured via the VPN")
	}
	listen.Close()
	if _, err = c.probeNeutralExit(context.Background(), p, s); !errors.Is(err, errNeutralVPN) {
		t.Fatal("broken first hop treated as refused proxy")
	}
}
