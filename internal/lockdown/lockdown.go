// Package lockdown installs and removes the closed policy XKP-Locked.
//
// Devices that use the VPN live in a Keenetic policy with no permitted exit.
// The firmware blackholes their traffic by itself, from the first second of
// boot, so whenever XKeen is not intercepting (stopped, restarting, /opt not
// mounted yet) nothing leaves through the provider. XKeen intercepts the
// policy as a user policy from xkeen.json, exactly like its own. The XKeen
// policy keeps its exit to the provider only because XKeen checks for it on
// start; no device stays in it. Devices outside any policy ("Напрямую") are
// not touched.
//
// Every step is ordered so that a failure in the middle blocks traffic rather
// than releasing it, and each step can be repeated or undone.
package lockdown

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"xkeen-panel/internal/keenetic"
	"xkeen-panel/internal/xkeen"
)

// Description names the closed policy, for the router and for xkeen.json.
// Keenetic and XKeen both compare it without regard to case.
const Description = keenetic.LockedDescription

// Default paths on the router.
const (
	DefaultHookPath  = "/opt/etc/ndm/netfilter.d/zz-xkp-locked-direct.sh"
	DefaultStatePath = "/opt/etc/xkeen-panel/lockdown-state.json"
	DefaultXKeenInit = "/opt/sbin/xkeen" // the dispatcher, as the panel uses it
	DefaultDNSHook   = "/opt/etc/ndm/netfilter.d/zz-xkp-lan-dns.sh"
)

// dnsHookMark finds the policy mark baked into the panel's LAN DNS hook.
var dnsHookMark = regexp.MustCompile(`(?m)^mark=\$\{3:-(0x[0-9a-fA-F]{1,8})\}$`)

//go:embed locked-direct.sh
var hookTemplate string

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// Runner runs a router command and returns its combined output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs real commands.
type ExecRunner struct{}

// Run captures the output in a temporary file, not a pipe: XKeen's proxy core
// inherits the descriptors of whoever restarts it, and with a pipe Wait would
// block for as long as the core lives (this hung the first install on a real
// router). WaitDelay is a second guard for any other leaked descriptor.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := os.CreateTemp("", "xkp-lockdown-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 5 * time.Second
	runErr := cmd.Run()
	body, _ := os.ReadFile(out.Name())
	if runErr == nil && ctx.Err() != nil {
		runErr = ctx.Err()
	}
	return string(body), runErr
}

// Router is the part of the Keenetic API the installer uses.
type Router interface {
	Policies() ([]keenetic.Policy, error)
	Hosts() ([]keenetic.Host, error)
	HotspotConfig() (keenetic.HotspotConfig, error)
	SetHostPolicy(mac, policy string) error
	SetSegmentPolicy(iface, policy string) error
	SaveConfig() error
}

// Env is everything the installer touches.
type Env struct {
	Router    Router
	Run       Runner
	XKeenJSON string
	HookPath  string
	StatePath string
	XKeenInit string
	// DNSHook is the panel's LAN DNS hook. Its mark follows the devices into
	// the closed policy; an absent hook is left absent.
	DNSHook string
	// Shell runs the hooks; the firmware itself uses /opt/bin/sh.
	Shell string
	Wait  func(time.Duration)
}

func (e Env) shell() string {
	if e.Shell != "" {
		return e.Shell
	}
	return "sh"
}

func (e Env) wait(d time.Duration) {
	if e.Wait != nil {
		e.Wait(d)
		return
	}
	time.Sleep(d)
}

// HostConf is one device as the owner configured it.
type HostConf struct {
	MAC     string `json:"mac"`
	Name    string `json:"name,omitempty"`
	Policy  string `json:"policy"`
	Conform bool   `json:"conform"`
}

// SegmentConf is a segment's default policy for devices that follow it.
type SegmentConf struct {
	Interface string `json:"interface"`
	Policy    string `json:"policy"`
}

// Inventory is a read-only picture of the router.
type Inventory struct {
	XKeen        *keenetic.Policy
	Locked       *keenetic.Policy
	Policies     []keenetic.Policy
	Hosts        []HostConf
	Segments     []SegmentConf
	UserPolicies []string
}

func isLocked(p keenetic.Policy) bool {
	return strings.EqualFold(strings.TrimSpace(p.Description), Description)
}

// Read takes the inventory. It changes nothing.
func Read(e Env) (Inventory, error) {
	var inv Inventory
	policies, err := e.Router.Policies()
	if err != nil {
		return inv, err
	}
	sort.Slice(policies, func(i, j int) bool { return policies[i].Name < policies[j].Name })
	inv.Policies = policies
	for i := range policies {
		p := policies[i]
		if x, ok := keenetic.XKeenPolicy([]keenetic.Policy{p}); ok {
			if inv.XKeen != nil {
				return inv, errors.New("на роутере несколько политик с описанием xkeen: так XKeen работает непредсказуемо, разберитесь вручную")
			}
			inv.XKeen = &x
		}
		if isLocked(p) {
			if inv.Locked != nil {
				return inv, fmt.Errorf("на роутере несколько политик %s: разберитесь вручную", Description)
			}
			inv.Locked = &p
		}
	}
	cfg, err := e.Router.HotspotConfig()
	if err != nil {
		return inv, err
	}
	names := map[string]string{}
	if hosts, err := e.Router.Hosts(); err == nil {
		for _, h := range hosts {
			if h.Name != "" {
				names[strings.ToLower(h.MAC)] = h.Name
			} else if h.Hostname != "" {
				names[strings.ToLower(h.MAC)] = h.Hostname
			}
		}
	}
	for _, h := range cfg.Host {
		p, _ := h.Policy.(string)
		inv.Hosts = append(inv.Hosts, HostConf{MAC: strings.ToLower(h.MAC), Name: names[strings.ToLower(h.MAC)], Policy: p, Conform: h.Conform})
	}
	for _, s := range cfg.Policy {
		inv.Segments = append(inv.Segments, SegmentConf{Interface: s.Interface, Policy: s.Policy})
	}
	settings, err := xkeen.ReadSettings(e.XKeenJSON)
	if err != nil {
		return inv, fmt.Errorf("не удалось прочитать xkeen.json: %w", err)
	}
	inv.UserPolicies = userPolicies(settings)
	return inv, nil
}

func userPolicies(settings map[string]interface{}) []string {
	section, _ := settings["xkeen"].(map[string]interface{})
	list, _ := section["policy"].([]interface{})
	var out []string
	for _, raw := range list {
		p, _ := raw.(map[string]interface{})
		if name, _ := p["name"].(string); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func hasUserPolicy(names []string) bool {
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(n), Description) {
			return true
		}
	}
	return false
}

// Plan says what Apply would do. It is computed from the inventory alone.
type Plan struct {
	CreateLocked  bool          `json:"create_locked"`
	AddUserPolicy bool          `json:"add_user_policy"`
	MoveHosts     []HostConf    `json:"move_hosts"`
	MoveSegments  []SegmentConf `json:"move_segments"`
	Foreign       []HostConf    `json:"foreign"`
	Blockers      []string      `json:"blockers"`
}

// Done reports that nothing is left to change on the router side.
func (p Plan) Done() bool {
	return !p.CreateLocked && !p.AddUserPolicy && len(p.MoveHosts) == 0 && len(p.MoveSegments) == 0 && len(p.Blockers) == 0
}

// MakePlan works out the changes.
func MakePlan(inv Inventory) Plan {
	var p Plan
	if inv.XKeen == nil {
		// Without its policy XKeen intercepts every device. Moving to the closed
		// policy would have to decide, for each device and segment, what was
		// meant; a wrong guess releases a device. The panel's setup creates the
		// XKeen policy with the owner's choice of devices first.
		p.Blockers = append(p.Blockers, "на роутере нет политики XKeen (описание xkeen): сейчас XKeen перехватывает все устройства. Сначала создайте её в мастере панели и выберите устройства для VPN, затем повторите установку закрытой политики")
		return p
	}
	if hasUserPolicyNamed(inv.UserPolicies, keenetic.PolicyDescription) {
		p.Blockers = append(p.Blockers, "в xkeen.json есть пользовательская политика с зарезервированным именем xkeen: XKeen такой файл не запустит")
	}
	p.CreateLocked = inv.Locked == nil
	p.AddUserPolicy = !hasUserPolicy(inv.UserPolicies)
	lockedName := ""
	if inv.Locked != nil {
		lockedName = inv.Locked.Name
	}
	for _, h := range inv.Hosts {
		switch h.Policy {
		case "", lockedName:
		case inv.XKeen.Name:
			p.MoveHosts = append(p.MoveHosts, h)
		default:
			p.Foreign = append(p.Foreign, h)
		}
	}
	for _, s := range inv.Segments {
		if s.Policy == inv.XKeen.Name {
			p.MoveSegments = append(p.MoveSegments, s)
		}
	}
	return p
}

func hasUserPolicyNamed(names []string, want string) bool {
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(n), want) {
			return true
		}
	}
	return false
}

// State remembers what was there before, for an exact rollback. It is written
// before each change, never after.
type State struct {
	Version          int               `json:"version"`
	XKeenPolicy      string            `json:"xkeen_policy"`
	LockedName       string            `json:"locked_name,omitempty"`
	CreatedLocked    bool              `json:"created_locked"`
	XKeenJSONSaved   bool              `json:"xkeen_json_saved"`
	XKeenJSONExisted bool              `json:"xkeen_json_existed"`
	XKeenJSONBefore  []byte            `json:"xkeen_json_before,omitempty"`
	HookInstalled    bool              `json:"hook_installed"`
	DNSHookSaved     bool              `json:"dns_hook_saved"`
	DNSHookBefore    []byte            `json:"dns_hook_before,omitempty"`
	Hosts            map[string]string `json:"hosts"`
	Segments         map[string]string `json:"segments"`
	Updated          string            `json:"updated"`
}

func loadState(path string) (*State, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &State{Version: 1, Hosts: map[string]string{}, Segments: map[string]string{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("повреждён файл состояния %s: %w", path, err)
	}
	if s.Version != 1 {
		return nil, fmt.Errorf("неизвестная версия файла состояния %s", path)
	}
	if s.Hosts == nil {
		s.Hosts = map[string]string{}
	}
	if s.Segments == nil {
		s.Segments = map[string]string{}
	}
	return &s, nil
}

func (s *State) save(path string) error {
	s.Updated = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, raw, 0600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Report is a readable list of results.
type Report struct {
	Lines  []string
	Failed bool
}

func (r *Report) ok(format string, a ...interface{}) {
	r.Lines = append(r.Lines, "ОК: "+fmt.Sprintf(format, a...))
}
func (r *Report) fail(format string, a ...interface{}) {
	r.Failed = true
	r.Lines = append(r.Lines, "ОШИБКА: "+fmt.Sprintf(format, a...))
}
func (r *Report) note(format string, a ...interface{}) {
	r.Lines = append(r.Lines, "• "+fmt.Sprintf(format, a...))
}

func (r Report) String() string { return strings.Join(r.Lines, "\n") }

func ndmc(ctx context.Context, run Runner, command string) (string, error) {
	out, err := run.Run(ctx, "ndmc", "-c", command)
	out = ansiEscape.ReplaceAllString(out, "") // ndmc prints terminal codes such as ESC[K
	if err != nil {
		return out, fmt.Errorf("ndmc %q: %v: %s", command, err, strings.TrimSpace(out))
	}
	// A configuration command reports refusal only in its text. Listings are
	// not inspected: a description may contain any word.
	low := strings.ToLower(out)
	if !strings.HasPrefix(command, "show ") && (strings.Contains(low, "error") || strings.Contains(low, "invalid")) {
		return out, fmt.Errorf("ndmc %q: %s", command, strings.TrimSpace(out))
	}
	return out, nil
}

// checkLocked proves the closed policy blocks: no permits, no default route,
// a firmware blackhole for its mark in both families.
func checkLocked(ctx context.Context, e Env, p keenetic.Policy) error {
	running, err := ndmc(ctx, e.Run, "show running-config")
	if err != nil {
		return err
	}
	found, permits := permitLines(running, p.Name)
	if !found {
		return fmt.Errorf("политики %s нет в конфигурации роутера", p.Name)
	}
	if len(permits) > 0 {
		return fmt.Errorf("у закрытой политики %s есть разрешённые выходы: %s", p.Name, strings.Join(permits, "; "))
	}
	return CheckBlackhole(ctx, e.Run, p.Mark, string(p.Table4), string(p.Table6))
}

func freePolicyName(policies []keenetic.Policy, running string) string {
	taken := map[string]bool{}
	for _, p := range policies {
		taken[p.Name] = true
	}
	for i := 0; ; i++ {
		name := fmt.Sprintf("Policy%d", i)
		if taken[name] {
			continue
		}
		if found, _ := permitLines(running, name); found {
			continue
		}
		return name
	}
}

// createLocked creates the empty policy and waits until the firmware gives it
// a mark and a table.
func createLocked(ctx context.Context, e Env, policies []keenetic.Policy) (keenetic.Policy, error) {
	running, err := ndmc(ctx, e.Run, "show running-config")
	if err != nil {
		return keenetic.Policy{}, err
	}
	name := freePolicyName(policies, running)
	if _, err := ndmc(ctx, e.Run, "ip policy "+name); err != nil {
		return keenetic.Policy{}, err
	}
	if _, err := ndmc(ctx, e.Run, "ip policy "+name+" description "+Description); err != nil {
		_, _ = ndmc(ctx, e.Run, "no ip policy "+name)
		return keenetic.Policy{}, err
	}
	for i := 0; i < 15; i++ {
		e.wait(time.Second)
		list, err := e.Router.Policies()
		if err != nil {
			continue
		}
		for _, p := range list {
			if p.Name == name && isLocked(p) && p.Mark != "" && p.Table4 != "" {
				return p, nil
			}
		}
	}
	_, _ = ndmc(ctx, e.Run, "no ip policy "+name)
	return keenetic.Policy{}, fmt.Errorf("роутер не выдал политике %s метку и таблицу; политика удалена", name)
}

func hookContent(mark string) string {
	return strings.Replace(hookTemplate, "mark=@MARK@", "mark="+normMark(mark), 1)
}

func ensureUserPolicy(path string) error {
	cfg, err := xkeen.ReadSettings(path)
	if err != nil {
		return err
	}
	if hasUserPolicy(userPolicies(cfg)) {
		return nil
	}
	section, ok := cfg["xkeen"].(map[string]interface{})
	if cfg["xkeen"] != nil && !ok {
		return errors.New("секция xkeen в xkeen.json не объект")
	}
	if section == nil {
		section = map[string]interface{}{}
	}
	list, ok := section["policy"].([]interface{})
	if section["policy"] != nil && !ok {
		return errors.New("xkeen.policy в xkeen.json не массив")
	}
	section["policy"] = append(list, map[string]interface{}{"name": Description})
	cfg["xkeen"] = section
	return xkeen.WriteSettings(path, cfg)
}

// Options control the steps that restart XKeen.
type Options struct {
	// RestartXKeen restarts XKeen after the devices have moved, so that it
	// starts intercepting the closed policy. Without it the moved devices stay
	// blocked until XKeen is restarted.
	RestartXKeen bool
}

// Apply installs the closed policy. It is safe to run again: every step looks
// at the router first and skips what is already in place.
func Apply(ctx context.Context, e Env, opt Options) (Report, error) {
	var rep Report
	inv, err := Read(e)
	if err != nil {
		return rep, err
	}
	plan := MakePlan(inv)
	if len(plan.Blockers) > 0 {
		return rep, errors.New(strings.Join(plan.Blockers, "; "))
	}
	st, err := loadState(e.StatePath)
	if err != nil {
		return rep, err
	}
	if st.XKeenPolicy != "" && st.XKeenPolicy != inv.XKeen.Name {
		return rep, fmt.Errorf("файл состояния относится к политике XKeen %s, а сейчас она %s: разберитесь вручную", st.XKeenPolicy, inv.XKeen.Name)
	}
	st.XKeenPolicy = inv.XKeen.Name

	// 1. The closed policy, empty, proved to block before any device moves.
	locked := inv.Locked
	if locked == nil {
		p, err := createLocked(ctx, e, inv.Policies)
		if err != nil {
			return rep, err
		}
		locked = &p
		st.CreatedLocked = true
		st.LockedName = p.Name
		if err := st.save(e.StatePath); err != nil {
			_, _ = ndmc(ctx, e.Run, "no ip policy "+p.Name)
			return rep, err
		}
		rep.ok("создана закрытая политика %s (метка 0x%s, таблица %s)", p.Name, strings.TrimPrefix(p.Mark, "0x"), p.Table4)
	} else if st.LockedName == "" {
		st.LockedName = locked.Name
	}
	if err := checkLocked(ctx, e, *locked); err != nil {
		if st.CreatedLocked && !policyInUse(inv, locked.Name) {
			_, _ = ndmc(ctx, e.Run, "no ip policy "+locked.Name)
			st.CreatedLocked, st.LockedName = false, ""
			_ = st.save(e.StatePath)
			rep.note("закрытая политика удалена, устройства не тронуты")
		}
		return rep, fmt.Errorf("закрытая политика не прошла проверку блокировки: %w", err)
	}
	rep.ok("закрытая политика %s блокирует сама: выходов нет, blackhole прошивки на месте (IPv4 и IPv6)", locked.Name)
	if err := e.Router.SaveConfig(); err != nil {
		return rep, err
	}

	// 2. XKeen learns to intercept the closed policy (takes effect on restart).
	if plan.AddUserPolicy {
		if !st.XKeenJSONSaved {
			raw, err := os.ReadFile(e.XKeenJSON)
			switch {
			case err == nil:
				st.XKeenJSONExisted, st.XKeenJSONBefore = true, raw
			case errors.Is(err, os.ErrNotExist):
				st.XKeenJSONExisted = false
			default:
				return rep, err
			}
			st.XKeenJSONSaved = true
			if err := st.save(e.StatePath); err != nil {
				return rep, err
			}
		}
		if err := ensureUserPolicy(e.XKeenJSON); err != nil {
			return rep, fmt.Errorf("xkeen.json: %w", err)
		}
		rep.ok("в xkeen.json добавлена пользовательская политика %s", Description)
	}

	// 3. Ping and local destinations of the closed policy keep the main table.
	want := hookContent(locked.Mark)
	if cur, err := os.ReadFile(e.HookPath); err != nil || string(cur) != want {
		st.HookInstalled = true
		if err := st.save(e.StatePath); err != nil {
			return rep, err
		}
		if err := writeAtomic(e.HookPath, []byte(want), 0755); err != nil {
			return rep, err
		}
		rep.ok("установлен хук %s (ping и локальные адреса — как раньше, напрямую)", filepath.Base(e.HookPath))
	}
	if out, err := e.Run.Run(ctx, e.shell(), e.HookPath, "apply"); err != nil {
		return rep, fmt.Errorf("хук закрытой политики не применился: %v: %s", err, strings.TrimSpace(out))
	}

	// 4. Devices: recorded first, then moved. In the closed policy and before
	// XKeen intercepts it they are blocked, never released.
	for _, h := range plan.MoveHosts {
		if _, seen := st.Hosts[h.MAC]; !seen {
			st.Hosts[h.MAC] = h.Policy
		}
	}
	for _, s := range plan.MoveSegments {
		if _, seen := st.Segments[s.Interface]; !seen {
			st.Segments[s.Interface] = s.Policy
		}
	}
	if err := st.save(e.StatePath); err != nil {
		return rep, err
	}
	for _, h := range plan.MoveHosts {
		if err := e.Router.SetHostPolicy(h.MAC, locked.Name); err != nil {
			return rep, fmt.Errorf("устройство %s: %w", label(h), err)
		}
		rep.ok("устройство %s: %s → %s", label(h), h.Policy, locked.Name)
	}
	for _, s := range plan.MoveSegments {
		if err := e.Router.SetSegmentPolicy(s.Interface, locked.Name); err != nil {
			return rep, fmt.Errorf("сегмент %s: %w", s.Interface, err)
		}
		rep.ok("новые устройства сегмента %s: %s → %s", s.Interface, s.Policy, locked.Name)
	}
	if err := e.Router.SaveConfig(); err != nil {
		return rep, err
	}
	for _, h := range plan.Foreign {
		rep.note("устройство %s в своей политике %s — не тронуто", label(h), h.Policy)
	}
	after, err := Read(e)
	if err != nil {
		return rep, err
	}
	if left := MakePlan(after); len(left.MoveHosts) > 0 || len(left.MoveSegments) > 0 {
		return rep, errors.New("после переноса в политике XKeen остались устройства или сегменты: проверьте вручную")
	}

	// 4b. The LAN DNS hook follows the devices to the closed policy's mark.
	if line, err := switchDNSHook(ctx, e, st, inv.XKeen.Mark, locked.Mark); err != nil {
		return rep, err
	} else if line != "" {
		rep.ok("%s", line)
	}

	// 5. Optional restart, then proof that XKeen intercepts the closed policy.
	if opt.RestartXKeen {
		if err := restartXKeen(ctx, e); err != nil {
			return rep, err
		}
		rep.ok("XKeen перезапущен")
		if !waitIntercepted(ctx, e, normMark(locked.Mark), 60*time.Second) {
			rep.note("XKeen пока не перехватывает закрытую политику")
		}
	}
	ver := Verify(ctx, e)
	rep.Lines = append(rep.Lines, ver.Lines...)
	rep.Failed = rep.Failed || ver.Failed
	return rep, nil
}

func policyInUse(inv Inventory, name string) bool {
	for _, h := range inv.Hosts {
		if h.Policy == name {
			return true
		}
	}
	for _, s := range inv.Segments {
		if s.Policy == name {
			return true
		}
	}
	return false
}

func label(h HostConf) string {
	mac := h.MAC
	if len(mac) > 5 {
		mac = "…" + mac[len(mac)-5:]
	}
	if h.Name != "" {
		return fmt.Sprintf("«%s» (%s)", h.Name, mac)
	}
	return mac
}

// restartXKeen refuses while any device or segment is in the XKeen policy:
// while XKeen restarts, its chains are gone and that policy's exit to the
// provider would be open. Devices of the closed policy are blackholed instead.
func restartXKeen(ctx context.Context, e Env) error {
	inv, err := Read(e)
	if err != nil {
		return fmt.Errorf("перед перезапуском XKeen: %w", err)
	}
	if inv.XKeen == nil {
		return errors.New("перед перезапуском XKeen: нет политики XKeen")
	}
	if p := MakePlan(inv); len(p.MoveHosts) > 0 || len(p.MoveSegments) > 0 {
		return errors.New("в политике XKeen есть устройства или сегменты: перезапуск XKeen открыл бы им выход к провайдеру — не перезапускаю")
	}
	init := e.XKeenInit
	if init == "" {
		init = DefaultXKeenInit
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if out, err := e.Run.Run(cctx, "env", "XKEEN_FOREGROUND=1", init, "-restart"); err != nil {
		return fmt.Errorf("перезапуск XKeen: %v: %s", err, lastLines(out, 5))
	}
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// waitIntercepted waits up to d for XKeen to pick up the mark.
func waitIntercepted(ctx context.Context, e Env, mark string, d time.Duration) bool {
	wait := e.Wait
	if wait == nil {
		wait = time.Sleep
	}
	for spent := time.Duration(0); ; spent += 2 * time.Second {
		if intercepted(ctx, e.Run, "nat", mark) || intercepted(ctx, e.Run, "mangle", mark) {
			return true
		}
		if spent >= d || ctx.Err() != nil {
			return false
		}
		wait(2 * time.Second)
	}
}

// intercepted reports whether XKeen's rules pick up the given mark in a table.
func intercepted(ctx context.Context, run Runner, table, mark string) bool {
	out, err := run.Run(ctx, "iptables", "-w", "-t", table, "-S", "PREROUTING")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "-m connmark --mark "+mark+" ") && strings.HasSuffix(strings.TrimSpace(line), "-j xkeen") {
			return true
		}
	}
	return false
}

// Verify checks the installed state without changing anything.
func Verify(ctx context.Context, e Env) Report {
	var rep Report
	inv, err := Read(e)
	if err != nil {
		rep.fail("не удалось прочитать роутер: %v", err)
		return rep
	}
	if inv.XKeen == nil {
		rep.fail("нет политики XKeen")
		return rep
	}
	if inv.Locked == nil {
		rep.fail("нет закрытой политики %s", Description)
		return rep
	}
	if err := checkLocked(ctx, e, *inv.Locked); err != nil {
		rep.fail("закрытая политика не блокирует: %v", err)
	} else {
		rep.ok("закрытая политика %s блокирует сама", inv.Locked.Name)
	}
	if hasUserPolicy(inv.UserPolicies) {
		rep.ok("xkeen.json: пользовательская политика %s есть", Description)
	} else {
		rep.fail("xkeen.json: нет пользовательской политики %s", Description)
	}
	if cur, err := os.ReadFile(e.HookPath); err != nil || string(cur) != hookContent(inv.Locked.Mark) {
		rep.fail("хук %s отсутствует или устарел", filepath.Base(e.HookPath))
	} else if out, err := e.Run.Run(ctx, e.shell(), e.HookPath, "check"); err != nil {
		rep.fail("правила хука не применены: %s", strings.TrimSpace(out))
	} else {
		rep.ok("хук ping и локальных адресов на месте")
	}
	plan := MakePlan(inv)
	if len(plan.MoveHosts) == 0 && len(plan.MoveSegments) == 0 {
		rep.ok("в политике XKeen нет ни устройств, ни сегментов")
	} else {
		for _, h := range plan.MoveHosts {
			rep.fail("устройство %s всё ещё в политике XKeen", label(h))
		}
		for _, s := range plan.MoveSegments {
			rep.fail("сегмент %s всё ещё даёт новым устройствам политику XKeen", s.Interface)
		}
	}
	// IPv6, first layer. The second (closed policy blackhole) is checked above;
	// with it in place a public IPv6 is a warning, not a leak.
	if exposure := IPv6Exposure(ctx, e.Run); len(exposure) == 0 {
		rep.ok("IPv6: у роутера нет выхода IPv6 в интернет и публичного префикса для устройств")
	} else {
		for _, why := range exposure {
			rep.note("ВНИМАНИЕ, IPv6: %s. Устройства из VPN всё равно закрыты политикой %s, но лучше выключить IPv6 у провайдера в настройках роутера", why, Description)
		}
	}
	mark := normMark(inv.Locked.Mark)
	nat, mangle := intercepted(ctx, e.Run, "nat", mark), intercepted(ctx, e.Run, "mangle", mark)
	switch {
	case nat || mangle:
		rep.ok("XKeen перехватывает закрытую политику (nat: %v, mangle: %v)", nat, mangle)
	default:
		rep.fail("XKeen ещё не перехватывает закрытую политику: её устройства без интернета, пока XKeen не перезапущен (утечки нет)")
	}
	return rep
}

// Rollback returns the router to the recorded state without ever releasing a
// device. With a restart, XKeen is restarted on the old xkeen.json while the
// devices are still in the closed policy (blocked during the restart), and
// only then do they return to the XKeen policy, which XKeen intercepts again.
// Without a restart, the devices return first, while the running XKeen still
// intercepts the XKeen policy. The closed policy is removed last, once nothing
// refers to it.
func Rollback(ctx context.Context, e Env, opt Options) (Report, error) {
	var rep Report
	st, err := loadState(e.StatePath)
	if err != nil {
		return rep, err
	}
	if st.XKeenPolicy == "" {
		return rep, errors.New("нет файла состояния: откатывать нечего")
	}
	inv, err := Read(e)
	if err != nil {
		return rep, err
	}
	if inv.XKeen == nil || inv.XKeen.Name != st.XKeenPolicy {
		return rep, fmt.Errorf("политика XKeen %s не найдена: откат вслепую не выполняется", st.XKeenPolicy)
	}

	restoreJSON := func() error {
		if !st.XKeenJSONSaved {
			return nil
		}
		var err error
		if st.XKeenJSONExisted {
			err = writeAtomic(e.XKeenJSON, st.XKeenJSONBefore, 0644)
		} else if err = os.Remove(e.XKeenJSON); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return fmt.Errorf("xkeen.json: %w", err)
		}
		st.XKeenJSONSaved = false
		_ = st.save(e.StatePath)
		rep.ok("xkeen.json восстановлен")
		return nil
	}
	restoreDevices := func() error {
		macs := make([]string, 0, len(st.Hosts))
		for mac := range st.Hosts {
			macs = append(macs, mac)
		}
		sort.Strings(macs)
		for _, mac := range macs {
			if err := e.Router.SetHostPolicy(mac, st.Hosts[mac]); err != nil {
				return fmt.Errorf("устройство %s: %w", mac, err)
			}
			rep.ok("устройство %s возвращено в %s", label(HostConf{MAC: mac}), st.Hosts[mac])
		}
		ifaces := make([]string, 0, len(st.Segments))
		for iface := range st.Segments {
			ifaces = append(ifaces, iface)
		}
		sort.Strings(ifaces)
		for _, iface := range ifaces {
			if err := e.Router.SetSegmentPolicy(iface, st.Segments[iface]); err != nil {
				return fmt.Errorf("сегмент %s: %w", iface, err)
			}
			rep.ok("сегмент %s возвращён в %s", iface, st.Segments[iface])
		}
		if err := e.Router.SaveConfig(); err != nil {
			return err
		}
		st.Hosts, st.Segments = map[string]string{}, map[string]string{}
		if err := st.save(e.StatePath); err != nil {
			return err
		}
		if st.DNSHookSaved && e.DNSHook != "" {
			if err := replaceDNSHook(ctx, e, st.DNSHookBefore); err != nil {
				return fmt.Errorf("DNS-хук: %w", err)
			}
			st.DNSHookSaved, st.DNSHookBefore = false, nil
			_ = st.save(e.StatePath)
			rep.ok("DNS-хук панели возвращён на метку политики XKeen")
		}
		return nil
	}

	// Devices go back only into a policy XKeen intercepts right now.
	xkMark := normMark(inv.XKeen.Mark)
	guardReturn := func() error {
		if len(st.Hosts) == 0 && len(st.Segments) == 0 {
			return nil
		}
		if !waitIntercepted(ctx, e, xkMark, 30*time.Second) {
			return errors.New("XKeen не перехватывает политику XKeen: устройства оставлены в закрытой политике (без интернета, без утечки)")
		}
		return nil
	}
	// A restart is needed only when xkeen.json was changed.
	if opt.RestartXKeen && st.XKeenJSONSaved {
		if err := restoreJSON(); err != nil {
			return rep, err
		}
		if err := restartXKeen(ctx, e); err != nil {
			return rep, err
		}
		rep.ok("XKeen перезапущен (устройства в это время в закрытой политике — заблокированы)")
		if err := guardReturn(); err != nil {
			return rep, err
		}
		if err := restoreDevices(); err != nil {
			return rep, err
		}
	} else {
		if err := guardReturn(); err != nil {
			return rep, err
		}
		if err := restoreDevices(); err != nil {
			return rep, err
		}
		if err := restoreJSON(); err != nil {
			return rep, err
		}
	}
	if st.HookInstalled {
		if _, err := os.Stat(e.HookPath); err == nil {
			_, _ = e.Run.Run(ctx, e.shell(), e.HookPath, "remove")
			if err := os.Remove(e.HookPath); err != nil {
				return rep, err
			}
		}
		st.HookInstalled = false
		_ = st.save(e.StatePath)
		rep.ok("хук закрытой политики удалён")
	}
	if st.CreatedLocked && st.LockedName != "" {
		after, err := Read(e)
		if err != nil {
			return rep, err
		}
		if policyInUse(after, st.LockedName) {
			rep.fail("закрытая политика %s ещё используется устройствами — не удалена", st.LockedName)
			return rep, nil
		}
		if _, err := ndmc(ctx, e.Run, "no ip policy "+st.LockedName); err != nil {
			return rep, err
		}
		if err := e.Router.SaveConfig(); err != nil {
			return rep, err
		}
		rep.ok("закрытая политика %s удалена", st.LockedName)
	}
	if err := os.Remove(e.StatePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return rep, err
	}
	return rep, nil
}

// switchDNSHook moves the LAN DNS hook from the XKeen policy's mark to the
// closed policy's. The old rules are removed by the old script, the new file is
// written, then applied. Meanwhile DNS of those devices goes to the router's own
// resolver, never out.
func switchDNSHook(ctx context.Context, e Env, st *State, from, to string) (string, error) {
	if e.DNSHook == "" {
		return "", nil
	}
	raw, err := os.ReadFile(e.DNSHook)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	m := dnsHookMark.FindSubmatch(raw)
	if m == nil {
		return "", fmt.Errorf("в DNS-хуке %s не найдена метка политики", e.DNSHook)
	}
	cur := normMark(string(m[1]))
	switch cur {
	case normMark(to):
		return "", nil
	case normMark(from):
	default:
		return "DNS-хук панели настроен на чужую метку " + cur + " — не тронут", nil
	}
	if !st.DNSHookSaved {
		st.DNSHookSaved, st.DNSHookBefore = true, raw
		if err := st.save(e.StatePath); err != nil {
			return "", err
		}
	}
	next := dnsHookMark.ReplaceAll(raw, []byte("mark=${3:-"+normMark(to)+"}"))
	if err := replaceDNSHook(ctx, e, next); err != nil {
		return "", fmt.Errorf("DNS-хук: %w", err)
	}
	return "DNS-хук панели переведён на метку закрытой политики " + normMark(to), nil
}

func replaceDNSHook(ctx context.Context, e Env, content []byte) error {
	if out, err := e.Run.Run(ctx, e.shell(), e.DNSHook, "remove"); err != nil {
		return fmt.Errorf("снятие старых правил: %v: %s", err, strings.TrimSpace(out))
	}
	if err := writeAtomic(e.DNSHook, content, 0755); err != nil {
		return err
	}
	if out, err := e.Run.Run(ctx, e.shell(), e.DNSHook, "apply"); err != nil {
		return fmt.Errorf("применение: %v: %s", err, strings.TrimSpace(out))
	}
	return nil
}
