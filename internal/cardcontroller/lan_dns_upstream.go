package cardcontroller

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strconv"
	"time"
)

const (
	lanDoHPrimary   = "1.1.1.1"
	lanDoHSecondary = "1.0.0.1"
	lanDoHMediaType = "application/dns-message"
	lanDoHTimeout   = 5 * time.Second
)

var errLANDoH = errors.New("защищённый DNS недоступен")

type lanDoHTransport struct{ *http.Transport }

func (tr *lanDoHTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Check the origin even when the TCP dial is to a proxy or the
	// connection is already open. A redirect must never change the target.
	u := req.URL
	if u == nil || req.Method != http.MethodPost || (req.Host != "" && req.Host != u.Host) ||
		(u.Host != lanDoHPrimary && u.Host != lanDoHSecondary) || u.String() != "https://"+u.Host+"/dns-query" {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errLANDoH
	}
	// dialWorker sets an absolute deadline. Retain it for any proxy
	// negotiation, then clear it for the lifetime of the pooled TLS session.
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		if err := info.Conn.SetDeadline(time.Time{}); err != nil {
			info.Conn.Close()
		}
	}}
	resp, err := tr.Transport.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if err != nil {
		// Proxy errors can contain an address, credentials or a server message.
		return nil, errLANDoH
	}
	return resp, nil
}

func newLANDoH(worker map[string]interface{}, isp *ISPSettings) (*http.Client, error) {
	// Reuse the existing verifier with only the supplied worker available.
	// Pin a snapshot so changes to a profile cannot repurpose a live client.
	w := maps.Clone(worker)
	if _, err := neutralVPNWorker(profile{doc: map[string]any{stateKey: map[string]any{}, "proxies": []any{w}}}); err != nil {
		return nil, errLANDoH
	}
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 2 * time.Second,
		IdleConnTimeout: 30 * time.Second, MaxIdleConns: 4, MaxIdleConnsPerHost: 2, MaxConnsPerHost: 8,
		DisableCompression: true, MaxResponseHeaderBytes: 16384,
	}
	var proxyAddr string
	if isp != nil {
		if !isp.Configured() || isp.validate() != nil {
			return nil, errLANDoH
		}
		proxyAddr = net.JoinHostPort(isp.Host, strconv.Itoa(isp.Port))
		u := &url.URL{Scheme: isp.Protocol, Host: proxyAddr}
		if isp.Username != "" {
			u.User = url.UserPassword(isp.Username, isp.Password)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if network != "tcp" || (proxyAddr != "" && addr != proxyAddr) ||
			(proxyAddr == "" && addr != lanDoHPrimary+":443" && addr != lanDoHSecondary+":443") {
			return nil, errLANDoH
		}
		endpoint, err := netip.ParseAddrPort(addr)
		if err != nil {
			return nil, errLANDoH
		}
		// net/http can continue dialing after the requesting goroutine leaves.
		ctx, cancel := context.WithTimeout(ctx, lanDoHTimeout/2)
		defer cancel()
		return dialWorkerTCP(ctx, w, endpoint.Addr(), int(endpoint.Port()))
	}
	return &http.Client{
		Transport: &lanDoHTransport{tr}, Timeout: lanDoHTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

// The LAN listener handles the question syntax and downstream UDP payload
// size. Both upstream addresses use the same mandatory worker/proxy chain.
func queryLANDoH(parent context.Context, client *http.Client, request []byte) ([]byte, error) {
	if client == nil || client.Transport == nil || len(request) < 12 || len(request) > 4096 || request[2]&0x80 != 0 {
		return nil, errLANDoH
	}
	ctx, cancel := context.WithTimeout(parent, lanDoHTimeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	for i, host := range []string{lanDoHPrimary, lanDoHSecondary} {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		until := deadline
		if i == 0 {
			until = time.Now().Add(time.Until(deadline) / 2)
		}
		attempt, stop := context.WithDeadline(ctx, until)
		answer, err := lanDoHExchange(attempt, client, host, request)
		stop()
		if err == nil {
			// HTTP 200 with DNS SERVFAIL is not success. Retry once on
			// the same mandatory transport within the original deadline.
			if i == 0 && answer[3]&15 == 2 {
				continue
			}
			return answer, nil
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, errLANDoH
}

func lanDoHExchange(ctx context.Context, client *http.Client, host string, request []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+"/dns-query", bytes.NewReader(request))
	if err != nil {
		return nil, errLANDoH
	}
	req.Header.Set("Content-Type", lanDoHMediaType)
	req.Header.Set("Accept", lanDoHMediaType)
	resp, err := client.Do(req)
	if err != nil {
		return nil, errLANDoH
	}
	defer resp.Body.Close()
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != lanDoHMediaType || resp.StatusCode != http.StatusOK || resp.ContentLength > 65535 {
		return nil, errLANDoH
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil || len(body) < 12 || len(body) > 65535 || body[2]&0x80 == 0 ||
		!bytes.Equal(body[:2], request[:2]) || body[2]&0x78 != request[2]&0x78 || !bytes.Equal(body[4:6], request[4:6]) {
		return nil, errLANDoH
	}
	return body, nil
}
