package cardcontroller

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestDeletingSelectedExitRealConnections(t *testing.T) {
	for _, tc := range []struct {
		name    string
		strict  bool
		pending bool
	}{
		{"strict", true, false},
		{"strict_pending", true, true},
		{"vpn_reserve", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newExitFlowFixture(t, tc.strict)
			c := f.controller
			backup, err := c.AddExitProxyCard(endpointOf(f.next))
			if err != nil {
				t.Fatal(err)
			}
			id := f.old.Generation
			state := "active"
			survivor := backup.ID
			wantAfterRecovery := newIP
			if tc.pending {
				c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
					return ExitProxyObservation{}, errExitProxyUnreachable
				}
				if _, err = c.ApplyExitProxyCard(f.ctx, backup.ID, "keep"); !errors.Is(err, errExitProxyUnreachable) {
					t.Fatalf("prepare pending: %v", err)
				}
				id, state, survivor = backup.ID, "pending", f.old.Generation
				wantAfterRecovery = oldIP
			}
			cards, err := c.DeleteExitProxyCard(f.ctx, id, state, tc.strict, f.old.AllTraffic)
			if err != nil {
				t.Fatal(err)
			}
			if cards.ActiveID != "" || cards.PendingID != "" || len(cards.Cards) != 1 || cards.Cards[0].ID != survivor || cards.Cards[0].Active {
				t.Fatal("deletion removed or implicitly selected the spare proxy")
			}
			if !cards.Vacant || cards.WaitingForProxy != tc.strict {
				t.Fatal("deletion status disagrees with the kill switch")
			}
			p := f.read(c)
			if p.isp.Configured() || p.isp.Username != "" || p.isp.Password != "" || p.isp.Generation != "" || p.switching != nil {
				t.Fatal("removed endpoint survived in profile")
			}
			if p.isp.ServiceEnabled("openai") || !p.isp.ServiceEnabled("claude") || p.isp.AllTraffic {
				t.Fatal("individual scope changed during deletion")
			}
			assertTraffic := func() {
				t.Helper()
				f.waitPeer(f.fresh, f.ordinary, "127.0.0.1")
				if tc.strict {
					for _, cl := range []*http.Client{f.existing, f.fresh} {
						if _, err := f.readPeer(cl, f.origin); err == nil {
							t.Fatal("protected origin remained reachable after deletion")
						}
					}
				} else {
					f.waitPeer(f.existing, f.origin, vpnIP)
					f.waitPeer(f.fresh, f.origin, vpnIP)
				}
			}
			assertTraffic()
			if f.waitPeer(f.existing, f.ordinary, "127.0.0.1") != f.directSocket {
				t.Fatal("deleting an ISP closed unrelated DIRECT connection")
			}
			// Read from disk in a new panel and restart the real data plane from the
			// published YAML. The spare card remains available until explicitly chosen.
			c = f.restart()
			f.restartCore()
			if err := c.Reconcile(f.ctx); err != nil {
				t.Fatal(err)
			}
			assertTraffic()
			again, err := c.ExitProxyCards()
			if err != nil || !again.Vacant || again.WaitingForProxy != tc.strict || again.ActiveID != "" || again.PendingID != "" || len(again.Cards) != 1 || again.Cards[0].ID != survivor {
				t.Fatalf("reopened library: %v", err)
			}
			if tc.strict {
				// An unhealthy replacement must not open the temporary VPN-only path.
				c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
					return ExitProxyObservation{}, errExitProxyUnreachable
				}
				if _, err = c.ApplyExitProxyCard(f.ctx, survivor, "keep"); !errors.Is(err, errExitProxyUnreachable) {
					t.Fatalf("failed replacement: %v", err)
				}
				assertTraffic()
				c.probeSwitch = func(context.Context, profile, ISPSettings) (ExitProxyObservation, error) {
					return ExitProxyObservation{IP: wantAfterRecovery}, nil
				}
				if _, err = c.ApplyExitProxyCard(f.ctx, survivor, "keep"); err != nil {
					t.Fatal(err)
				}
				after := f.waitPeer(f.fresh, f.origin, wantAfterRecovery)
				if s := f.read(c).isp; s.ServiceEnabled("openai") || !s.ServiceEnabled("claude") || s.AllTraffic {
					t.Fatal("activating a replacement discarded the previous per-card scope")
				}
				t.Logf("before=%s; blocked while deleted and after restart; replacement=%s", f.protectedSocket, after)
			} else {
				// Failing the fixture VPN must not turn an ISP vacancy into WAN.
				f.stopVPN()
				f.waitPeer(f.fresh, f.ordinary, "127.0.0.1")
				if _, err := f.readPeer(f.fresh, f.origin); err == nil {
					t.Fatal("protected traffic bypassed the failed VPN")
				}
				t.Logf("old=%s; VPN reserve=%s; failed VPN blocked; unrelated DIRECT stayed available", f.protectedSocket, vpnIP)
			}
		})
	}
}
