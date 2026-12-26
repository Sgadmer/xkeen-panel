package cardcontroller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestUpgradePendingFollowsRenderedVersion(t *testing.T) {
	c := &Controller{stateDir: t.TempDir()}
	if c.upgradePending() {
		t.Fatal("without a version (tests, dev) nothing is forced")
	}
	c.SetPanelVersion(" v3.0.5-local.23 ")
	if !c.upgradePending() {
		t.Fatal("a version that has not rendered yet must force the first reload")
	}
	if err := c.markRendered(); err != nil {
		t.Fatal(err)
	}
	if c.upgradePending() {
		t.Fatal("after the first render the automatic reload is soft again")
	}
	c.SetPanelVersion("v3.0.5-local.24")
	if !c.upgradePending() {
		t.Fatal("the next update forces one strict reload again")
	}
}

// On the real core: right after an update the profile is rendered by the new
// version at once (here: the IPv6 refusal appears) and the version is noted.
func TestUpgradeRenderRealMihomo(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	controller := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeTCPPort(t)))
	servers := []models.Server{{Name: "first", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:9989?type=tcp"}}
	first := xkeen.ServiceTargetID(servers[0])
	base := map[string]interface{}{
		"external-controller": controller, "secret": "synthetic-upgrade", "mode": "rule",
		"rules":  []string{"DOMAIN-SUFFIX,direct.fixture,DIRECT", "MATCH,DIRECT"},
		stateKey: map[string]string{"claude": first},
	}
	raw, _ := json.Marshal(base)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0700); err != nil {
		t.Fatal(err)
	}
	c := New(path, state, xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return servers })
	c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", path).Run()
	}
	c.prepare = func(_ xkeen.Runtime, _ string, _ models.Server) (xkeen.CardProxy, error) {
		return xkeen.CardProxy{Port: 59999, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", ServerName: "test.invalid", Fingerprint: strings.Repeat("a", 64)}, nil
	}
	var journal []string
	c.SetPanelLogger(func(f string, a ...any) { journal = append(journal, fmt.Sprintf(f, a...)) })
	c.SetPanelVersion("v9.9.9-test")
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
	if err := c.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	disk, _ := os.ReadFile(path)
	if !bytes.Contains(disk, []byte(ipv6GuardGroup)) {
		t.Fatal("the first reload after an update must render the new profile")
	}
	if got, _ := os.ReadFile(filepath.Join(state, renderedVersionFile)); strings.TrimSpace(string(got)) != "v9.9.9-test" {
		t.Fatalf("rendered version not noted: %q", got)
	}
	if !strings.Contains(strings.Join(journal, "\n"), "Панель обновлена до v9.9.9-test") {
		t.Fatalf("the journal must say the rules were rebuilt: %v", journal)
	}
	if c.upgradePending() {
		t.Fatal("only the first reload is forced")
	}
}
