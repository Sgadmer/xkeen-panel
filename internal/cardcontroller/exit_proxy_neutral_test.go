package cardcontroller

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNeutralProxyWorkerIgnoresServiceAssignments(t *testing.T) {
	first, other := strings.Repeat("1", 64), strings.Repeat("2", 64)
	worker := func(key string) map[string]interface{} {
		return map[string]interface{}{
			"name": nodePrefix + key, "type": "vless", "server": "127.0.0.1", "tls": true,
			"port": 11111, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "fingerprint": strings.Repeat("a", 64),
		}
	}
	wFirst, wOther := worker(first), worker(other)
	p := profile{doc: map[string]interface{}{"proxies": []interface{}{wOther, wFirst}}, assigned: map[string]string{"claude": other, defaultID: first}}
	got, err := neutralVPNWorker(p)
	if err != nil || got["name"] != wFirst["name"] {
		t.Fatal("neutral probe did not use configured default VPN")
	}
	delete(p.assigned, "claude")
	got, err = neutralVPNWorker(p)
	if err != nil || got["name"] != wFirst["name"] {
		t.Fatal("neutral probe requires a service assignment")
	}
	delete(p.assigned, defaultID)
	if _, err = neutralVPNWorker(p); err == nil {
		t.Fatal("an unmanaged profile was used as the neutral VPN")
	}
	p.doc[stateKey] = map[string]any{}
	if got, err = neutralVPNWorker(p); err != nil || got["name"] != wFirst["name"] {
		t.Fatal("direct default did not choose a deterministic managed worker")
	}
	p.assigned[defaultID] = strings.Repeat("f", 64)
	if _, err = neutralVPNWorker(p); err == nil {
		t.Fatal("a missing explicit VPN was silently replaced")
	}
	delete(p.assigned, defaultID)
	wPool := worker(allPoolID + "-" + strings.Repeat("a", 64))
	p.doc["proxies"] = []interface{}{wOther, wPool}
	if got, err = neutralVPNWorker(p); err != nil || got["name"] != wPool["name"] {
		t.Fatal("general automatic pool not found")
	}
	wPool["dialer-proxy"] = "DIRECT"
	delete(wOther, "fingerprint")
	if _, err = neutralVPNWorker(p); err == nil {
		t.Fatal("unexpected worker accepted")
	}
}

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

func TestProxyRejectionRequiresReachablePinnedNeutralWorker(t *testing.T) {
	// Pretend to be the local VLESS worker and verify the SOCKS5 negotiation
	// is delivered to the configured ISP IP inside that authenticated socket.
	certServer := httptest.NewTLSServer(http.NotFoundHandler())
	certificate := certServer.TLS.Certificates[0]
	certServer.Close()
	listen, err := tls.Listen("tcp4", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}})
	if err != nil {
		t.Fatal(err)
	}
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
		var hdr [26]byte
		if _, err = io.ReadFull(stream, hdr[:]); err != nil || hdr[18] != 1 || binary.BigEndian.Uint16(hdr[19:21]) != 10000 || hdr[21] != 1 || string(hdr[22:]) != string([]byte{192, 0, 2, 12}) {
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
		if _, err = stream.Write([]byte{0, 0, 5, 2}); err != nil {
			return
		} // VLESS response + user/pass auth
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
	sum := sha256.Sum256(certificate.Certificate[0])
	w := map[string]interface{}{"name": nodePrefix + id, "server": "127.0.0.1", "type": "vless", "tls": true, "port": listen.Addr().(*net.TCPAddr).Port,
		"uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "fingerprint": hex.EncodeToString(sum[:]), "servername": "fixture"}
	p := profile{doc: map[string]interface{}{"proxies": []interface{}{w}}, assigned: map[string]string{defaultID: id}}
	s := ISPSettings{Protocol: "socks5", Host: "192.0.2.12", Port: 10000, Username: "fixture-user", Password: "fixture-secret"}
	c := new(Controller)
	_, err = c.probeNeutralExit(context.Background(), p, s)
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
