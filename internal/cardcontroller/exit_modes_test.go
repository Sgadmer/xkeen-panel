package cardcontroller

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestExitModeMigrationAndPrecedence(t *testing.T) {
	old := ISPSettings{Host: "192.0.2.14", Generation: strings.Repeat("1", 32), Protocol: "socks5", Port: 8080, AllTraffic: true, KillSwitch: true, DefaultServices: true, Services: map[string]bool{"telegram": false}}
	visible := old.public()
	if visible.ServiceModes["telegram"] != exitAuto || !visible.Services["telegram"] || visible.ServiceModes["youtube"] != exitProxy {
		t.Fatalf("legacy choices changed: %v", visible.ServiceModes)
	}
	enabled := false
	updated, err := old.patched(ExitProxyPatch{AllTraffic: &enabled})
	if err != nil || updated.usesProxy("telegram") || !updated.usesProxy("youtube") || updated.usesProxy(defaultID) {
		t.Fatal("general switch overwrote a service", err)
	}
	overrides := map[string]string{"telegram": exitVPN, "youtube": exitAuto, "discord": exitProxy}
	updated, err = updated.patched(ExitProxyPatch{ServiceModes: overrides})
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false, true} {
		updated, err = updated.patched(ExitProxyPatch{AllTraffic: &on})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := yaml.Marshal(map[string]any{ispKey: updated})
		if err != nil {
			t.Fatal(err)
		}
		var reopened map[string]any
		if err = yaml.Unmarshal(raw, &reopened); err != nil {
			t.Fatal(err)
		}
		updated, err = readISPSettings(reopened)
		if err != nil || updated.usesProxy("telegram") || !updated.usesProxy("discord") || updated.usesProxy("youtube") != on || updated.usesProxy(defaultID) != on || updated.usesProxy("native") != on {
			t.Fatalf("bad route after switch to %t: %v", on, err)
		}
		for id, mode := range overrides {
			if updated.mode(id) != mode {
				t.Errorf("%s lost %s", id, mode)
			}
		}
	}
	p := profile{isp: updated}
	p.switching = holdPreviousScope(p, updated)
	if p.ispCovers("telegram") || !p.ispCovers("discord") || !p.ispCovers(defaultID) {
		t.Fatal("pending switch interrupted a VPN-only service")
	}
	if _, err = updated.patched(ExitProxyPatch{ServiceModes: map[string]string{"youtube": "bad"}}); err == nil {
		t.Fatal("invalid mode accepted")
	}
	if _, err = updated.patched(ExitProxyPatch{ServiceModes: map[string]string{"missing-card": exitProxy}}); err == nil {
		t.Fatal("unknown service accepted")
	}
}

func TestExitRemovalResumeAndRestore(t *testing.T) {
	for _, action := range []string{"wait", "vpn"} {
		t.Run(action, func(t *testing.T) {
			c, p, replacement := exitRemovalFixture(t, true)
			mockRemovalCore(t, c)
			ctx := t.Context()
			if _, err := c.SetExitProxy(ctx, ExitProxyPatch{ServiceModes: map[string]string{"telegram": exitVPN, "discord": exitAuto}}); err != nil {
				t.Fatal(err)
			}
			cards, err := c.DeleteExitProxyCardWithAction(ctx, p.isp.Generation, "active", true, false, action, "")
			if err != nil || !cards.Vacant || cards.WaitingForProxy != (action == "wait") {
				t.Fatal("wrong removal status", err)
			}
			if action == "wait" {
				if _, err = c.SetExitProxy(ctx, ExitProxyPatch{ServiceModes: map[string]string{"claude": exitVPN}}); err == nil {
					t.Fatal("edited held service without consent")
				}
				if _, err = c.SetExitProxy(ctx, ExitProxyPatch{ResumeWithoutProxy: true}); err != nil {
					t.Fatal(err)
				}
			}
			after, err := c.read()
			if err != nil {
				t.Fatal(err)
			}
			v := after.isp.public()
			if !v.Vacant || v.WaitingForProxy || !v.CanRestore || v.AllTraffic || !v.KillSwitch || v.ServiceModes["claude"] != exitVPN || v.SavedServiceModes["claude"] != exitProxy || v.ServiceModes["telegram"] != exitVPN || v.ServiceModes["discord"] != exitAuto {
				t.Fatal("incorrect service choices after agreeing to VPN-only")
			}
			if strings.Contains(string(after.raw), p.isp.Password) || !reflect.DeepEqual(after.assigned, p.assigned) {
				t.Fatal("endpoint retained or service targets changed")
			}
			if _, err = c.SetExitProxy(ctx, ExitProxyPatch{ResumeWithoutProxy: true}); err == nil {
				t.Fatal("double resume unexpectedly replaced saved modes")
			}
			if _, err = c.SetExitProxy(ctx, ExitProxyPatch{ServiceModes: map[string]string{"youtube": exitProxy}}); err == nil {
				t.Fatal("proxy selected without an endpoint")
			}
			if _, err = c.ApplyExitProxyCard(ctx, replacement.ID, "keep"); err == nil {
				t.Fatal("no explicit decision to restore settings")
			}
			c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
				return ExitProxyObservation{IP: "203.0.113.11"}, nil
			}
			scope := "restore"
			if action == "vpn" {
				scope = "fresh"
			}
			if _, err = c.ApplyExitProxyCard(ctx, replacement.ID, scope); err != nil {
				t.Fatal(err)
			}
			v, err = c.ExitProxy()
			if err != nil || v.CanRestore || !v.Configured || !v.KillSwitch || v.Vacant {
				t.Fatal("cannot resume with new proxy", err)
			}
			if scope == "restore" && (v.ServiceModes["claude"] != exitProxy || v.ServiceModes["telegram"] != exitVPN || v.ServiceModes["discord"] != exitAuto || v.AllTraffic) {
				t.Fatal("saved scope was lost")
			}
			if scope == "fresh" && (!v.AllTraffic || v.ServiceModes["claude"] != exitAuto) {
				t.Fatal("fresh activation kept old choices")
			}
		})
	}
}

func TestExitModeOnRealMihomo(t *testing.T) {
	f := newExitFlowFixture(t, true)
	c := f.controller
	change := func(mode string) {
		t.Helper()
		v, err := c.SetExitProxy(f.ctx, ExitProxyPatch{ServiceModes: map[string]string{"claude": mode}})
		if err != nil || v.ServiceModes["claude"] != mode {
			t.Fatal(mode, err)
		}
	}
	change(exitVPN)
	f.waitPeer(f.fresh, f.origin, vpnIP)
	// Start from a protected default, as in the setup wizard. The fixture's
	// original unmanaged group includes DIRECT and cannot be a proxy dialer.
	if _, err := c.SetProtectedRouting(f.ctx); err != nil {
		t.Fatal(err)
	}
	// Measure the local socket opened under the protected profile, not the
	// previous MATCH,DIRECT socket that was created before the mode change.
	f.existing.CloseIdleConnections()
	direct := f.waitPeer(f.existing, f.ordinary, "127.0.0.1")
	on := true
	if _, err := c.SetExitProxy(f.ctx, ExitProxyPatch{AllTraffic: &on}); err != nil {
		t.Fatal(err)
	}
	f.waitPeer(f.fresh, f.origin, vpnIP)
	change(exitAuto)
	f.waitPeer(f.fresh, f.origin, oldIP)
	change(exitProxy)
	on = false
	if _, err := c.SetExitProxy(f.ctx, ExitProxyPatch{AllTraffic: &on}); err != nil {
		t.Fatal(err)
	}
	f.waitPeer(f.fresh, f.origin, oldIP)
	if f.waitPeer(f.existing, f.ordinary, "127.0.0.1") != direct {
		t.Fatal("unrelated direct socket changed")
	}
}

func TestExitModesUnifiedGuard(t *testing.T) {
	c, before, _ := exitRemovalFixture(t, true)
	mockRemovalCore(t, c)
	before.doc[killSwitchKey] = map[string]any{"enabled": false, "services": map[string]any{}}
	policy, err := readKillSwitch(before.doc)
	if err != nil || !policy.Enabled {
		t.Fatal("upgrade weakened existing exit protection", err)
	}
	// Strict routing: protection can not be switched off, globally or per card.
	off := false
	if _, err = c.SetKillSwitch(t.Context(), &off, "", ""); !errors.Is(err, errProtectionAlwaysOn) {
		t.Fatal("global protection was switched off", err)
	}
	if _, err = c.SetKillSwitch(t.Context(), nil, "youtube", "off"); !errors.Is(err, errProtectionAlwaysOn) {
		t.Fatal("card protection was switched off", err)
	}
	reopened, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	policy, err = readKillSwitch(reopened.doc)
	if err != nil || !policy.Enabled || !reopened.isp.KillSwitch {
		t.Fatal("stored legacy setting weakened protection", err)
	}
	for _, id := range []string{defaultID, "youtube", "openai"} {
		if !reopened.strictExit(id, policy) || !policy.Protects(id) {
			t.Fatalf("%s lost its guard", id)
		}
	}
	v, err := c.ExitProxy()
	if err != nil || !v.KillSwitch {
		t.Fatal("exit proxy reports weakened protection", err)
	}
	on := true
	if _, err = c.SetExitProxy(t.Context(), ExitProxyPatch{KillSwitch: &on}); err == nil {
		t.Fatal("legacy patch can split unified guard")
	}
}

func TestExitRemovalExplicitPauseSurvivesGlobalToggle(t *testing.T) {
	c, p, _ := exitRemovalFixture(t, true)
	mockRemovalCore(t, c)
	cards, err := c.DeleteExitProxyCardWithAction(t.Context(), p.isp.Generation, "active", true, false, "wait", "")
	if err != nil || !cards.WaitingForProxy {
		t.Fatal("explicit pause ignored", err)
	}
	enabled := true
	if _, err = c.SetKillSwitch(t.Context(), &enabled, "", ""); err != nil {
		t.Fatal(err)
	}
	enabled = false
	if _, err = c.SetKillSwitch(t.Context(), &enabled, "", ""); !errors.Is(err, errProtectionAlwaysOn) {
		t.Fatal("protection was switched off", err)
	}
	v, err := c.ExitProxy()
	if err != nil || !v.WaitingForProxy || !v.KillSwitch {
		t.Fatal("pause follows unrelated setting", err)
	}
}

func TestExitRemovalSwapRealMihomo(t *testing.T) {
	f := newExitFlowFixture(t, true)
	c := f.controller
	card, err := c.AddExitProxyCard(endpointOf(f.next))
	if err != nil {
		t.Fatal(err)
	}
	c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
		return ExitProxyObservation{IP: newIP}, nil
	}
	v, err := c.DeleteExitProxyCardWithAction(f.ctx, f.old.Generation, "active", true, false, "swap", card.ID)
	if err != nil || v.ActiveID != card.ID || len(v.Cards) != 1 {
		t.Fatal("failed to replace", err)
	}
	f.waitPeer(f.existing, f.origin, newIP)
	if f.waitPeer(f.existing, f.ordinary, "127.0.0.1") != f.directSocket {
		t.Fatal("replacement closed unrelated direct connection")
	}
}

func TestExitRemovalSwapRollsBackAfterProbe(t *testing.T) {
	c, before, next := exitRemovalFixture(t, true)
	mockRemovalCore(t, c)
	c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
		return ExitProxyObservation{IP: "203.0.113.99"}, nil
	}
	validations := 0
	c.validate = func(context.Context, string) error {
		validations++
		if validations == 2 {
			return errors.New("test validation failed after the old sockets drained")
		}
		return nil
	}
	if _, err := c.DeleteExitProxyCardWithAction(t.Context(), before.isp.Generation, "active", true, false, "swap", next.ID); err == nil || validations < 3 {
		t.Fatal("expected rollback after an unsuccessful candidate publication")
	}
	restored, err := c.read()
	if err != nil || restored.switching != nil || restored.activeExitCardID() != before.isp.Generation || !reflect.DeepEqual(restored.assigned, before.assigned) {
		t.Fatal("rollback did not restore the old selection", err)
	}
	view, err := c.ExitProxyCards()
	if err != nil || len(view.Cards) != 2 || view.ActiveID != before.isp.Generation {
		t.Fatal("library lost a card on rollback", err)
	}
}

func TestWaitingCardMayMoveToVPNOnly(t *testing.T) {
	s := ISPSettings{Vacant: true, Paused: true, KillSwitch: true, IndividualModes: true, AllTraffic: true, Services: map[string]bool{"claude": true, "github": true}}
	next, err := s.patched(ExitProxyPatch{ServiceModes: map[string]string{"github": exitVPN}, LeavePause: true})
	if err != nil || next.usesProxy("github") || !next.usesProxy("claude") || !next.usesProxy("youtube") || !next.waiting() {
		t.Fatalf("only the chosen card may leave the pause: %+v %v", next, err)
	}
	for _, modes := range []map[string]string{{"github": exitAuto}, {"github": exitProxy}, {"github": exitVPN, "claude": exitAuto}, {}} {
		if _, err := s.patched(ExitProxyPatch{ServiceModes: modes, LeavePause: true}); err == nil {
			t.Fatalf("accepted %v while waiting for a proxy", modes)
		}
	}
	working := ISPSettings{Host: "192.0.2.15", IndividualModes: true, Services: map[string]bool{"github": true}}
	if _, err := working.patched(ExitProxyPatch{ServiceModes: map[string]string{"github": exitVPN}, LeavePause: true}); err == nil {
		t.Fatal("there is no pause to leave")
	}
}

// On a running core: the chosen card leaves the pause through the VPN, the
// others stay blocked and nothing goes direct.
func TestLeavingPauseReleasesOneCardOnly(t *testing.T) {
	f := newDeviceFixture(t, func(key string) string { return key }, map[string]any{
		"vacant": true, "paused": true, "protocol": "socks5", "host": "", "port": 10000, "all_traffic": true, "kill_switch": true,
		"default_services": true, "individual_modes": true, "services": map[string]any{},
	})
	if _, err := f.c.apply(f.ctx, "", "", func(p *profile) error {
		// Cards of a current profile: Gemini's rule precedes google.com only here.
		p.doc[serviceAutoKey] = true
		p.assigned["google"], p.assigned["ai"] = p.assigned[defaultID], p.assigned[defaultID]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const pc = "127.0.0.2"
	for _, host := range []string{"www.google.com", "gemini.google.com", "other.test"} {
		if got := f.open(pc, host, 443); len(got) != 0 {
			t.Fatalf("%s left during the pause at %q", host, got)
		}
	}
	view, err := f.c.View(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range view.Services {
		if s.ID == "google" && s.BlockReason != blockChoose {
			t.Fatalf("the paused card explains itself as %q", s.BlockReason)
		}
	}
	if _, err := f.c.SetExitProxy(f.ctx, ExitProxyPatch{ServiceModes: map[string]string{"google": exitVPN}, LeavePause: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.open(pc, "www.google.com", 443); !slices.Equal(got, []string{"VPN www.google.com"}) {
		t.Fatalf("the released card came out at %q", got)
	}
	for _, host := range []string{"gemini.google.com", "accounts.google.com", "other.test"} {
		if got := f.open(pc, host, 443); len(got) != 0 {
			t.Fatalf("%s was released too: %q", host, got)
		}
	}
}
