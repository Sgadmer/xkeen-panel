package cardcontroller

import (
	"bufio"
	"context"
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

func (c *Controller) probeNeutralExit(parent context.Context, p profile, s ISPSettings) (ExitProxyObservation, error) {
	if !s.Configured() {
		return ExitProxyObservation{}, errors.New("сначала укажите адрес выходного прокси")
	}
	if err := s.validate(); err != nil {
		return ExitProxyObservation{}, err
	}
	route, err := neutralRoute(p)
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
			// Explicitly bound the TLS connection to the card's entrance as well.
			dialCtx, stop := context.WithTimeout(dialCtx, 6*time.Second)
			defer stop()
			conn, err := dialRouteTCP(dialCtx, route, netip.MustParseAddr(s.Host), s.Port)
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
		result.UDP = testISPDatagram(ctx, s, route)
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
