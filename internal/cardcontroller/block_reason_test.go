package cardcontroller

import (
	"strings"
	"testing"
)

func TestBlockReasonNamesTheCause(t *testing.T) {
	key, generation := strings.Repeat("a", 64), strings.Repeat("1", 32)
	with := ISPSettings{Host: "192.0.2.15", Protocol: "socks5", Port: 1080, Generation: generation, KillSwitch: true, IndividualModes: true, Services: map[string]bool{"claude": true}}
	waiting := ISPSettings{Vacant: true, Paused: true, KillSwitch: true, IndividualModes: true, Services: map[string]bool{"claude": true}}
	for _, tc := range []struct {
		name, card string
		isp        ISPSettings
		switching  *exitTransition
		trouble    string
		rejected   bool
		want       string
	}{
		{"working", "claude", with, nil, "", false, ""},
		{"no compatible server", "claude", with, nil, "", true, blockServers},
		{"proxy down", "claude", with, nil, troubleDown, true, blockProxy},
		{"proxy down, fixed server", "claude", with, nil, troubleDown, false, blockProxy},
		{"login refused", "claude", with, nil, troubleLogin, true, blockProxy},
		{"proxy refuses the VPN", "claude", with, nil, troubleRefuses, true, blockServers},
		{"another server is refused, the card's own works", "claude", with, nil, troubleRefuses, false, ""},
		{"other servers are down, the card's own works", "claude", with, nil, troubleVPN, false, ""},
		{"VPN down before the proxy", "claude", with, nil, troubleVPN, true, blockVPN},
		{"waits for a choice", "claude", waiting, nil, "", true, blockChoose},
		{"proxy being replaced", "claude", with, &exitTransition{}, "", true, blockSwitching},
		{"VPN only card ignores the proxy", "github", with, nil, troubleDown, false, ""},
		{"VPN only card blocked", "github", with, nil, troubleDown, true, blockVPN},
		{"direct card", "steam", with, nil, troubleDown, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Controller{}
			if tc.trouble != "" {
				c.troubles.cards = map[string]*troubleEntry{generation: {ExitTrouble: ExitTrouble{Reason: tc.trouble, Text: troubleTexts[tc.trouble]}}}
			}
			p := profile{isp: tc.isp, switching: tc.switching, assigned: map[string]string{"claude": key, "github": key, "steam": directTarget}}
			got, detail := c.blockReason(p, tc.card, tc.rejected)
			if got != tc.want {
				t.Fatalf("reason %q, want %q", got, tc.want)
			}
			if tc.trouble != "" && got != "" && tc.card == "claude" && detail == "" {
				t.Fatal("the known cause is not explained")
			}
		})
	}
}
