package xkeen

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"xkeen-panel/internal/models"
)

// The panel keeps every subscription in one canonical form, the Xray
// outbound (BuildServerOutbound). MihomoProxy turns that outbound into a
// proxy of the core itself, so the core reaches the VPN server directly.
//
// Mihomo silently treats an unknown transport as plain TCP and ignores
// unknown keys. A missed setting could therefore weaken a connection without
// any error (for example, a dropped certificate pin). The conversion is a
// whitelist: every field is either translated, deliberately dropped because
// it cannot affect security or the route, or the server is refused.

// ErrProfileUnsupported marks a provider's complete Xray profile. The core
// cannot run one; the panel reports such entries as skipped.
var ErrProfileUnsupported = errors.New("сборные профили Xray панелью не поддерживаются")

func unsupported(what string) error {
	return fmt.Errorf("сервер не поддерживается: %s", what)
}

// MihomoProxy converts one server of the subscription to a Mihomo proxy
// named name. The result never contains a dialer-proxy, interface or
// routing mark: the caller decides how the core reaches the server.
func MihomoProxy(server models.Server, name string) (map[string]interface{}, error) {
	if len(server.RawProfile) > 0 {
		return nil, ErrProfileUnsupported
	}
	if strings.TrimSpace(name) == "" {
		return nil, unsupported("пустое имя")
	}
	outbound, err := BuildServerOutbound(server, "endpoint", nil)
	if err != nil {
		return nil, err
	}
	return mihomoFromOutbound(outbound, name)
}

func mihomoFromOutbound(ob map[string]interface{}, name string) (map[string]interface{}, error) {
	for key, value := range ob {
		switch key {
		case "tag", "protocol", "settings", "streamSettings":
		case "mux":
			// Xray's mux.cool has no counterpart in the core; a server accepts
			// plain streams as well. Dropping it changes no route.
		default:
			if value != nil {
				return nil, unsupported("параметр " + key)
			}
		}
	}
	if hasOutboundDependency(ob) {
		return nil, unsupported("составной outbound")
	}
	address, port, proto, err := outboundMetadata(ob)
	if err != nil {
		return nil, err
	}
	proxy := map[string]interface{}{"name": name, "server": address, "port": port}
	settings := mapOf(ob["settings"])
	stream := mapOf(ob["streamSettings"])
	if stream == nil {
		stream = map[string]interface{}{}
	}
	switch proto {
	case "vless":
		err = mihomoVLESS(proxy, settings)
	case "vmess":
		err = mihomoVMess(proxy, settings)
	case "trojan":
		err = mihomoTrojan(proxy, settings)
	case "shadowsocks":
		err = mihomoShadowsocks(proxy, settings)
	case "socks", "http":
		err = mihomoPlainProxy(proxy, proto, settings)
	case "hysteria2":
		return mihomoHysteria2(proxy, stream)
	default:
		err = unsupported("протокол " + proto)
	}
	if err != nil {
		return nil, err
	}
	if err := mihomoStream(proxy, proto, stream); err != nil {
		return nil, err
	}
	return proxy, nil
}

// vnext/servers entry, or the flat form for VLESS.
func singleEntry(settings map[string]interface{}, list string) map[string]interface{} {
	if entries, ok := settings[list].([]interface{}); ok && len(entries) == 1 {
		return mapOf(entries[0])
	}
	return settings
}

func onlyKeys(m map[string]interface{}, where string, allowed ...string) error {
	for key, value := range m {
		if value == nil {
			continue
		}
		known := false
		for _, a := range allowed {
			if key == a {
				known = true
				break
			}
		}
		if !known {
			return unsupported(where + "." + key)
		}
	}
	return nil
}

func text(m map[string]interface{}, key string) string {
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func mihomoVLESS(proxy, settings map[string]interface{}) error {
	entry := singleEntry(settings, "vnext")
	user := entry
	if users, ok := entry["users"].([]interface{}); ok {
		if len(users) != 1 {
			return unsupported("несколько пользователей VLESS")
		}
		user = mapOf(users[0])
		if err := onlyKeys(entry, "vnext", "address", "port", "users"); err != nil {
			return err
		}
		if err := onlyKeys(user, "user", "id", "flow", "encryption", "level", "email"); err != nil {
			return err
		}
	} else if err := onlyKeys(settings, "settings", "address", "port", "id", "flow", "encryption", "level", "email"); err != nil {
		return err
	}
	proxy["type"] = "vless"
	proxy["uuid"] = text(user, "id")
	proxy["udp"] = true
	switch flow := text(user, "flow"); flow {
	case "", "none":
	case "xtls-rprx-vision":
		proxy["flow"] = flow
	default:
		return unsupported("flow " + flow)
	}
	if enc := text(user, "encryption"); enc != "" && enc != "none" {
		proxy["encryption"] = enc
	}
	return nil
}

func mihomoVMess(proxy, settings map[string]interface{}) error {
	entry := singleEntry(settings, "vnext")
	users, _ := entry["users"].([]interface{})
	if len(users) != 1 {
		return unsupported("VMess без единственного пользователя")
	}
	user := mapOf(users[0])
	if err := onlyKeys(entry, "vnext", "address", "port", "users"); err != nil {
		return err
	}
	if err := onlyKeys(user, "user", "id", "security", "alterId", "level", "email"); err != nil {
		return err
	}
	if aid := jsonPort(user["alterId"]); aid != 0 {
		return unsupported("VMess alterId")
	}
	cipher := text(user, "security")
	if cipher == "" {
		cipher = "auto"
	}
	switch cipher {
	case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
	default:
		return unsupported("шифр VMess " + cipher)
	}
	proxy["type"] = "vmess"
	proxy["uuid"] = text(user, "id")
	proxy["alterId"] = 0
	proxy["cipher"] = cipher
	proxy["udp"] = true
	return nil
}

func mihomoTrojan(proxy, settings map[string]interface{}) error {
	entry := singleEntry(settings, "servers")
	if err := onlyKeys(entry, "servers", "address", "port", "password", "level", "email"); err != nil {
		return err
	}
	proxy["type"] = "trojan"
	proxy["password"] = text(entry, "password")
	proxy["udp"] = true
	return nil
}

func mihomoShadowsocks(proxy, settings map[string]interface{}) error {
	entry := singleEntry(settings, "servers")
	if err := onlyKeys(entry, "servers", "address", "port", "password", "method", "level", "email", "uot", "UoTVersion"); err != nil {
		return err
	}
	method := text(entry, "method")
	switch method {
	case "aes-128-gcm", "aes-256-gcm", "chacha20-poly1305", "chacha20-ietf-poly1305", "xchacha20-poly1305", "xchacha20-ietf-poly1305",
		"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
	default:
		return unsupported("метод Shadowsocks " + method)
	}
	if method == "chacha20-poly1305" {
		method = "chacha20-ietf-poly1305"
	}
	if method == "xchacha20-poly1305" {
		method = "xchacha20-ietf-poly1305"
	}
	proxy["type"] = "ss"
	proxy["cipher"] = method
	proxy["password"] = text(entry, "password")
	proxy["udp"] = true
	if entry["uot"] == true {
		proxy["udp-over-tcp"] = true
		if v := jsonPort(entry["UoTVersion"]); v > 0 {
			proxy["udp-over-tcp-version"] = v
		}
	}
	return nil
}

func mihomoPlainProxy(proxy map[string]interface{}, proto string, settings map[string]interface{}) error {
	entry := singleEntry(settings, "servers")
	if err := onlyKeys(entry, "servers", "address", "port", "users", "user", "pass", "level", "email"); err != nil {
		return err
	}
	user, pass := text(entry, "user"), text(entry, "pass")
	if users, ok := entry["users"].([]interface{}); ok {
		if len(users) > 1 {
			return unsupported("несколько пользователей прокси")
		}
		if len(users) == 1 {
			u := mapOf(users[0])
			if err := onlyKeys(u, "user", "user", "pass", "level", "email"); err != nil {
				return err
			}
			user, pass = text(u, "user"), text(u, "pass")
		}
	}
	proxy["type"] = map[string]string{"socks": "socks5", "http": "http"}[proto]
	if user != "" || pass != "" {
		proxy["username"], proxy["password"] = user, pass
	}
	if proto == "socks" {
		proxy["udp"] = true
	}
	return nil
}

// mihomoStream applies the transport and its security layer.
func mihomoStream(proxy map[string]interface{}, proto string, stream map[string]interface{}) error {
	if err := onlyKeys(stream, "streamSettings", "network", "security", "tlsSettings", "realitySettings",
		"tcpSettings", "rawSettings", "wsSettings", "grpcSettings", "xhttpSettings", "httpupgradeSettings",
		"httpSettings", "sockopt"); err != nil {
		return err
	}
	if sockopt := mapOf(stream["sockopt"]); sockopt != nil {
		// The policy-routing mark is the core's own (routing-mark).
		if err := onlyKeys(sockopt, "sockopt", "mark"); err != nil {
			return err
		}
	}
	network := canonicalNetwork(text(stream, "network"))
	if network == "" {
		network = "tcp"
	}
	security := text(stream, "security")
	if security == "none" {
		security = ""
	}
	kind := proxy["type"]
	switch kind {
	case "ss", "socks5", "http":
		if network != "tcp" {
			return unsupported("транспорт " + network + " для этого протокола")
		}
		if security != "" {
			// The core's SOCKS and HTTP clients lack part of the TLS settings
			// (server name, browser fingerprint); refuse instead of losing them.
			return unsupported("TLS поверх этого протокола")
		}
	case "trojan":
		if network != "tcp" && network != "ws" && network != "grpc" {
			return unsupported("транспорт " + network + " для Trojan")
		}
		if security == "" {
			return unsupported("Trojan без TLS")
		}
	}
	if err := mihomoTransport(proxy, network, stream); err != nil {
		return err
	}
	switch security {
	case "":
		if network == "h2" || network == "xhttp" && kind != "vless" {
			return unsupported("транспорт без TLS")
		}
		return nil
	case "tls":
		return mihomoTLS(proxy, mapOf(stream["tlsSettings"]))
	case "reality":
		if kind != "vless" && kind != "trojan" && kind != "vmess" {
			return unsupported("Reality для этого протокола")
		}
		return mihomoReality(proxy, mapOf(stream["realitySettings"]))
	default:
		return unsupported("защита " + security)
	}
}

func mihomoTransport(proxy map[string]interface{}, network string, stream map[string]interface{}) error {
	switch network {
	case "tcp":
		tcp := mapOf(stream["tcpSettings"])
		if tcp == nil {
			tcp = mapOf(stream["rawSettings"])
		}
		header := mapOf(tcp["header"])
		if err := onlyKeys(tcp, "tcpSettings", "header", "acceptProxyProtocol"); err != nil {
			return err
		}
		switch text(header, "type") {
		case "", "none":
			return nil
		case "http":
			if proxy["type"] != "vless" && proxy["type"] != "vmess" {
				return unsupported("HTTP-маскировка для этого протокола")
			}
			if err := onlyKeys(header, "header", "type", "request"); err != nil {
				return err
			}
			request := mapOf(header["request"])
			if err := onlyKeys(request, "request", "path", "headers", "method", "version"); err != nil {
				return err
			}
			opts := map[string]interface{}{}
			if m := text(request, "method"); m != "" {
				opts["method"] = m
			}
			if paths := mihomoStrings(request["path"]); len(paths) > 0 {
				opts["path"] = paths
			}
			if headers := mapOf(request["headers"]); len(headers) > 0 {
				h := map[string]interface{}{}
				for k, v := range headers {
					h[k] = mihomoStrings(v)
				}
				opts["headers"] = h
			}
			proxy["network"] = "http"
			proxy["http-opts"] = opts
			return nil
		default:
			return unsupported("маскировка TCP " + text(header, "type"))
		}
	case "ws", "httpupgrade":
		key := "wsSettings"
		if network == "httpupgrade" {
			key = "httpupgradeSettings"
		}
		ws := mapOf(stream[key])
		if err := onlyKeys(ws, key, "path", "host", "headers", "heartbeatPeriod"); err != nil {
			return err
		}
		opts := map[string]interface{}{}
		path := text(ws, "path")
		if parsed, err := url.Parse(path); err == nil && parsed.RawQuery != "" {
			query := parsed.Query()
			if ed := query.Get("ed"); ed != "" && len(query) == 1 {
				n, err := strconv.Atoi(ed)
				if err != nil || n <= 0 {
					return unsupported("early data в пути WebSocket")
				}
				path = parsed.Path
				if network == "ws" {
					opts["max-early-data"] = n
					opts["early-data-header-name"] = "Sec-WebSocket-Protocol"
				}
			}
		}
		if path != "" {
			opts["path"] = path
		}
		headers := map[string]interface{}{}
		for k, v := range mapOf(ws["headers"]) {
			headers[k] = fmt.Sprint(v)
		}
		if host := text(ws, "host"); host != "" {
			headers["Host"] = host
		}
		if len(headers) > 0 {
			opts["headers"] = headers
		}
		if network == "httpupgrade" {
			opts["v2ray-http-upgrade"] = true
		}
		proxy["network"] = "ws"
		proxy["ws-opts"] = opts
		return nil
	case "grpc":
		grpc := mapOf(stream["grpcSettings"])
		if err := onlyKeys(grpc, "grpcSettings", "serviceName", "multiMode", "user_agent", "idle_timeout", "health_check_timeout", "permit_without_stream", "initial_windows_size"); err != nil {
			return err
		}
		if grpc["multiMode"] == true {
			return unsupported("gRPC multiMode")
		}
		opts := map[string]interface{}{}
		if s := text(grpc, "serviceName"); s != "" {
			if strings.Contains(s, "/") {
				return unsupported("составное имя сервиса gRPC")
			}
			opts["grpc-service-name"] = s
		}
		if ua := text(grpc, "user_agent"); ua != "" {
			opts["grpc-user-agent"] = ua
		}
		proxy["network"] = "grpc"
		proxy["grpc-opts"] = opts
		return nil
	case "h2", "http":
		h2 := mapOf(stream["httpSettings"])
		if err := onlyKeys(h2, "httpSettings", "host", "path"); err != nil {
			return err
		}
		opts := map[string]interface{}{}
		if hosts := mihomoStrings(h2["host"]); len(hosts) > 0 {
			opts["host"] = hosts
		}
		if p := text(h2, "path"); p != "" {
			opts["path"] = p
		}
		proxy["network"] = "h2"
		proxy["h2-opts"] = opts
		return nil
	case "xhttp":
		if proxy["type"] != "vless" {
			return unsupported("XHTTP для этого протокола")
		}
		opts, err := mihomoXHTTP(mapOf(stream["xhttpSettings"]), false)
		if err != nil {
			return err
		}
		proxy["network"] = "xhttp"
		proxy["xhttp-opts"] = opts
		return nil
	default:
		return unsupported("транспорт " + network)
	}
}

func mihomoXHTTP(x map[string]interface{}, download bool) (map[string]interface{}, error) {
	allowed := []string{"path", "host", "mode", "headers", "noGRPCHeader", "xPaddingBytes", "scMaxEachPostBytes", "scMinPostsIntervalMs", "xmux", "downloadSettings", "extra"}
	if err := onlyKeys(x, "xhttpSettings", allowed...); err != nil {
		return nil, err
	}
	if extra := mapOf(x["extra"]); extra != nil {
		// The URI form keeps the same keys one level down.
		merged := map[string]interface{}{}
		for k, v := range extra {
			merged[k] = v
		}
		for k, v := range x {
			if k != "extra" {
				if old, exists := merged[k]; exists && fmt.Sprint(old) != fmt.Sprint(v) {
					return nil, unsupported("противоречивые параметры XHTTP")
				}
				merged[k] = v
			}
		}
		return mihomoXHTTP(merged, download)
	}
	opts := map[string]interface{}{}
	if p := text(x, "path"); p != "" {
		opts["path"] = p
	}
	if h := text(x, "host"); h != "" {
		opts["host"] = h
	}
	if download {
		if text(x, "mode") != "" || x["noGRPCHeader"] != nil || x["xPaddingBytes"] != nil || x["scMaxEachPostBytes"] != nil || x["scMinPostsIntervalMs"] != nil || x["downloadSettings"] != nil {
			return nil, unsupported("параметр XHTTP в отдельном канале загрузки")
		}
	} else {
		switch mode := text(x, "mode"); mode {
		case "":
		case "auto", "packet-up", "stream-up", "stream-one":
			opts["mode"] = mode
		default:
			return nil, unsupported("режим XHTTP " + mode)
		}
		if x["noGRPCHeader"] == true {
			opts["no-grpc-header"] = true
		}
		for xray, mihomo := range map[string]string{"xPaddingBytes": "x-padding-bytes", "scMaxEachPostBytes": "sc-max-each-post-bytes", "scMinPostsIntervalMs": "sc-min-posts-interval-ms"} {
			if v, ok, err := rangeValue(x[xray]); err != nil {
				return nil, unsupported("XHTTP " + xray)
			} else if ok {
				opts[mihomo] = v
			}
		}
	}
	if headers := mapOf(x["headers"]); len(headers) > 0 {
		h := map[string]interface{}{}
		for k, v := range headers {
			h[k] = fmt.Sprint(v)
		}
		opts["headers"] = h
	}
	if xmux := mapOf(x["xmux"]); xmux != nil {
		reuse := map[string]interface{}{}
		// "maxReuseTimes" is no Xray field (the name is cMaxReuseTimes): Xray
		// ignores it whatever the value, so the server never ran with such a
		// limit. Dropping it keeps the connection exactly as Xray made it.
		if err := onlyKeys(xmux, "xmux", "maxConcurrency", "maxConnections", "cMaxReuseTimes", "maxReuseTimes", "hMaxRequestTimes", "hMaxReusableSecs", "hKeepAlivePeriod"); err != nil {
			return nil, err
		}
		for xray, mihomo := range map[string]string{"maxConcurrency": "max-concurrency", "maxConnections": "max-connections", "cMaxReuseTimes": "c-max-reuse-times", "hMaxRequestTimes": "h-max-request-times", "hMaxReusableSecs": "h-max-reusable-secs"} {
			if v, ok, err := rangeValue(xmux[xray]); err != nil {
				return nil, unsupported("XHTTP xmux." + xray)
			} else if ok {
				reuse[mihomo] = v
			}
		}
		// hKeepAlivePeriod tunes idle pings only; the router's core has no
		// such setting and the connection works without it.
		if len(reuse) > 0 {
			opts["reuse-settings"] = reuse
		}
	}
	if ds := mapOf(x["downloadSettings"]); ds != nil {
		if download {
			return nil, unsupported("вложенный канал загрузки XHTTP")
		}
		d, err := mihomoXHTTPDownload(ds)
		if err != nil {
			return nil, err
		}
		opts["download-settings"] = d
	}
	return opts, nil
}

// The separate download channel of XHTTP: its own server and TLS.
func mihomoXHTTPDownload(ds map[string]interface{}) (map[string]interface{}, error) {
	if err := onlyKeys(ds, "downloadSettings", "address", "port", "network", "security", "tlsSettings", "realitySettings", "xhttpSettings", "sockopt"); err != nil {
		return nil, err
	}
	if n := text(ds, "network"); n != "" && n != "xhttp" {
		return nil, unsupported("канал загрузки XHTTP по " + n)
	}
	if sockopt := mapOf(ds["sockopt"]); sockopt != nil {
		if err := onlyKeys(sockopt, "sockopt", "mark"); err != nil {
			return nil, err
		}
	}
	d, err := mihomoXHTTP(mapOf(ds["xhttpSettings"]), true)
	if err != nil {
		return nil, err
	}
	if a := text(ds, "address"); a != "" {
		d["server"] = a
	}
	if p := jsonPort(ds["port"]); p != 0 {
		if p < 1 || p > 65535 {
			return nil, unsupported("порт канала загрузки XHTTP")
		}
		d["port"] = p
	}
	sec := map[string]interface{}{"type": "vless"}
	switch text(ds, "security") {
	case "", "none":
		return nil, unsupported("канал загрузки XHTTP без TLS")
	case "tls":
		if err := mihomoTLS(sec, mapOf(ds["tlsSettings"])); err != nil {
			return nil, err
		}
	case "reality":
		if err := mihomoReality(sec, mapOf(ds["realitySettings"])); err != nil {
			return nil, err
		}
	default:
		return nil, unsupported("защита канала загрузки XHTTP")
	}
	delete(sec, "type")
	for k, v := range sec {
		d[k] = v
	}
	return d, nil
}

// Xray ranges are a number, "a-b" or {from, to}; the core takes "a-b".
func rangeValue(v interface{}) (string, bool, error) {
	switch r := v.(type) {
	case nil:
		return "", false, nil
	case string:
		r = strings.TrimSpace(r)
		if r == "" {
			return "", false, nil
		}
		parts := strings.Split(r, "-")
		if len(parts) > 2 {
			return "", false, errors.New("range")
		}
		for _, p := range parts {
			if _, err := strconv.Atoi(strings.TrimSpace(p)); err != nil {
				return "", false, errors.New("range")
			}
		}
		return strings.ReplaceAll(r, " ", ""), true, nil
	case map[string]interface{}:
		from, to := jsonPort(r["from"]), jsonPort(r["to"])
		if from < 0 || to < from || len(r) != 2 {
			return "", false, errors.New("range")
		}
		if from == to {
			return strconv.Itoa(from), true, nil
		}
		return fmt.Sprintf("%d-%d", from, to), true, nil
	default:
		n := jsonPort(v)
		if n < 0 {
			return "", false, errors.New("range")
		}
		return strconv.Itoa(n), true, nil
	}
}

func mihomoStrings(v interface{}) []string {
	switch l := v.(type) {
	case string:
		if l == "" {
			return nil
		}
		return []string{l}
	case []string:
		return l
	case []interface{}:
		out := make([]string, 0, len(l))
		for _, item := range l {
			out = append(out, fmt.Sprint(item))
		}
		return out
	}
	return nil
}

// Xray's "none"/"unsafe" mean the plain Go handshake: no imitation.
func browserFingerprint(fp string) string {
	switch strings.ToLower(fp) {
	case "", "none", "unsafe":
		return ""
	}
	return strings.ToLower(fp)
}

// sniKey is "sni" for Trojan and Hysteria2, "servername" for the others.
func sniKey(proxy map[string]interface{}) string {
	switch proxy["type"] {
	case "trojan", "hysteria2":
		return "sni"
	}
	return "servername"
}

func mihomoTLS(proxy, tls map[string]interface{}) error {
	if err := onlyKeys(tls, "tlsSettings", "serverName", "fingerprint", "alpn", "pinnedPeerCertSha256",
		"verifyPeerCertByName", "echConfigList", "allowInsecure", "enableSessionResumption"); err != nil {
		return err
	}
	if tls["allowInsecure"] == true {
		return unsupported("проверка сертификата отключена")
	}
	proxy["tls"] = true
	if proxy["type"] == "trojan" || proxy["type"] == "hysteria2" {
		delete(proxy, "tls")
	}
	if sni := text(tls, "serverName"); sni != "" {
		proxy[sniKey(proxy)] = sni
	}
	if fp := browserFingerprint(text(tls, "fingerprint")); fp != "" && proxy["type"] != "hysteria2" {
		proxy["client-fingerprint"] = fp
	}
	if alpn := mihomoStrings(tls["alpn"]); len(alpn) > 0 {
		proxy["alpn"] = alpn
	}
	if pins := text(tls, "pinnedPeerCertSha256"); pins != "" {
		if strings.Contains(pins, ",") {
			return unsupported("несколько отпечатков сертификата")
		}
		pin, ok := formatCertificatePin(pins)
		if !ok {
			return unsupported("отпечаток сертификата")
		}
		proxy["fingerprint"] = pin
	}
	if name := text(tls, "verifyPeerCertByName"); name != "" {
		proxy["name-cert-verify"] = name
	}
	if ech := text(tls, "echConfigList"); ech != "" {
		proxy["ech-opts"] = map[string]interface{}{"enable": true, "config": ech}
	}
	return nil
}

func mihomoReality(proxy, reality map[string]interface{}) error {
	if err := onlyKeys(reality, "realitySettings", "publicKey", "shortId", "serverName", "fingerprint", "spiderX"); err != nil {
		// mldsa65Verify and other keys have no counterpart in the core.
		return err
	}
	key := text(reality, "publicKey")
	if key == "" {
		return unsupported("Reality без публичного ключа")
	}
	opts := map[string]interface{}{"public-key": key, "support-x25519mlkem768": true}
	if id := text(reality, "shortId"); id != "" {
		opts["short-id"] = id
	}
	// spiderX only shapes the client's cover request; it is dropped.
	proxy["tls"] = true
	if proxy["type"] == "trojan" {
		delete(proxy, "tls")
	}
	if sni := text(reality, "serverName"); sni != "" {
		proxy[sniKey(proxy)] = sni
	}
	fp := browserFingerprint(text(reality, "fingerprint"))
	if fp == "" {
		fp = "chrome"
	}
	proxy["client-fingerprint"] = fp
	proxy["reality-opts"] = opts
	return nil
}

func mihomoHysteria2(proxy, stream map[string]interface{}) (map[string]interface{}, error) {
	if err := onlyKeys(stream, "streamSettings", "network", "security", "tlsSettings", "hysteriaSettings", "finalmask", "sockopt"); err != nil {
		return nil, err
	}
	if sockopt := mapOf(stream["sockopt"]); sockopt != nil {
		if err := onlyKeys(sockopt, "sockopt", "mark"); err != nil {
			return nil, err
		}
	}
	if text(stream, "security") != "tls" {
		return nil, unsupported("Hysteria2 без TLS")
	}
	h := mapOf(stream["hysteriaSettings"])
	if err := onlyKeys(h, "hysteriaSettings", "version", "auth"); err != nil {
		return nil, err
	}
	proxy["type"] = "hysteria2"
	proxy["password"] = text(h, "auth")
	if err := mihomoTLS(proxy, mapOf(stream["tlsSettings"])); err != nil {
		return nil, err
	}
	fm := mapOf(stream["finalmask"])
	if err := onlyKeys(fm, "finalmask", "udp", "quicParams"); err != nil {
		return nil, err
	}
	if udp, ok := fm["udp"].([]interface{}); ok {
		if len(udp) != 1 {
			return nil, unsupported("маскировка Hysteria2")
		}
		m := mapOf(udp[0])
		if text(m, "type") != "salamander" || len(m) != 2 {
			return nil, unsupported("маскировка Hysteria2")
		}
		s := mapOf(m["settings"])
		if err := onlyKeys(s, "salamander", "password"); err != nil || text(s, "password") == "" {
			return nil, unsupported("маскировка Hysteria2")
		}
		proxy["obfs"] = "salamander"
		proxy["obfs-password"] = text(s, "password")
	} else if fm["udp"] != nil {
		return nil, unsupported("маскировка Hysteria2")
	}
	quic := mapOf(fm["quicParams"])
	if err := onlyKeys(quic, "quicParams", "brutalUp", "brutalDown", "congestion", "udpHop", "debug"); err != nil {
		return nil, err
	}
	// debug only turns on Xray's congestion-control log; nothing on the wire
	// depends on it. Xray refuses a non-boolean value, so does the panel.
	if v, present := quic["debug"]; present && v != nil {
		if _, ok := v.(bool); !ok {
			return nil, unsupported("quicParams.debug")
		}
	}
	switch c := text(quic, "congestion"); c {
	case "", "brutal", "force-brutal", "bbr":
		if c == "bbr" && (quic["brutalUp"] != nil || quic["brutalDown"] != nil) {
			return nil, unsupported("BBR с заданной скоростью")
		}
	default:
		return nil, unsupported("управление перегрузкой " + c)
	}
	for xray, mihomo := range map[string]string{"brutalUp": "up", "brutalDown": "down"} {
		if v := text(quic, xray); v != "" {
			mbps, err := bpsToMbps(v)
			if err != nil {
				return nil, unsupported("скорость Hysteria2")
			}
			proxy[mihomo] = mbps
		}
	}
	if hop := mapOf(quic["udpHop"]); hop != nil {
		if err := onlyKeys(hop, "udpHop", "ports", "interval"); err != nil {
			return nil, err
		}
		ports, _, ok := formatHopPorts([]string{text(hop, "ports")})
		if !ok {
			return nil, unsupported("перескок портов Hysteria2")
		}
		proxy["ports"] = ports
		interval := text(hop, "interval")
		if interval == "" {
			interval = "30"
		}
		if strings.Contains(interval, "-") {
			// The router's core takes one interval; use the shortest.
			interval = strings.SplitN(interval, "-", 2)[0]
		}
		if n, err := strconv.Atoi(interval); err != nil || n < 5 {
			return nil, unsupported("интервал перескока Hysteria2")
		}
		proxy["hop-interval"] = interval
	}
	if _, set := proxy["sni"]; !set {
		proxy["sni"] = proxy["server"]
	}
	return proxy, nil
}

// "12500000bps" → "12" (whole Mbps, at least 1).
func bpsToMbps(v string) (string, error) {
	n, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(v), "bps"), 64)
	if err != nil || n <= 0 {
		return "", errors.New("bandwidth")
	}
	m := int(n / 1e6)
	if m < 1 {
		m = 1
	}
	return strconv.Itoa(m), nil
}

// MihomoConversion reports, for a list of servers, which convert and why the
// others do not. Profiles are counted separately for the panel's notice.
type MihomoConversion struct {
	Proxies  map[int]map[string]interface{} // by server ID
	Profiles int
	Refused  map[int]string
}

func ConvertServers(servers []models.Server, name func(models.Server) string) MihomoConversion {
	out := MihomoConversion{Proxies: map[int]map[string]interface{}{}, Refused: map[int]string{}}
	for _, s := range servers {
		p, err := MihomoProxy(s, name(s))
		switch {
		case errors.Is(err, ErrProfileUnsupported):
			out.Profiles++
		case err != nil:
			out.Refused[s.ID] = err.Error()
		default:
			out.Proxies[s.ID] = p
		}
	}
	return out
}
