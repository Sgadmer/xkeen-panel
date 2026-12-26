package xkeen

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// PoolExit is the private endpoint of the active exit proxy. It is never
// written to a probe file or included in an error.
type PoolExit struct {
	Protocol, Host, Username, Password string
	Port                               int
}

const PoolExitBatch = 2

var errPoolExit = errors.New("не удалось выполнить проверку цепочки VPN + Proxy")

// CheckPoolExitPaths copies only the exact, guarded member outbounds of the
// running pool. The shared probe gate avoids another Xray process when a
// manual check or the UDP observer is running.
func CheckPoolExitPaths(ctx context.Context, rt Runtime, id string, port int, members []string, exit PoolExit) ([]bool, error) {
	if len(members) == 0 || len(members) > PoolExitBatch || !exit.valid() {
		return nil, errPoolExit
	}
	select {
	case httpsProbeGate <- struct{}{}:
		defer func() { <-httpsProbeGate }()
	default:
		return nil, ErrPoolUDPBusy
	}
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/meminfo")
		if err != nil || !workerMemoryAvailable(data) {
			return nil, errPoolExit
		}
	}
	worker, err := cardWorkerRuntime(rt)
	if err != nil {
		return nil, errPoolExit
	}
	root, err := serviceWorkerRoot(worker)
	if err != nil {
		return nil, errPoolExit
	}
	out, err := poolUDPOutbounds(root, id, port, members)
	if err != nil {
		return nil, errPoolExit
	}
	bin, err := workerBinary(worker, root)
	if err != nil {
		return nil, errPoolExit
	}
	return measureExitBatch(ctx, bin, workerEnv(worker), out, exit, nil)
}

// Valid reports a public, literal proxy address with a supported protocol.
func (e PoolExit) Valid() bool { return e.valid() }

func (e PoolExit) valid() bool {
	ip, err := netip.ParseAddr(e.Host)
	return err == nil && ip.Zone() == "" && ip.IsGlobalUnicast() &&
		!ip.Unmap().IsPrivate() && !ip.Is4In6() && e.Port > 0 && e.Port <= 65535 &&
		(e.Protocol == "socks5" || e.Protocol == "http") &&
		(e.Username == "") == (e.Password == "")
}

// Each isolated TCP forward has a fixed proxy destination and one VPN
// outbound. Even an unexpected input cannot select a direct route.
func measureExitBatch(parent context.Context, bin string, env []string, nodes []map[string]any, exit PoolExit, verify func(context.Context, *http.Client) bool) ([]bool, error) {
	if len(nodes) == 0 || len(nodes) > PoolExitBatch {
		return nil, errPoolExit
	}
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	var reserved []net.Listener
	defer func() {
		for _, l := range reserved {
			l.Close()
		}
	}()
	var ins, rules []map[string]any
	outs := []map[string]any{{"tag": "reject", "protocol": "blackhole"}}
	addrs := make([]string, len(nodes))
	for i, n := range nodes {
		if !permittedServiceOutbound(n) {
			return nil, errPoolExit
		}
		outs = append(outs, n)
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return nil, errPoolExit
		}
		reserved = append(reserved, l)
		addr := l.Addr().(*net.TCPAddr)
		addrs[i] = addr.String()
		tag := fmt.Sprintf("exit-probe-%d", i)
		ins = append(ins, map[string]any{"listen": "127.0.0.1", "port": addr.Port, "tag": tag, "protocol": "dokodemo-door",
			"settings": map[string]any{"network": "tcp", "address": exit.Host, "port": exit.Port}})
		rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{tag}, "network": "tcp", "outboundTag": n["tag"]})
	}
	// A separate blackholed readiness socket avoids opening an extra
	// connection to the real proxy for each candidate during startup.
	ready, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errPoolExit
	}
	reserved = append(reserved, ready)
	readyAddress := ready.Addr().String()
	ins = append(ins, map[string]any{"listen": "127.0.0.1", "port": ready.Addr().(*net.TCPAddr).Port, "tag": "ready", "protocol": "dokodemo-door", "settings": map[string]any{"network": "tcp", "address": "127.0.0.1", "port": 1}})
	config, err := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "none"}, "inbounds": ins, "outbounds": outs, "routing": map[string]any{"domainStrategy": "AsIs", "rules": rules}})
	if err != nil {
		return nil, errPoolExit
	}
	cmd := exec.CommandContext(ctx, bin, "run", "-format", "json", "-config", "stdin:")
	cmd.Stdin = bytes.NewReader(config)
	cmd.Env = env
	setProbeLifetime(cmd)
	for _, l := range reserved {
		l.Close()
	}
	if err = cmd.Start(); err != nil {
		return nil, errPoolExit
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	if err = preferWorkerOOM(cmd.Process.Pid); err != nil {
		return nil, errPoolExit
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		select {
		case <-done:
			return nil, errPoolExit
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(60 * time.Millisecond):
		}
		conn, err := net.DialTimeout("tcp4", readyAddress, 150*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, errPoolExit
		}
	}
	if verify == nil {
		verify = verifyExitControls
	}
	roots, _ := x509.SystemCertPool()
	if roots == nil {
		roots = x509.NewCertPool()
	}
	if ca, err := os.ReadFile("/opt/etc/ssl/certs/ca-certificates.crt"); err == nil {
		roots.AppendCertsFromPEM(ca)
	}
	results := make([]bool, len(nodes))
	var wg sync.WaitGroup
	for i, addr := range addrs {
		wg.Go(func() {
			client, closeIdle := poolExitClient(addr, exit, roots)
			defer closeIdle()
			results[i] = verify(ctx, client)
		})
	}
	wg.Wait()
	select {
	case <-done:
		return nil, errPoolExit
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return results, nil
}

func poolExitClient(local string, exit PoolExit, roots *x509.CertPool) (*http.Client, func()) {
	proxy := &url.URL{Scheme: exit.Protocol, Host: net.JoinHostPort(exit.Host, strconv.Itoa(exit.Port))}
	if exit.Username != "" {
		proxy.User = url.UserPassword(exit.Username, exit.Password)
	}
	tr := &http.Transport{
		Proxy: http.ProxyURL(proxy), DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != proxy.Host {
				return nil, errPoolExit
			}
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, "tcp4", local)
		},
	}
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client, tr.CloseIdleConnections
}

func verifyExitControls(ctx context.Context, client *http.Client) bool {
	for _, target := range []string{"https://www.gstatic.com/generate_204", "https://cp.cloudflare.com/generate_204"} {
		attempt, cancel := context.WithTimeout(ctx, 6*time.Second)
		req, _ := http.NewRequestWithContext(attempt, http.MethodGet, target, nil)
		resp, err := client.Do(req)
		ok := err == nil && resp.StatusCode == http.StatusNoContent
		if resp != nil {
			resp.Body.Close()
		}
		cancel()
		if ok {
			return true
		}
	}
	return false
}
