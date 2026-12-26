package xkeen

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	for i := 0; i < 20; i++ {
		port := freePort(t)
		if c, err := net.ListenPacket("udp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			c.Close()
			return port
		}
	}
	t.Fatal("no free port")
	return 0
}

func selfSigned(t *testing.T, dir string) (certFile, keyFile, pin string, cert tls.Certificate) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "localhost"},
		DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	certFile, keyFile = filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	_ = os.WriteFile(certFile, certPEM, 0600)
	_ = os.WriteFile(keyFile, keyPEM, 0600)
	sum := sha256.Sum256(der)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile, hex.EncodeToString(sum[:]), pair
}

func startProcess(t *testing.T, ctx context.Context, bin string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(ctx, bin, args...)
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			log := out.String()
			if len(log) > 4000 {
				log = log[len(log)-4000:]
			}
			t.Logf("%s output:\n%s", filepath.Base(bin), log)
		}
	})
}

func waitTCP(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond); err == nil {
			c.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("port %d did not open", port)
}

// End to end: every transport the subscription can carry is converted and
// carries a real HTTP request through a real Xray server (Hysteria2: through
// a Mihomo server). TLS servers are verified by certificate pin only, so a
// conversion that dropped the pin could not connect.
func TestMihomoProxyEndToEnd(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	target := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "xkp-ok") })}
	tl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go target.Serve(tl)
	defer target.Close()
	targetPort := tl.Addr().(*net.TCPAddr).Port

	certFile, keyFile, pin, pair := selfSigned(t, dir)
	// Reality borrows the handshake of a real TLS 1.3 site.
	dest, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := dest.Accept()
			if err != nil {
				return
			}
			go func() { _ = c.(*tls.Conn).Handshake(); time.Sleep(time.Second); c.Close() }()
		}
	}()
	defer dest.Close()
	priv, _ := ecdh.X25519().GenerateKey(rand.Reader)
	privKey := base64.RawURLEncoding.EncodeToString(priv.Bytes())
	pubKey := base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
	ss2022 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))

	tlsServer := map[string]interface{}{"certificates": []interface{}{map[string]interface{}{"certificateFile": certFile, "keyFile": keyFile}}}
	reality := map[string]interface{}{"dest": dest.Addr().String(), "serverNames": []string{"www.example.com"}, "privateKey": privKey, "shortIds": []string{"0123abcd"}}
	vless := func(flow string) map[string]interface{} {
		c := map[string]interface{}{"id": testUUID}
		if flow != "" {
			c["flow"] = flow
		}
		return map[string]interface{}{"clients": []interface{}{c}, "decryption": "none"}
	}
	vlessOut := func(port int, flow string, stream string) string {
		f := ""
		if flow != "" {
			f = `,"flow":"` + flow + `"`
		}
		return fmt.Sprintf(`{"protocol":"vless","settings":{"address":"127.0.0.1","port":%d,"id":"%s","encryption":"none"%s},"streamSettings":%s}`, port, testUUID, f, stream)
	}
	tlsClient := `"security":"tls","tlsSettings":{"serverName":"localhost","fingerprint":"chrome","pinnedPeerCertSha256":"` + pin + `"`

	type tcase struct {
		name    string
		inbound map[string]interface{}
		server  models.Server
	}
	var cases []tcase
	add := func(name, proto string, settings, stream map[string]interface{}, server func(port int) models.Server) {
		port := freePort(t)
		in := map[string]interface{}{"tag": name, "listen": "127.0.0.1", "port": port, "protocol": proto, "settings": settings, "streamSettings": stream}
		cases = append(cases, tcase{name, in, server(port)})
	}
	raw := func(s string) models.Server { return models.Server{RawOutbound: json.RawMessage(s)} }

	add("vless-tls-vision", "vless", vless("xtls-rprx-vision"), map[string]interface{}{"network": "tcp", "security": "tls", "tlsSettings": tlsServer},
		func(p int) models.Server {
			return raw(vlessOut(p, "xtls-rprx-vision", `{"network":"tcp",`+tlsClient+`}}`))
		})
	// Links as one provider issues them: XHTTP leftovers on a raw TCP link.
	add("vless-tls-vision-leftover-mode", "vless", vless("xtls-rprx-vision"), map[string]interface{}{"network": "tcp", "security": "tls", "tlsSettings": tlsServer},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("vless://%s@127.0.0.1:%d?security=tls&sni=localhost&pcs=%s&alpn=h2&fp=firefox&flow=xtls-rprx-vision"+
				"&allowInsecure=0&insecure=0&type=tcp&mode=stream-one&path=%%2F&encryption=none", testUUID, p, pin)}
		})
	add("vless-xhttp-maxreusetimes", "vless", vless(""), map[string]interface{}{"network": "xhttp", "security": "tls", "tlsSettings": tlsServer, "xhttpSettings": map[string]interface{}{"path": "/xm"}},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("vless://%s@127.0.0.1:%d?security=tls&sni=localhost&pcs=%s&alpn=h2&fp=firefox&type=xhttp&path=%%2Fxm&mode=stream-one&encryption=none&extra=%s",
				testUUID, p, pin, url.QueryEscape(`{"xmux":{"maxConnections":1,"maxReuseTimes":0}}`))}
		})
	add("vless-ws-tls-ed", "vless", vless(""), map[string]interface{}{"network": "ws", "security": "tls", "tlsSettings": tlsServer, "wsSettings": map[string]interface{}{"path": "/ws"}},
		func(p int) models.Server {
			return raw(vlessOut(p, "", `{"network":"ws","wsSettings":{"path":"/ws?ed=2048","host":"localhost"},`+tlsClient+`}}`))
		})
	add("vless-httpupgrade-tls", "vless", vless(""), map[string]interface{}{"network": "httpupgrade", "security": "tls", "tlsSettings": tlsServer, "httpupgradeSettings": map[string]interface{}{"path": "/hu"}},
		func(p int) models.Server {
			return raw(vlessOut(p, "", `{"network":"httpupgrade","httpupgradeSettings":{"path":"/hu","host":"localhost"},`+tlsClient+`}}`))
		})
	add("vless-grpc-tls", "vless", vless(""), map[string]interface{}{"network": "grpc", "security": "tls", "tlsSettings": tlsServer, "grpcSettings": map[string]interface{}{"serviceName": "gsvc"}},
		func(p int) models.Server {
			return raw(vlessOut(p, "", `{"network":"grpc","grpcSettings":{"serviceName":"gsvc"},`+tlsClient+`,"alpn":["h2"]}}`))
		})
	add("vless-xhttp-tls", "vless", vless(""), map[string]interface{}{"network": "xhttp", "security": "tls", "tlsSettings": tlsServer, "xhttpSettings": map[string]interface{}{"path": "/xh"}},
		func(p int) models.Server {
			return raw(vlessOut(p, "", `{"network":"xhttp","xhttpSettings":{"path":"/xh","mode":"stream-one","xmux":{"maxConcurrency":"16-32","hMaxRequestTimes":"600-900"}},`+tlsClient+`,"alpn":["h2"]}}`))
		})
	add("vless-tcp-httpheader", "vless", vless(""), map[string]interface{}{"network": "tcp", "tcpSettings": map[string]interface{}{"header": map[string]interface{}{"type": "http",
		// Xray answers 400 when the request does not match: a dropped path
		// or Host would fail here.
		"request": map[string]interface{}{"path": []string{"/h"}, "headers": map[string]interface{}{"Host": []string{"example.com"}}}}}},
		func(p int) models.Server {
			return raw(vlessOut(p, "", `{"network":"tcp","tcpSettings":{"header":{"type":"http","request":{"path":["/h"],"headers":{"Host":["example.com"]}}}}}`))
		})
	realityURI := func(p int, extra string) models.Server {
		return models.Server{RawURI: fmt.Sprintf("vless://%s@127.0.0.1:%d?security=reality&pbk=%s&sid=0123abcd&sni=www.example.com&fp=chrome%s", testUUID, p, pubKey, extra)}
	}
	add("vless-reality-vision", "vless", vless("xtls-rprx-vision"), map[string]interface{}{"network": "tcp", "security": "reality", "realitySettings": reality},
		func(p int) models.Server { return realityURI(p, "&flow=xtls-rprx-vision&type=tcp") })
	add("vless-grpc-reality", "vless", vless(""), map[string]interface{}{"network": "grpc", "security": "reality", "realitySettings": reality, "grpcSettings": map[string]interface{}{"serviceName": "gsvc"}},
		func(p int) models.Server { return realityURI(p, "&type=grpc&serviceName=gsvc") })
	add("vless-xhttp-reality", "vless", vless(""), map[string]interface{}{"network": "xhttp", "security": "reality", "realitySettings": reality,
		"xhttpSettings": map[string]interface{}{"path": "/xr", "extra": map[string]interface{}{"xPaddingBytes": "100-1000"}}},
		func(p int) models.Server {
			return realityURI(p, "&type=xhttp&path=%2Fxr&mode=stream-one&extra="+url.QueryEscape(`{"xPaddingBytes":"100-1000"}`))
		})
	add("vmess-ws-tls", "vmess", map[string]interface{}{"clients": []interface{}{map[string]interface{}{"id": testUUID}}},
		map[string]interface{}{"network": "ws", "security": "tls", "tlsSettings": tlsServer, "wsSettings": map[string]interface{}{"path": "/vm"}},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("vmess://%s@127.0.0.1:%d?encryption=auto&security=tls&sni=localhost&pcs=%s&type=ws&path=%%2Fvm", testUUID, p, pin)}
		})
	add("trojan-tls", "trojan", map[string]interface{}{"clients": []interface{}{map[string]interface{}{"password": "tp"}}},
		map[string]interface{}{"network": "tcp", "security": "tls", "tlsSettings": tlsServer},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("trojan://tp@127.0.0.1:%d?security=tls&sni=localhost&fp=chrome&pcs=%s", p, pin)}
		})
	add("trojan-grpc-tls", "trojan", map[string]interface{}{"clients": []interface{}{map[string]interface{}{"password": "tp"}}},
		map[string]interface{}{"network": "grpc", "security": "tls", "tlsSettings": tlsServer, "grpcSettings": map[string]interface{}{"serviceName": "tg"}},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("trojan://tp@127.0.0.1:%d?security=tls&sni=localhost&alpn=h2&pcs=%s&type=grpc&serviceName=tg", p, pin)}
		})
	add("ss-aes256", "shadowsocks", map[string]interface{}{"method": "aes-256-gcm", "password": "sp", "network": "tcp,udp"}, map[string]interface{}{"network": "tcp"},
		func(p int) models.Server {
			return models.Server{RawURI: fmt.Sprintf("ss://aes-256-gcm:sp@127.0.0.1:%d", p)}
		})
	add("ss-2022", "shadowsocks", map[string]interface{}{"method": "2022-blake3-aes-128-gcm", "password": ss2022, "network": "tcp,udp"}, map[string]interface{}{"network": "tcp"},
		func(p int) models.Server {
			return models.Server{RawURI: "ss://" + url.UserPassword("2022-blake3-aes-128-gcm", ss2022).String() + "@127.0.0.1:" + strconv.Itoa(p)}
		})

	var inbounds []interface{}
	for _, c := range cases {
		inbounds = append(inbounds, c.inbound)
	}
	xcfg := map[string]interface{}{
		"log":      map[string]interface{}{"loglevel": "warning"},
		"inbounds": inbounds,
		"outbounds": []interface{}{
			map[string]interface{}{"tag": "local", "protocol": "freedom", "settings": map[string]interface{}{"finalRules": []interface{}{
				map[string]interface{}{"action": "allow", "ip": []string{"127.0.0.1/32"}, "port": strconv.Itoa(targetPort)}}}},
			map[string]interface{}{"tag": "deny", "protocol": "blackhole"},
		},
		"routing": map[string]interface{}{"rules": []interface{}{
			map[string]interface{}{"type": "field", "ip": []string{"127.0.0.1/32"}, "port": strconv.Itoa(targetPort), "outboundTag": "local"},
			map[string]interface{}{"type": "field", "network": "tcp,udp", "outboundTag": "deny"},
		}},
	}
	xpath := filepath.Join(dir, "xray.json")
	data, _ := json.Marshal(xcfg)
	_ = os.WriteFile(xpath, data, 0600)
	startProcess(t, ctx, xray, "run", "-c", xpath)

	// Hysteria2 is served by a second Mihomo.
	hyPort := freeUDPPort(t)
	hyHome := filepath.Join(dir, "hy")
	_ = os.MkdirAll(hyHome, 0700)
	// The core reads certificates only from inside its home folder.
	for _, f := range []string{certFile, keyFile} {
		data, _ := os.ReadFile(f)
		_ = os.WriteFile(filepath.Join(hyHome, filepath.Base(f)), data, 0600)
	}
	hyCfg := fmt.Sprintf(`mode: rule
log-level: warning
ipv6: false
listeners:
  - { name: hy, type: hysteria2, listen: 127.0.0.1, port: %d, users: { u1: hp }, certificate: c.pem, private-key: k.pem, alpn: [h3], obfs: salamander, obfs-password: ob }
rules:
  - AND,((IP-CIDR,127.0.0.1/32,no-resolve),(DST-PORT,%d)),DIRECT
  - MATCH,REJECT
`, hyPort, targetPort)
	_ = os.WriteFile(filepath.Join(hyHome, "config.yaml"), []byte(hyCfg), 0600)
	startProcess(t, ctx, mihomo, "-d", hyHome, "-f", filepath.Join(hyHome, "config.yaml"))
	cases = append(cases, tcase{name: "hysteria2-obfs", server: models.Server{RawURI: fmt.Sprintf("hy2://hp@127.0.0.1:%d?sni=localhost&pcs=%s&obfs=salamander&obfs-password=ob", hyPort, pin)}})
	// The JSON form with Xray's debug switch, as one provider issues it.
	cases = append(cases, tcase{name: "hysteria2-quic-debug", server: raw(fmt.Sprintf(`{"protocol":"hysteria","settings":{"version":2,"address":"127.0.0.1","port":%d},`+
		`"streamSettings":{"network":"hysteria","security":"tls","tlsSettings":{"serverName":"localhost","pinnedPeerCertSha256":"%s","alpn":["h3"]},`+
		`"hysteriaSettings":{"version":2,"auth":"hp"},"finalmask":{"udp":[{"type":"salamander","settings":{"password":"ob"}}],"quicParams":{"debug":false,"congestion":"bbr"}}}}`, hyPort, pin))})

	// The client: one Mihomo with every converted server, each behind its own
	// loopback SOCKS listener.
	var proxies, listeners []interface{}
	ports := map[string]int{}
	for _, c := range cases {
		p, err := MihomoProxy(c.server, c.name)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		proxies = append(proxies, p)
		ports[c.name] = freePort(t)
		listeners = append(listeners, map[string]interface{}{"name": "in-" + c.name, "type": "socks", "listen": "127.0.0.1", "port": ports[c.name], "udp": false, "proxy": c.name})
	}
	client := map[string]interface{}{"mode": "rule", "log-level": "warning", "ipv6": false, "proxies": proxies, "listeners": listeners, "rules": []string{"MATCH,REJECT"}}
	home := filepath.Join(dir, "client")
	_ = os.MkdirAll(home, 0700)
	cy, _ := yaml.Marshal(client)
	_ = os.WriteFile(filepath.Join(home, "config.yaml"), cy, 0600)
	if out, err := exec.Command(mihomo, "-t", "-d", home, "-f", filepath.Join(home, "config.yaml")).CombinedOutput(); err != nil {
		t.Fatalf("mihomo -t: %v\n%s", err, out)
	}
	startProcess(t, ctx, mihomo, "-d", home, "-f", filepath.Join(home, "config.yaml"))
	for _, c := range cases {
		waitTCP(t, ports[c.name])
		if c.inbound != nil {
			waitTCP(t, c.inbound["port"].(int))
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			proxyURL, _ := url.Parse("socks5://127.0.0.1:" + strconv.Itoa(ports[c.name]))
			hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}}
			var last error
			for attempt := 0; attempt < 3; attempt++ {
				resp, err := hc.Get("http://127.0.0.1:" + strconv.Itoa(targetPort) + "/")
				if err == nil {
					body, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					if string(body) == "xkp-ok" {
						return
					}
					err = fmt.Errorf("body %q", body)
				}
				last = err
				time.Sleep(500 * time.Millisecond)
			}
			t.Fatal(last)
		})
	}
}

// A wrong pin must fail: the conversion keeps the certificate check.
func TestMihomoProxyWrongPinFails(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	certFile, keyFile, _, _ := selfSigned(t, dir)
	port, socks := freePort(t), freePort(t)
	xcfg := fmt.Sprintf(`{"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"trojan","settings":{"clients":[{"password":"tp"}]},
"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"certificates":[{"certificateFile":%q,"keyFile":%q}]}}}],
"outbounds":[{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1/32"]}]}}]}`, port, certFile, keyFile)
	_ = os.WriteFile(filepath.Join(dir, "x.json"), []byte(xcfg), 0600)
	startProcess(t, ctx, xray, "run", "-c", filepath.Join(dir, "x.json"))
	p, err := MihomoProxy(models.Server{RawURI: fmt.Sprintf("trojan://tp@127.0.0.1:%d?security=tls&sni=localhost&pcs=%s", port, testPin)}, "t")
	if err != nil {
		t.Fatal(err)
	}
	client := map[string]interface{}{"mode": "rule", "log-level": "warning", "proxies": []interface{}{p},
		"listeners": []interface{}{map[string]interface{}{"name": "in", "type": "socks", "listen": "127.0.0.1", "port": socks, "udp": false, "proxy": "t"}},
		"rules":     []string{"MATCH,REJECT"}}
	cy, _ := yaml.Marshal(client)
	_ = os.WriteFile(filepath.Join(dir, "c.yaml"), cy, 0600)
	startProcess(t, ctx, mihomo, "-d", dir, "-f", filepath.Join(dir, "c.yaml"))
	waitTCP(t, socks)
	waitTCP(t, port)
	target := freePort(t)
	l, _ := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(target))
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
			c.Close()
		}
	}()
	proxyURL, _ := url.Parse("socks5://127.0.0.1:" + strconv.Itoa(socks))
	hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	if resp, err := hc.Get("http://127.0.0.1:" + strconv.Itoa(target) + "/"); err == nil {
		resp.Body.Close()
		t.Fatal("a server with a different certificate was accepted")
	}
}
