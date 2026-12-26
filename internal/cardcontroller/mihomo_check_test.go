package cardcontroller

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// The dry run before an update reports what the panel would install and
// leaves the live profile, the core's selections and the folder untouched,
// even when a real reconcile would rewrite the profile.
func TestCheckMihomoChangesNothing(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("MIHOMO_TEST_BINARY is required for a real core test")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	// An entrance the owner added stays exactly as it is.
	own := map[string]interface{}{"name": "owner-entrance", "type": "http", "listen": "127.0.0.1", "port": 0, "proxy": "AI"}
	base := map[string]interface{}{"external-controller": addr, "secret": "synthetic-controller-secret", "mode": "rule",
		"listeners":    []interface{}{own},
		"proxy-groups": []interface{}{map[string]interface{}{"type": "select", "name": "AI", "proxies": []string{"REJECT", "DIRECT"}}},
		"rules":        []string{"MATCH,DIRECT"}}
	raw, _ := json.Marshal(base)
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	proc := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); proc.Wait() }()
	first := models.Server{Name: "first", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:9989?type=tcp"}
	servers := []models.Server{first}
	c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreXray, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return servers })
	c.validate = func(ctx context.Context, p string) error {
		return exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", p).Run()
	}
	p, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	for !p.api.ruleMode(ctx) {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(20 * time.Millisecond)
	}
	id := xkeen.ServiceTargetID(first)
	if _, _, _, err = c.MainEntrance(); err == nil {
		t.Fatal("an entrance reported while the main route has no server")
	}
	if _, err = c.apply(ctx, "claude", id, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = c.apply(ctx, defaultID, id, nil); err != nil {
		t.Fatal(err)
	}
	// The update script's exit check finds the main route's live entrance.
	port, user, password, err := c.MainEntrance()
	if err != nil || user != serviceListenerUser || len(password) < 32 {
		t.Fatal("main entrance", err)
	}
	if conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 2*time.Second); err != nil {
		t.Fatal("the core does not listen on the main entrance:", err)
	} else {
		conn.Close()
	}
	// The panel's entrances vanish from the file, so a reconcile would
	// rewrite the profile now; a server the core cannot carry and a whole
	// Xray config join the catalog.
	var doc map[string]interface{}
	installed, _ := os.ReadFile(path)
	if err = yaml.Unmarshal(installed, &doc); err != nil || len(list(doc["listeners"])) == 0 {
		t.Fatal("no entrances installed", err)
	}
	var others []interface{}
	for _, l := range list(doc["listeners"]) {
		if !strings.HasPrefix(str(object(l)["name"]), serviceListenerPrefix) {
			others = append(others, l)
		}
	}
	doc["listeners"] = others
	stripped, _ := yaml.Marshal(doc)
	if err = os.WriteFile(path, stripped, 0600); err != nil {
		t.Fatal(err)
	}
	servers = []models.Server{first,
		{Name: "odd", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:1?type=kcp"},
		{Name: "mode", RawProfile: json.RawMessage(`{"outbounds":[]}`)}}
	before, _ := os.ReadFile(path)
	beforeDir, _ := os.ReadDir(dir)
	live, err := p.api.selectors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	logged := 0
	c.SetPanelLogger(func(string, ...any) { logged++ })
	report, err := c.CheckMihomo(ctx)
	if err != nil || !report.Valid {
		t.Fatalf("check failed: %v %+v", err, report)
	}
	if report.Servers != 3 || report.Profiles != 1 || report.ByType["vless"] != 1 || len(report.Unsupported) != 1 || report.OffLoopback != 0 || report.Listeners == 0 ||
		report.Foreign != 1 || report.ForeignMoved {
		t.Fatalf("report %+v", report)
	}
	if i := slices.IndexFunc(report.Cards, func(c CardCheck) bool { return c.Service == "claude" }); i < 0 || report.Cards[i].Route != "panel route" || report.Cards[i].Target != "server" {
		t.Fatalf("cards %+v", report.Cards)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("the dry run changed the live profile")
	}
	afterDir, _ := os.ReadDir(dir)
	if len(afterDir) != len(beforeDir) {
		t.Fatalf("the dry run left files: %v", afterDir)
	}
	now, err := p.api.selectors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range live {
		if now[name].Now != s.Now {
			t.Fatalf("selection %s moved from %s to %s", name, s.Now, now[name].Now)
		}
	}
	if logged != 0 {
		t.Fatal("the dry run wrote to the panel journal")
	}
	if c.dryRun != nil {
		t.Fatal("dry run mode left on")
	}
	// The real reconcile afterwards still installs the change.
	if _, err = c.apply(ctx, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if final, _ := os.ReadFile(path); bytes.Equal(final, before) {
		t.Fatal("the reconcile after the dry run did not install the change")
	}
}
