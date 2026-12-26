package xkeen

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"xkeen-panel/internal/models"
)

const (
	testUUID = "89303473-6821-43c1-afef-63a8414ec30e"
	testPin  = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testPBK  = "G1GsOUOa65aBdfg31BnjfP7jmLtwP2zHEl1OBfwWSX4"
)

func convertURI(t *testing.T, uri string) map[string]interface{} {
	t.Helper()
	p, err := MihomoProxy(models.Server{RawURI: uri}, "n")
	if err != nil {
		t.Fatalf("%s: %v", uri, err)
	}
	return p
}

func jsonShape(v interface{}) interface{} {
	raw, _ := json.Marshal(v)
	var out interface{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func TestMihomoProxyTransports(t *testing.T) {
	cases := []struct {
		uri  string
		want map[string]interface{}
	}{
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&fp=chrome&flow=xtls-rprx-vision&type=tcp",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"flow": "xtls-rprx-vision", "tls": true, "servername": "a.example.com", "client-fingerprint": "chrome"}},
		{"vless://" + testUUID + "@a.example.com:443?security=reality&pbk=" + testPBK + "&sid=0123abcd&sni=www.example.com&fp=firefox&spx=%2F&flow=xtls-rprx-vision",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"flow": "xtls-rprx-vision", "tls": true, "servername": "www.example.com", "client-fingerprint": "firefox",
				"reality-opts": map[string]interface{}{"public-key": testPBK, "short-id": "0123abcd", "support-x25519mlkem768": true}}},
		{"vless://" + testUUID + "@a.example.com:443?security=reality&pbk=" + testPBK + "&sid=ab&sni=www.example.com&type=grpc&serviceName=gsvc",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"tls": true, "servername": "www.example.com", "client-fingerprint": "chrome", "network": "grpc",
				"grpc-opts":    map[string]interface{}{"grpc-service-name": "gsvc"},
				"reality-opts": map[string]interface{}{"public-key": testPBK, "short-id": "ab", "support-x25519mlkem768": true}}},
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&type=ws&path=%2Fws%3Fed%3D2048&host=cdn.example.com",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"tls": true, "servername": "a.example.com", "network": "ws",
				"ws-opts": map[string]interface{}{"path": "/ws", "max-early-data": 2048, "early-data-header-name": "Sec-WebSocket-Protocol",
					"headers": map[string]interface{}{"Host": "cdn.example.com"}}}},
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&type=httpupgrade&path=%2Fhu&host=h.example.com",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"tls": true, "servername": "a.example.com", "network": "ws",
				"ws-opts": map[string]interface{}{"path": "/hu", "v2ray-http-upgrade": true, "headers": map[string]interface{}{"Host": "h.example.com"}}}},
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&alpn=h2&pcs=" + testPin + "&type=xhttp&path=%2Fxh&mode=stream-one&extra=" +
			url.QueryEscape(`{"xPaddingBytes":"100-1000","xmux":{"maxConcurrency":"16-32","cMaxReuseTimes":0,"hKeepAlivePeriod":30}}`),
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"tls": true, "servername": "a.example.com", "alpn": []string{"h2"}, "fingerprint": testPin, "network": "xhttp",
				"xhttp-opts": map[string]interface{}{"path": "/xh", "host": "a.example.com", "mode": "stream-one", "x-padding-bytes": "100-1000",
					"reuse-settings": map[string]interface{}{"max-concurrency": "16-32", "c-max-reuse-times": "0"}}}},
		{"vless://" + testUUID + "@a.example.com:80?type=tcp&headerType=http&path=%2Fh&host=example.com",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 80, "uuid": testUUID, "udp": true,
				"network": "http", "http-opts": map[string]interface{}{"path": []string{"/h"}, "headers": map[string]interface{}{"Host": []string{"example.com"}}}}},
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&vcn=v.example.com&allowInsecure=1&type=tcp",
			map[string]interface{}{"name": "n", "type": "vless", "server": "a.example.com", "port": 443, "uuid": testUUID, "udp": true,
				"tls": true, "servername": "a.example.com", "name-cert-verify": "v.example.com"}},
		{"vmess://" + testUUID + "@a.example.com:443?encryption=auto&security=tls&sni=a.example.com&type=ws&path=%2Fvm",
			map[string]interface{}{"name": "n", "type": "vmess", "server": "a.example.com", "port": 443, "uuid": testUUID, "alterId": 0,
				"cipher": "auto", "udp": true, "tls": true, "servername": "a.example.com", "network": "ws", "ws-opts": map[string]interface{}{"path": "/vm"}}},
		{"trojan://secret@a.example.com:443?security=tls&sni=t.example.com&type=grpc&serviceName=tg",
			map[string]interface{}{"name": "n", "type": "trojan", "server": "a.example.com", "port": 443, "password": "secret", "udp": true,
				"sni": "t.example.com", "network": "grpc", "grpc-opts": map[string]interface{}{"grpc-service-name": "tg"}}},
		{"ss://aes-256-gcm:pw@a.example.com:8388",
			map[string]interface{}{"name": "n", "type": "ss", "server": "a.example.com", "port": 8388, "cipher": "aes-256-gcm", "password": "pw", "udp": true}},
		{"hy2://pass@a.example.com:443?sni=h.example.com&pcs=" + testPin + "&obfs=salamander&obfs-password=ob&up=50&down=200&mport=20000-20100&hop-interval=15",
			map[string]interface{}{"name": "n", "type": "hysteria2", "server": "a.example.com", "port": 443, "password": "pass",
				"sni": "h.example.com", "alpn": []string{"h3"}, "fingerprint": testPin, "obfs": "salamander", "obfs-password": "ob",
				"up": "50", "down": "200", "ports": "20000-20100", "hop-interval": "15"}},
	}
	for _, c := range cases {
		got := convertURI(t, c.uri)
		if !reflect.DeepEqual(jsonShape(got), jsonShape(c.want)) {
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(c.want)
			t.Errorf("%s\n got %s\nwant %s", c.uri, g, w)
		}
	}
}

// Everything the core cannot represent exactly is refused, never weakened.
func TestMihomoProxyRefusesWhatItCannotKeep(t *testing.T) {
	uris := []string{
		"vless://" + testUUID + "@a.example.com:443?security=reality&pbk=" + testPBK + "&pqv=abc",        // ML-DSA verification
		"vless://" + testUUID + "@a.example.com:443?security=tls&pcs=" + testPin + "," + testPin,         // two pins
		"vless://" + testUUID + "@a.example.com:443?security=tls&pcs=nothex",                             // broken pin
		"vless://" + testUUID + "@a.example.com:443?security=tls&type=kcp",                               // unknown transport
		"trojan://p@a.example.com:443?security=reality&pbk=" + testPBK + "&pqv=abc",                      // ML-DSA verification
		"trojan://p@a.example.com:443?security=tls&pcs=" + testPin + "," + testPin,                       // two pins
		"vless://" + testUUID + "@a.example.com:443?security=tls&type=grpc&serviceName=g&mode=multi",     // gRPC multi
		"vless://" + testUUID + "@a.example.com:443?security=tls&flow=xtls-rprx-vision-udp443",           // flow variant
		"hy2://pass@a.example.com:443?fm=" + url.QueryEscape(`{"udp":[{"type":"other","settings":{}}]}`), // unknown mask
	}
	for _, uri := range uris {
		if p, err := MihomoProxy(models.Server{RawURI: uri}, "n"); err == nil {
			t.Errorf("%s converted to %v", uri, p)
		}
	}
	outbounds := []string{
		`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},"streamSettings":{"network":"kcp"}}`,
		`{"protocol":"vless","sendThrough":"10.0.0.1","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"}}`,
		`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},"streamSettings":{"sockopt":{"interface":"eth3"}}}`,
		`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},"streamSettings":{"security":"tls","tlsSettings":{"allowInsecure":true}}}`,
		`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},"streamSettings":{"security":"tls","tlsSettings":{"certificates":[{}]}}}`,
		`{"protocol":"trojan","settings":{"servers":[{"address":"a.example.com","port":443,"password":"p"}]},"streamSettings":{"network":"xhttp","security":"tls"}}`,
		`{"protocol":"trojan","settings":{"servers":[{"address":"a.example.com","port":443,"password":"p"}]}}`,
		`{"protocol":"shadowsocks","settings":{"servers":[{"address":"a.example.com","port":443,"password":"p","method":"aes-256-gcm"}]},"streamSettings":{"network":"ws"}}`,
		`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},"streamSettings":{"network":"xhttp","security":"tls","xhttpSettings":{"downloadSettings":{"address":"b.example.com","port":443,"network":"xhttp","security":"none"}}}}`,
	}
	for _, raw := range outbounds {
		if p, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(raw)}, "n"); err == nil {
			t.Errorf("%s converted to %v", raw, p)
		}
	}
	_, err := MihomoProxy(models.Server{RawProfile: json.RawMessage(`{"outbounds":[]}`)}, "n")
	if !errors.Is(err, ErrProfileUnsupported) {
		t.Fatalf("profile: %v", err)
	}
}

func TestMihomoProxyJSONOutbounds(t *testing.T) {
	cases := []struct{ raw, want string }{
		{`{"protocol":"vless","settings":{"address":"a.example.com","port":80,"id":"` + testUUID + `","encryption":"none"},
		"streamSettings":{"network":"tcp","tcpSettings":{"header":{"type":"http","request":{"path":["/h"],"headers":{"Host":["example.com"]}}}}}}`,
			`{"http-opts":{"headers":{"Host":["example.com"]},"path":["/h"]},"name":"n","network":"http","port":80,"server":"a.example.com","type":"vless","udp":true,"uuid":"` + testUUID + `"}`},
		{`{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},
		"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"s.example.com","pinnedPeerCertSha256":"` + strings.ToUpper(testPin) + `","verifyPeerCertByName":"v.example.com"}}}`,
			`{"fingerprint":"` + testPin + `","name":"n","name-cert-verify":"v.example.com","port":443,"server":"a.example.com","servername":"s.example.com","tls":true,"type":"vless","udp":true,"uuid":"` + testUUID + `"}`},
	}
	for _, c := range cases {
		p, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(c.raw)}, "n")
		if err != nil {
			t.Fatalf("%s: %v", c.raw, err)
		}
		var want interface{}
		_ = json.Unmarshal([]byte(c.want), &want)
		if !reflect.DeepEqual(jsonShape(p), want) {
			g, _ := json.Marshal(p)
			t.Errorf("got %s\nwant %s", g, c.want)
		}
	}
}

func TestMihomoProxyXHTTPDownloadChannel(t *testing.T) {
	raw := `{"protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"` + testUUID + `","encryption":"none"},
	"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"publicKey":"` + testPBK + `","serverName":"up.example.com","fingerprint":"chrome"},
	"xhttpSettings":{"path":"/up","mode":"auto","downloadSettings":{"address":"b.example.com","port":8443,"network":"xhttp","security":"tls",
	"tlsSettings":{"serverName":"down.example.com","fingerprint":"chrome"},"xhttpSettings":{"path":"/down","xmux":{"maxConnections":4}}}}}}`
	p, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(raw)}, "n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"path": "/up", "mode": "auto", "download-settings": map[string]interface{}{
		"path": "/down", "server": "b.example.com", "port": 8443, "tls": true, "servername": "down.example.com", "client-fingerprint": "chrome",
		"reuse-settings": map[string]interface{}{"max-connections": "4"}}}
	if !reflect.DeepEqual(jsonShape(p["xhttp-opts"]), jsonShape(want)) {
		g, _ := json.Marshal(p["xhttp-opts"])
		t.Fatalf("got %s", g)
	}
}

// The result never decides the route by itself.
func TestMihomoProxyHasNoRouteKeys(t *testing.T) {
	p := convertURI(t, "vless://"+testUUID+"@a.example.com:443?security=tls&sni=a.example.com")
	for _, key := range []string{"dialer-proxy", "interface-name", "routing-mark", "skip-cert-verify"} {
		if _, ok := p[key]; ok {
			t.Fatalf("unexpected %s", key)
		}
	}
	if !strings.HasPrefix(p["name"].(string), "n") {
		t.Fatal("name")
	}
}

func TestConvertServersCountsProfiles(t *testing.T) {
	servers := []models.Server{
		{ID: 1, RawURI: "vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com"},
		{ID: 2, RawProfile: json.RawMessage(`{"outbounds":[]}`)},
		{ID: 3, RawURI: "vless://" + testUUID + "@a.example.com:443?security=tls&type=grpc&mode=multi"},
	}
	got := ConvertServers(servers, func(s models.Server) string { return "s" })
	if len(got.Proxies) != 1 || got.Profiles != 1 || got.Refused[3] == "" {
		t.Fatalf("%+v", got)
	}
}

// Fields that never reached the wire under Xray are carried as their absence:
// the result must be exactly the conversion of the same server without them.
// Anything with an effect stays refused.
func TestMihomoProxyDropsOnlyNoOpLeftovers(t *testing.T) {
	base := "vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&alpn=h2&fp=firefox&flow=xtls-rprx-vision&allowInsecure=0&insecure=0&type=tcp"
	pairs := [][2]string{
		// XHTTP mode left on a raw TCP link (with the default path).
		{base + "&mode=stream-one&path=%2F", base},
		{base + "&mode=packet-up", base},
		// xmux.maxReuseTimes is no Xray field; Xray ignores it.
		{"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&type=xhttp&path=%2Fx&mode=stream-one&extra=" +
			url.QueryEscape(`{"xmux":{"maxConnections":1,"maxReuseTimes":0}}`),
			"vless://" + testUUID + "@a.example.com:443?security=tls&sni=a.example.com&type=xhttp&path=%2Fx&mode=stream-one&extra=" +
				url.QueryEscape(`{"xmux":{"maxConnections":1}}`)},
	}
	for _, p := range pairs {
		got, want := convertURI(t, p[0]), convertURI(t, p[1])
		if !reflect.DeepEqual(jsonShape(got), jsonShape(want)) {
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(want)
			t.Errorf("%s\n got %s\nwant %s", p[0], g, w)
		}
	}
	hy := func(quic string) string {
		return `{"protocol":"hysteria","settings":{"version":2,"address":"a.example.com","port":443},"streamSettings":{"network":"hysteria","security":"tls",` +
			`"tlsSettings":{"serverName":"h.example.com"},"hysteriaSettings":{"version":2,"auth":"pw"},"finalmask":{"quicParams":` + quic + `}}}`
	}
	for _, debug := range []string{"false", "true"} {
		got, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(hy(`{"debug":` + debug + `,"congestion":"bbr"}`))}, "n")
		if err != nil {
			t.Fatalf("debug %s: %v", debug, err)
		}
		want, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(hy(`{"congestion":"bbr"}`))}, "n")
		if err != nil || !reflect.DeepEqual(jsonShape(got), jsonShape(want)) {
			t.Errorf("debug %s: got %v want %v (%v)", debug, got, want, err)
		}
	}
	refused := []string{
		base + "&mode=gun",                  // not an XHTTP mode
		base + "&mode=stream-one&path=%2Fx", // a real path on raw TCP
		strings.Replace(base, "type=tcp", "type=ws", 1) + "&mode=stream-one", // only raw TCP drops it
		base + "&mode=stream-one&fm=" + url.QueryEscape(`{"tcp":[{"type":"fragment","settings":{"packets":"tlshello","length":"100-200"}}]}`),
		"vless://" + testUUID + "@a.example.com:443?security=tls&type=xhttp&extra=" + url.QueryEscape(`{"xmux":{"maxReuseTime":0}}`), // unknown key
	}
	for _, uri := range refused {
		if p, err := MihomoProxy(models.Server{RawURI: uri}, "n"); err == nil {
			t.Errorf("%s converted to %v", uri, p)
		}
	}
	if p, err := MihomoProxy(models.Server{RawOutbound: json.RawMessage(hy(`{"debug":"yes","congestion":"bbr"}`))}, "n"); err == nil {
		t.Errorf("non-boolean debug converted to %v", p)
	}
}
