package cardcontroller

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// Why an exit proxy does not work. The panel looks only while it already
// fails. The login is tried through the VPN alone, so the proxy's password
// never leaves the tunnel. If the proxy does not answer there, the router
// opens one bare TCP connection to it and closes it at once, without a login
// or any other byte: that tells a dead proxy from one refusing VPN servers.
const (
	troubleDown    = "down"
	troubleRefuses = "refuses_vpn"
	troubleLogin   = "login"
	troubleSites   = "sites"
	troubleVPN     = "vpn"

	troubleEvery = time.Minute
	troubleHops  = 3
)

var troubleTexts = map[string]string{
	troubleDown:    "Прокси не отвечает: ни через VPN, ни при прямой проверке с роутера.",
	troubleRefuses: "Прокси работает, но не принимает подключения с IP ваших VPN-серверов.",
	troubleLogin:   "Прокси отклонил логин или пароль.",
	troubleSites:   "Прокси отвечает и принимает вход, но сайты через него не открываются.",
	troubleVPN:     "Не отвечают VPN-серверы, поэтому до прокси не добраться.",
}

type ExitTrouble struct {
	Reason string    `json:"reason"`
	Text   string    `json:"text"`
	At     time.Time `json:"checked_at"`
}

type troubleEntry struct {
	ExitTrouble
	pool    bool // found while a twin was paused; ends when it resumes
	started time.Time
	busy    bool
}

type exitTroubles struct {
	mu    sync.Mutex
	cards map[string]*troubleEntry
}

func (t *exitTroubles) get(card string) *ExitTrouble {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.cards[card]; e != nil && e.Reason != "" {
		found := e.ExitTrouble
		return &found
	}
	return nil
}

func (t *exitTroubles) clear(card string, pool bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.cards[card]; e != nil && e.pool == pool {
		delete(t.cards, card)
	}
}

// investigate looks for the reason in the background, at most once a minute
// per proxy.
func (c *Controller) investigate(ctx context.Context, card string, exit xkeen.PoolExit, hops []routeListener, pool bool) {
	if card == "" || !exit.Valid() {
		return
	}
	t := &c.troubles
	t.mu.Lock()
	if t.cards == nil {
		t.cards = map[string]*troubleEntry{}
	}
	e := t.cards[card]
	if e == nil {
		e = &troubleEntry{}
		t.cards[card] = e
	}
	e.pool = pool
	if e.busy || time.Since(e.started) < troubleEvery {
		t.mu.Unlock()
		return
	}
	e.busy, e.started = true, time.Now()
	t.mu.Unlock()
	go func() {
		reason := c.exitReason(ctx, exit, hops)
		t.mu.Lock()
		changed := reason != "" && reason != e.Reason && t.cards[card] == e
		e.busy = false
		if reason != "" {
			e.ExitTrouble = ExitTrouble{Reason: reason, Text: troubleTexts[reason], At: time.Now()}
		}
		t.mu.Unlock()
		if changed {
			c.panelLog("Выходной прокси. %s", troubleTexts[reason])
		}
	}()
}

// exitReason returns "" when the check itself was cut short.
func (c *Controller) exitReason(parent context.Context, exit xkeen.PoolExit, hops []routeListener) string {
	if len(hops) == 0 {
		return troubleVPN
	}
	host, err := netip.ParseAddr(exit.Host)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	for _, hop := range hops[:min(len(hops), troubleHops)] {
		step, stop := context.WithTimeout(ctx, 5*time.Second)
		conn, err := dialRouteTCP(step, hop, host, exit.Port)
		if err == nil {
			err = proxyLogin(conn, exit)
			conn.Close()
		}
		stop()
		switch {
		case err == nil:
			return troubleSites
		case errors.Is(err, errProxyLogin):
			return troubleLogin
		}
	}
	if ctx.Err() != nil {
		return ""
	}
	direct, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	if c.reachDirect(direct, net.JoinHostPort(exit.Host, strconv.Itoa(exit.Port))) {
		return troubleRefuses
	}
	if parent.Err() != nil {
		return ""
	}
	return troubleDown
}

func reachDirect(ctx context.Context, address string) bool {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

var (
	errProxyLogin  = errors.New("прокси отклонил вход")
	errProxySilent = errors.New("прокси не ответил")
)

// proxyLogin goes only as far as the proxy's answer about the login.
func proxyLogin(conn net.Conn, exit xkeen.PoolExit) error {
	if exit.Protocol == "http" {
		request := "CONNECT 1.1.1.1:443 HTTP/1.1\r\nHost: 1.1.1.1:443\r\n"
		if exit.Username != "" {
			request += "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(exit.Username+":"+exit.Password)) + "\r\n"
		}
		if _, err := conn.Write([]byte(request + "\r\n")); err != nil {
			return errProxySilent
		}
		response, err := http.ReadResponse(bufio.NewReader(io.LimitReader(conn, 16<<10)), &http.Request{Method: http.MethodConnect})
		if err != nil {
			return errProxySilent
		}
		response.Body.Close()
		if response.StatusCode == http.StatusProxyAuthRequired || response.StatusCode == http.StatusUnauthorized {
			return errProxyLogin
		}
		return nil
	}
	method := byte(0)
	if exit.Username != "" {
		method = 2
	}
	var reply [2]byte
	if _, err := conn.Write([]byte{5, 1, method}); err != nil {
		return errProxySilent
	}
	if _, err := io.ReadFull(conn, reply[:]); err != nil || reply[0] != 5 {
		return errProxySilent
	}
	if reply[1] != method {
		return errProxyLogin
	}
	if method == 0 {
		return nil
	}
	login := append([]byte{1, byte(len(exit.Username))}, exit.Username...)
	login = append(append(login, byte(len(exit.Password))), exit.Password...)
	if _, err := conn.Write(login); err != nil {
		return errProxySilent
	}
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return errProxySilent
	}
	if reply[1] != 0 {
		return errProxyLogin
	}
	return nil
}

// investigateTwin follows a pool twin: paused means no server got through.
func (c *Controller) investigateTwin(ctx context.Context, w poolWorker, members []string, lookup func(string) []models.Server) {
	if c.poolPinned[w.key()].member != compatBlock {
		c.troubles.clear(w.exitID, true)
		return
	}
	var alive []string
	for _, id := range members {
		if shownLatency(lookup(id)) > 0 {
			alive = append(alive, id)
		}
	}
	sortByRoute(alive, nil, lookup)
	hops, _ := c.memberRoutes(alive[:min(len(alive), troubleHops)])
	if len(alive) > 0 && len(hops) == 0 {
		return
	}
	c.investigate(ctx, w.exitID, c.exitState(w).endpoint, hops, true)
}

// investigatePath does the same for the live route with the common proxy.
func (c *Controller) investigatePath(ctx context.Context, results map[string]sample) {
	proxy, found := results["proxy"]
	if !found || proxy.state != "bad" && proxy.state != "ok" {
		return
	}
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	card := p.activeExitCardID()
	if err != nil || card == "" {
		return
	}
	if proxy.state == "ok" {
		c.troubles.clear(card, false)
		c.troubles.clear(card, true)
		return
	}
	hop, ok := results["proxy_vpn"]
	if !ok {
		hop = results["vpn"]
	}
	var hops []routeListener
	if hop.state != "bad" {
		if route, err := neutralRoute(p); err == nil {
			hops = append(hops, route)
		}
	}
	c.investigate(ctx, card, exitEndpoint(p.isp), hops, false)
}

// ---- failures of live connections

// Live connections notice a failure before the timer does. A burst of failed
// attempts to different sites asks for the ordinary check at once; only that
// check, with its two attempts, can change a server.
type liveFailures struct {
	mu     sync.Mutex
	hosts  map[string]bool
	count  int
	asked  time.Time
	window time.Time
}

const (
	liveFailureWindow = 15 * time.Second
	liveFailureCount  = 3
	liveFailureHosts  = 2
	liveFailurePause  = 30 * time.Second
)

func (f *liveFailures) note(e GuardEvent, now time.Time) bool {
	switch e.Reason {
	case "vpn_error", "proxy_error", "timeout", "connection_error", "refused":
	default:
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hosts == nil || now.Sub(f.window) > liveFailureWindow {
		f.hosts, f.count, f.window = map[string]bool{}, 0, now
	}
	f.count++
	f.hosts[e.Host] = true
	if f.count < liveFailureCount || len(f.hosts) < liveFailureHosts || now.Sub(f.asked) < liveFailurePause {
		return false
	}
	f.asked, f.hosts = now, nil
	return true
}
