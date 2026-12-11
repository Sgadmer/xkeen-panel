package cardcontroller

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// ExitProxyObservation describes the exit as seen by an external HTTPS server.
// Location and network metadata are best effort and refer to that observed IP.
type ExitProxyObservation struct {
	IP          string `json:"ip"`
	UDP         string `json:"udp"`
	CountryCode string `json:"country_code,omitempty"`
	City        string `json:"city,omitempty"`
	Provider    string `json:"provider,omitempty"`
	CheckedAt   string `json:"checked_at"`
}

var errNeutralVPN = errors.New("не удалось подключиться к VPN для проверки прокси")

// The original endpoint also accepts a draft. Use the same neutral probe as
// saved cards without saving the draft or routing any application traffic.
func (c *Controller) TestExitProxy(ctx context.Context, patch ExitProxyPatch) (map[string]string, error) {
	if !patch.onlyEndpoint() {
		return nil, errors.New("для проверки укажите только адрес и данные прокси")
	}
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	s, err := p.isp.patched(patch)
	if err != nil {
		return nil, err
	}
	result, err := c.probeNeutralExit(ctx, p, s)
	if err != nil {
		return nil, err
	}
	return map[string]string{"service_id": defaultID, "ip": result.IP, "udp": result.UDP, "checked_at": result.CheckedAt,
		"country_code": result.CountryCode, "city": result.City, "provider": result.Provider}, nil
}

// Resolve the saved VPN first hop independently of service rules and the
// current exit selector, which may intentionally be blocked during a change.
func neutralVPNWorker(p profile) (map[string]interface{}, error) {
	route := p.assigned[defaultID]
	fixed := route != "" && route != directTarget
	if !fixed {
		route = p.scopeID()
	}
	// With a direct default, clients may still have working VPN tunnels.
	// Choose a panel-owned worker by its stable identity, independently of
	// which (if any) service happens to be using that worker at this moment.
	var spare map[string]interface{}
	for _, raw := range list(p.doc["proxies"]) {
		w := object(raw)
		name := str(w["name"])
		id, managed := strings.CutPrefix(name, nodePrefix)
		first, generation, pool := strings.Cut(id, "-")
		port, _ := w["port"].(int)
		uuid, err := hex.DecodeString(strings.ReplaceAll(str(w["uuid"]), "-", ""))
		if !managed || !validHash(first) || pool && !validHash(generation) ||
			w["type"] != "vless" || w["server"] != "127.0.0.1" || w["tls"] != true || w["dialer-proxy"] != nil ||
			port < 1 || port > 65535 || !validHash(str(w["fingerprint"])) || err != nil || len(uuid) != 16 {
			continue
		}
		if validHash(route) && p.endpointName(route, name) {
			return w, nil
		}
		if !fixed && p.doc[stateKey] != nil && (spare == nil || name < str(spare["name"])) {
			spare = w
		}
	}
	if spare != nil {
		return spare, nil
	}
	return nil, errors.New("для проверки прокси нужен работающий VPN-узел панели; проверьте выбранный VPN или автопул")
}

func (c *Controller) probeNeutralExit(parent context.Context, p profile, s ISPSettings) (ExitProxyObservation, error) {
	if !s.Configured() {
		return ExitProxyObservation{}, errors.New("сначала укажите адрес выходного прокси")
	}
	if err := s.validate(); err != nil {
		return ExitProxyObservation{}, err
	}
	worker, err := neutralVPNWorker(p)
	if err != nil {
		return ExitProxyObservation{}, err
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	proxyURL := &url.URL{Scheme: s.Protocol, Host: net.JoinHostPort(s.Host, strconv.Itoa(s.Port))}
	if s.Username != "" {
		proxyURL.User = url.UserPassword(s.Username, s.Password)
	}
	var reached atomic.Bool
	tr := &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true,
		DialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			if addr != proxyURL.Host {
				return nil, errNeutralVPN
			}
			// net/http detaches background dials from request cancellation.
			// Explicitly bound the TLS connection to the local worker as well.
			dialCtx, stop := context.WithTimeout(dialCtx, 6*time.Second)
			defer stop()
			conn, err := dialWorkerTCP(dialCtx, worker, netip.MustParseAddr(s.Host), s.Port)
			if err == nil {
				if deadline, ok := ctx.Deadline(); ok {
					conn.SetDeadline(deadline)
				}
				reached.Store(true)
			}
			return conn, err
		}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://1.1.1.1/cdn-cgi/trace", nil)
	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return ExitProxyObservation{}, parent.Err()
		}
		if !reached.Load() {
			return ExitProxyObservation{}, errNeutralVPN
		}
		// Never return a transport error: it may contain the proxy URL.
		return ExitProxyObservation{}, errExitProxyUnreachable
	}
	result, err := readEgressTrace(resp)
	if err != nil {
		return ExitProxyObservation{}, err
	}
	result.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	populateExitNetwork(ctx, client, &result)
	result.UDP = "unsupported"
	if s.Protocol == "socks5" {
		result.UDP = "unavailable"
		if testISPDatagram(ctx, s, worker) {
			result.UDP = "verified"
		}
	}
	if parent.Err() != nil {
		return ExitProxyObservation{}, parent.Err()
	}
	return result, nil
}

func readEgressTrace(resp *http.Response) (ExitProxyObservation, error) {
	defer resp.Body.Close()
	result := ExitProxyObservation{}
	if resp.StatusCode == http.StatusOK {
		sc := bufio.NewScanner(io.LimitReader(resp.Body, 4096))
		for sc.Scan() {
			key, val, _ := strings.Cut(sc.Text(), "=")
			switch key {
			case "ip":
				if ip, err := netip.ParseAddr(val); err == nil && ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.Unmap().IsPrivate() {
					result.IP = ip.Unmap().String()
				}
			case "loc":
				result.CountryCode = exitCountryCode(val)
			}
		}
		if sc.Err() == nil && result.IP != "" {
			return result, nil
		}
	}
	return ExitProxyObservation{}, errors.New("проверочный сервер не подтвердил выходной IP")
}

func exitCountryCode(v string) string {
	if len(v) == 2 && v != "XX" && v[0] >= 'A' && v[0] <= 'Z' && v[1] >= 'A' && v[1] <= 'Z' {
		return v
	}
	return ""
}

// The lookup is made over the same VPN and ISP proxy. Explicitly look up the
// first observer's IP; a load-balanced ISP may change IP between connections.
func populateExitNetwork(parent context.Context, client *http.Client, result *ExitProxyObservation) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://ipinfo.io/"+result.IP+"/json", nil)
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var info struct{ IP, Country, City, Org string }
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info) != nil {
		return
	}
	ip, err := netip.ParseAddr(info.IP)
	if err != nil || ip.Unmap().String() != result.IP {
		return
	}
	result.Provider = exitNetworkLabel(info.Org)
	country := exitCountryCode(info.Country)
	if result.CountryCode == "" {
		result.CountryCode = country
	}
	if country != "" && country == result.CountryCode {
		result.City = exitNetworkLabel(info.City)
	}
}

func exitNetworkLabel(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 200 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	return value
}

// The managed worker's only inbound is VLESS/TCP over TLS, with a pinned
// self-signed certificate. Only this loopback socket is ever dialed locally.
func dialWorkerTCP(ctx context.Context, w map[string]interface{}, dest netip.Addr, port int) (net.Conn, error) {
	return dialWorker(ctx, w, dest, port, 1)
}

func dialWorker(ctx context.Context, w map[string]interface{}, dest netip.Addr, port int, command byte) (net.Conn, error) {
	invalid := errors.New("не подтверждён локальный VPN карточки")
	listenPort, ok := w["port"].(int)
	id, err := hex.DecodeString(strings.ReplaceAll(str(w["uuid"]), "-", ""))
	if !ok || listenPort < 1 || listenPort > 65535 || err != nil || len(id) != 16 {
		return nil, invalid
	}
	pin, err := hex.DecodeString(str(w["fingerprint"]))
	if err != nil || len(pin) != sha256.Size {
		return nil, invalid
	}
	d := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: str(w["servername"]),
		InsecureSkipVerify: true, // Private worker certificate, verified by its exact SHA256 digest below.
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return invalid
			}
			digest := sha256.Sum256(state.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(digest[:], pin) != 1 {
				return invalid
			}
			return nil
		}}}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(listenPort)))
	if err != nil {
		return nil, invalid
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	} else {
		conn.SetDeadline(time.Now().Add(18 * time.Second))
	}
	// VLESS v0: UUID, zero extensions, TCP command, destination port and IP.
	header := append([]byte{0}, id...)
	header = append(header, 0, command)
	header = binary.BigEndian.AppendUint16(header, uint16(port))
	if dest.Is4() {
		header = append(header, 1)
	} else {
		header = append(header, 3)
	}
	header = append(header, dest.AsSlice()...)
	if _, err = conn.Write(header); err != nil {
		conn.Close()
		return nil, invalid
	}
	return &workerResponseConn{Conn: conn}, nil
}

type workerResponseConn struct {
	net.Conn
	started bool
}

func (c *workerResponseConn) Read(b []byte) (int, error) {
	if !c.started {
		var prefix [2]byte
		if _, err := io.ReadFull(c.Conn, prefix[:]); err != nil {
			return 0, err
		}
		if prefix[0] != 0 {
			return 0, errors.New("некорректный ответ VPN карточки")
		}
		if _, err := io.CopyN(io.Discard, c.Conn, int64(prefix[1])); err != nil {
			return 0, err
		}
		c.started = true
	}
	return c.Conn.Read(b)
}
