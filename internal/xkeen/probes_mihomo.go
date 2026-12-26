package xkeen

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"xkeen-panel/internal/models"
)

// The server check with Mihomo as the router's core: a temporary Mihomo of
// its own measures the servers, so the running configuration is never
// touched. The number is Mihomo's own check of the same file the pool groups
// use; the verdict is the first 32 KB of a page loaded through the server.
//
// The temporary core cannot carry anything but the check: it listens only on
// 127.0.0.1, every entrance needs its own random password and leads to its
// one server, every other connection is rejected, and it downloads nothing
// by itself (no providers, no geodata).

// ErrProbeProfile is the verdict for a provider's whole Xray profile: Mihomo
// cannot carry it, so it is not measured.
const ErrProbeProfile = "Сборный профиль Xray: ядро Mihomo его не поддерживает"

// probeMihomo is one check. mark is the policy-routing mark the temporary core
// gives its connections to the servers, so the router's interception lets
// them pass like the running core's own; 0 means probeBypassMark on Linux.
type probeMihomo struct {
	bin  string
	mark int
}

const probeBypassMark = 255

// probeCheckURL is what the core's check of a server fetches. Tests point it
// at a local server.
var probeCheckURL = defaultProbeURL

// CheckServersMihomo measures servers with a temporary Mihomo (bin is the
// Mihomo binary). options.RoutingMark is the mark of the running core.
func CheckServersMihomo(bin string, servers []models.Server, options ProbeOptions) ([]models.Server, error) {
	parent := options.Context
	if parent == nil {
		parent = context.Background()
	}
	if !filepath.IsAbs(bin) {
		return nil, fmt.Errorf("проверка требует ядро Mihomo")
	}
	select {
	case httpsProbeGate <- struct{}{}:
	case <-parent.Done():
		return nil, fmt.Errorf("проверка отменена")
	}
	defer func() { <-httpsProbeGate }()
	probe := probeMihomo{bin: bin, mark: options.RoutingMark}
	checked := append([]models.Server(nil), servers...)
	var ordinary []models.Server
	var indexes []int
	for i, server := range servers {
		if len(server.RawProfile) > 0 {
			checked[i].Latency, checked[i].ProbeKind, checked[i].LastChecked = -1, "https", time.Now()
			checked[i].CheckError, checked[i].LoadError = ErrProbeProfile, ""
			options.report(checked[i])
			continue
		}
		ordinary = append(ordinary, server)
		indexes = append(indexes, i)
	}
	chunk := probeChunk()
	for start := 0; start < len(ordinary); start += chunk {
		end := min(start+chunk, len(ordinary))
		result, err := probeIndependentNodes(Runtime{}, ordinary[start:end], nodeProbeOptions(options), probe.batch)
		if err != nil {
			return nil, err
		}
		for i, server := range result {
			checked[indexes[start+i]] = server
		}
	}
	return checked, nil
}

func probeSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func freeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

type probeEntrance struct {
	tag  string
	port int
	user string
	pass string
}

func (p probeMihomo) batch(_ Runtime, servers []models.Server, options ProbeOptions) ([]models.Server, error) {
	parent := options.Context
	if parent == nil {
		parent = context.Background()
	}
	options.Timeout = min(max(options.Timeout, probeAttempt), 20*time.Second)
	if options.Concurrency < 1 {
		options.Concurrency = 3
	}
	options.Concurrency = min(options.Concurrency, MaxProbeConcurrency)
	ctx, cancel := context.WithTimeout(parent, time.Duration(len(servers)/options.Concurrency+1)*options.Timeout*time.Duration(len(probeTargets))+20*time.Second)
	defer cancel()

	checked := append([]models.Server(nil), servers...)
	for i := range checked {
		checked[i].Latency, checked[i].ProbeKind = -1, "https"
		checked[i].CheckError, checked[i].LoadError = "", ""
		checked[i].LastChecked = time.Now()
	}
	core, err := p.config(servers)
	if err != nil {
		return nil, err
	}
	for i, e := range core.entrances {
		if e.port == 0 {
			checked[i].CheckError = "Настройки сервера не поддерживаются"
			options.report(checked[i])
		}
	}
	if core.config == nil {
		return checked, nil
	}
	config, entrances, controllerPort, secret := core.config, core.entrances, core.controller, core.secret
	running.begin()
	defer running.end() // after the core has ended and the directory is gone
	dir, err := probeDir(options.StateDir)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	data, err := yaml.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("не удалось подготовить конфигурацию проверки")
	}
	conf := filepath.Join(dir, "probe.yaml")
	if err = os.WriteFile(conf, data, 0600); err != nil {
		return nil, fmt.Errorf("не удалось сохранить конфигурацию проверки")
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "core.log"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть журнал проверки")
	}
	defer logFile.Close()
	// A name of its own keeps XKeen's pidof/killall for the router's core
	// away from the check, and the check out of the core's process list.
	bin := p.bin
	if runtime.GOOS == "linux" {
		bin = filepath.Join(dir, "xk-node-probe")
		if err := os.Symlink(p.bin, bin); err != nil {
			return nil, fmt.Errorf("не удалось подготовить проверочное ядро")
		}
	}
	validate := exec.CommandContext(ctx, bin, "-t", "-d", dir, "-f", conf)
	validate.Stdout, validate.Stderr = logFile, logFile
	if err = validate.Run(); err != nil {
		var status *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &status) || status.ExitCode() <= 0 {
			return nil, fmt.Errorf("не удалось выполнить проверочное ядро")
		}
		if options.StateDir != "" {
			if details, readErr := os.ReadFile(filepath.Join(dir, "core.log")); readErr == nil {
				_ = os.WriteFile(filepath.Join(options.StateDir, "last-probe-error.log"), details, 0600)
			}
		}
		return nil, errProbeConfig
	}
	cmd := exec.CommandContext(ctx, bin, "-d", dir, "-f", conf)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("не удалось запустить проверочное ядро")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}()
	api := probeAPI{base: "http://127.0.0.1:" + strconv.Itoa(controllerPort), secret: secret, client: &http.Client{Timeout: routerProbeTimeout + 3*time.Second}}
	if !waitProbeCore(ctx, api, entrances, done) {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("проверка отменена")
		}
		return nil, fmt.Errorf("проверочное ядро не готово; рабочее подключение сохранено")
	}

	roots, _ := x509.SystemCertPool()
	if roots == nil {
		roots = x509.NewCertPool()
	}
	if ca, e := os.ReadFile("/opt/etc/ssl/certs/ca-certificates.crt"); e == nil {
		roots.AppendCertsFromPEM(ca)
	}
	client := func(e probeEntrance) (*http.Client, func()) {
		proxy := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(e.port)), User: url.UserPassword(e.user, e.pass)}
		// No Accept-Encoding: the byte range must be the same size on the wire.
		transport := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, DisableCompression: true, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
		return &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, transport.CloseIdleConnections
	}
	finish := func(index int) {
		checked[index].LastChecked = time.Now()
		options.report(checked[index])
	}
	// The number: the core's own check of every server at once, the way a
	// pool group checks its members.
	answered := make([]bool, len(servers))
	var wg sync.WaitGroup
	for i, e := range entrances {
		if e.port == 0 {
			continue
		}
		wg.Add(1)
		go func(index int, tag string) {
			defer wg.Done()
			if ms := api.delay(ctx, tag); ms > 0 {
				checked[index].Latency, answered[index] = ms, true
			}
		}(i, e.tag)
	}
	wg.Wait()
	// The verdict: a page must load through a server that answered. A node
	// whose link freezes after the first kilobytes keeps its number but is
	// marked as not loading pages.
	semaphore := make(chan struct{}, options.Concurrency)
	for i, e := range entrances {
		if e.port == 0 {
			continue
		}
		if !answered[i] {
			checked[i].CheckError = PingNoAnswer
			finish(i)
			continue
		}
		wg.Add(1)
		go func(index int, e probeEntrance) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-semaphore }()
			defer finish(index)
			c, closeIdle := client(e)
			defer closeIdle()
			if loaded, stalled := probeDownload(ctx, c, options.Timeout); loaded <= 0 {
				checked[index].LoadError = ProbeLoadError
				if stalled {
					checked[index].LoadError = ProbeStalledError
				}
			}
		}(i, e)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("проверка отменена; рабочие настройки сохранены")
	}
	return checked, nil
}

type probeCore struct {
	config     map[string]interface{}
	entrances  []probeEntrance // port 0: the server cannot be carried
	controller int
	secret     string
}

// config builds the temporary core: one password-protected entrance on
// 127.0.0.1 per server, leading only to that server, and nothing else.
func (p probeMihomo) config(servers []models.Server) (probeCore, error) {
	core := probeCore{entrances: make([]probeEntrance, len(servers))}
	var proxies, listeners []interface{}
	for i, server := range servers {
		tag := "probe-" + strconv.Itoa(i)
		node, err := MihomoProxy(server, tag)
		if err != nil {
			continue
		}
		port, err := freeLoopbackPort()
		if err != nil {
			return core, fmt.Errorf("не удалось выделить локальный порт")
		}
		user, err1 := probeSecret()
		pass, err2 := probeSecret()
		if err1 != nil || err2 != nil {
			return core, fmt.Errorf("не удалось подготовить проверку")
		}
		core.entrances[i] = probeEntrance{tag: tag, port: port, user: user[:16], pass: pass}
		proxies = append(proxies, node)
		listeners = append(listeners, map[string]interface{}{
			"name": "probe-in-" + strconv.Itoa(i), "type": "http", "listen": "127.0.0.1", "port": port,
			"users": []interface{}{map[string]interface{}{"username": user[:16], "password": pass}},
			"proxy": tag,
		})
	}
	if len(proxies) == 0 {
		return core, nil
	}
	controller, err := freeLoopbackPort()
	if err != nil {
		return core, fmt.Errorf("не удалось выделить локальный порт")
	}
	secret, err := probeSecret()
	if err != nil {
		return core, fmt.Errorf("не удалось подготовить проверку")
	}
	core.controller, core.secret = controller, secret
	core.config = map[string]interface{}{
		"mode": "rule", "log-level": "error", "ipv6": false,
		"allow-lan": false, "bind-address": "127.0.0.1",
		"external-controller": "127.0.0.1:" + strconv.Itoa(controller), "secret": secret,
		"geo-auto-update": false, "find-process-mode": "off",
		"profile":   map[string]interface{}{"store-selected": false, "store-fake-ip": false},
		"proxies":   proxies,
		"listeners": listeners,
		"rules":     []string{"MATCH,REJECT"},
	}
	if runtime.GOOS == "linux" {
		mark := p.mark
		if mark <= 0 {
			mark = probeBypassMark
		}
		core.config["routing-mark"] = mark
	}
	return core, nil
}

// probeDir makes the private directory of one check.
func probeDir(base string) (string, error) {
	if base != "" {
		if err := os.MkdirAll(base, 0700); err != nil {
			return "", fmt.Errorf("каталог проверок недоступен")
		}
	}
	dir, err := os.MkdirTemp(base, probeDirPrefix)
	if err != nil {
		return "", fmt.Errorf("каталог проверок недоступен")
	}
	if err = os.Chmod(dir, 0700); err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("не удалось защитить каталог проверок")
	}
	return dir, nil
}

type probeAPI struct {
	base, secret string
	client       *http.Client
}

func (a probeAPI) get(ctx context.Context, path string, out interface{}) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode == http.StatusOK {
		err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(out)
	}
	return resp.StatusCode, err
}

// delay is Mihomo's check of one server: the time to the answer for
// probeCheckURL over a new connection, 5 s at most. -1 for no answer.
func (a probeAPI) delay(ctx context.Context, tag string) int {
	var result struct{ Delay int }
	path := "/proxies/" + url.PathEscape(tag) + "/delay?timeout=" + strconv.Itoa(int(routerProbeTimeout/time.Millisecond)) + "&url=" + url.QueryEscape(probeCheckURL)
	status, err := a.get(ctx, path, &result)
	if err != nil || status != http.StatusOK || result.Delay <= 0 {
		return -1
	}
	return result.Delay
}

// waitProbeCore waits until the controller answers and every entrance listens.
func waitProbeCore(ctx context.Context, api probeAPI, entrances []probeEntrance, exited <-chan error) bool {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		select {
		case <-exited:
			return false
		default:
		}
		ready := false
		if status, err := api.get(ctx, "/version", nil); err == nil && status == http.StatusOK {
			ready = true
			for _, e := range entrances {
				if e.port == 0 {
					continue
				}
				conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(e.port)), 100*time.Millisecond)
				if err != nil {
					ready = false
					break
				}
				conn.Close()
			}
		}
		if ready {
			return true
		}
		select {
		case <-ctx.Done():
		case <-time.After(80 * time.Millisecond):
		}
	}
	return false
}
