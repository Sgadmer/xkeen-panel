package cardcontroller

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestExitSwitchPersistsUnionOfScopes(t *testing.T) {
	before := profile{isp: ISPSettings{Host: "192.0.2.10", Services: map[string]bool{"claude": true}}}
	next := ISPSettings{Host: "192.0.2.20", Generation: strings.Repeat("a", 32), Services: map[string]bool{"youtube": true}}
	hold := holdPreviousScope(before, next)
	raw, err := yaml.Marshal(map[string]any{exitTransitionKey: hold})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	reopened, err := readExitTransition(doc, next)
	if err != nil {
		t.Fatal(err)
	}
	p := profile{isp: next, switching: reopened}
	if !p.ispCovers("claude") || !p.ispCovers("youtube") || p.ispCovers("openai") || p.ispCovers("native") {
		t.Fatal("pending scope differs after restart")
	}
	next.Generation = strings.Repeat("b", 32)
	if _, err = readExitTransition(doc, next); err == nil {
		t.Fatal("accepted transition for another endpoint")
	}
	missing := map[string]any{"proxy-groups": []any{map[string]any{"name": ispHoldPrefix + "sample"}}}
	if _, err = readExitTransition(missing, next); err == nil {
		t.Fatal("orphaned hold bypassed")
	}
}

func TestExitSwitchRunningCore(t *testing.T) {
	bin := os.Getenv("MIHOMO_TEST_BINARY")
	if bin == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	ctx, stop := context.WithTimeout(context.Background(), 40*time.Second)
	defer stop()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	item := models.Server{Name: "fixture", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:9989?type=tcp"}
	key := xkeen.ServiceTargetID(item)
	old := ISPSettings{Host: "192.0.2.18", Port: 10000, Protocol: "socks5", Generation: strings.Repeat("1", 32), KillSwitch: true, Services: map[string]bool{"claude": true}}
	next := old
	next.Host = "192.0.2.19"
	next.Generation = strings.Repeat("2", 32)
	base := map[string]any{"mode": "rule", "external-controller": addr, "secret": "synthetic-controller", "rules": []string{"MATCH,DIRECT"}, stateKey: map[string]string{"claude": key}, ispKey: old}
	raw, err := yaml.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	proc := exec.CommandContext(ctx, bin, "-d", dir, "-f", path)
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); proc.Wait() }()
	controller := func() *Controller {
		c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return []models.Server{item} })
		c.validate = func(ctx context.Context, path string) error {
			return exec.CommandContext(ctx, bin, "-t", "-d", dir, "-f", path).Run()
		}
		c.prepare = func(xkeen.Runtime, string, models.Server) (xkeen.CardProxy, error) {
			return xkeen.CardProxy{Port: 59999, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", ServerName: "example.invalid", Fingerprint: strings.Repeat("a", 64)}, nil
		}
		return c
	}
	c := controller()
	read := func() profile {
		p, e := c.read()
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	p := read()
	for !p.api.ruleMode(ctx) {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(time.Millisecond * 25)
	}
	if _, err = c.apply(ctx, "", "", nil); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, p profile, settings ISPSettings) (ExitProxyObservation, error) {
		live, e := p.api.selectors(ctx)
		if e != nil {
			t.Fatal(e)
		}
		group := live[cardPrefix+"claude"]
		if !strings.HasPrefix(group.Now, ispHoldPrefix) || fallbackSelection(group.Now, live) != "REJECT" || p.switching == nil || p.switching.Target != settings.Generation {
			t.Fatal("probe began before verified hold")
		}
		return ExitProxyObservation{}, errExitProxyUnreachable
	}
	c.probeSwitch = check
	_, err = c.switchExitProxyLocked(ctx, read(), next)
	if !errors.Is(err, errExitProxyUnreachable) {
		t.Fatalf("strict failure: %v", err)
	}
	c = controller()
	if read().switching == nil {
		t.Fatal("restart lost pending state")
	}
	c.probeSwitch = func(ctx context.Context, p profile, settings ISPSettings) (ExitProxyObservation, error) {
		check(ctx, p, settings)
		return ExitProxyObservation{IP: "198.51.100.24"}, nil
	}
	if _, err = c.finishExitSwitch(ctx, read()); err != nil {
		t.Fatal(err)
	}
	p = read()
	live, err := p.api.selectors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := ispTag(ispNodePrefix, next.Generation, nodePrefix+key)
	if p.switching != nil || live[cardPrefix+"claude"].Now != want {
		t.Fatal("working endpoint not selected")
	}
	old.KillSwitch = false
	c.probeSwitch = check
	if _, err = c.switchExitProxyLocked(ctx, p, old); err != nil {
		t.Fatal(err)
	}
	p = read()
	live, err = p.api.selectors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reserve := live[live[cardPrefix+"claude"].Now]
	if p.switching != nil || len(reserve.All) != 2 || reserve.All[1] != nodePrefix+key || reserve.All[0] != ispTag(ispNodePrefix, old.Generation, nodePrefix+key) {
		t.Fatal("expected new proxy and its VPN-only reserve")
	}
}
