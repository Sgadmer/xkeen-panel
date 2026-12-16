package cardcontroller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/xkeen"
)

func TestSavedProxyLibraryMigratesRemembersAndProtectsCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	policy, err := readISPSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	host, user, pw := "192.0.2.3", "fixture-user", "fixture-password"
	policy, err = policy.patched(ExitProxyPatch{Host: &host, Username: &user, Password: &pw})
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"mode": "rule", "external-controller": "127.0.0.1:19111", "secret": "fixture-controller-secret", ispKey: policy}
	baseline, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, baseline, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{}, nil)
	before, err := c.ExitProxyCards()
	if err != nil || before.ActiveID != policy.Generation || len(before.Cards) != 1 || !before.Cards[0].Active || !before.Cards[0].HasPassword || before.Cards[0].Username != user {
		t.Fatal("legacy card not available", err)
	}
	if _, err := os.Stat(filepath.Join(dir, exitCardsFilename)); !os.IsNotExist(err) {
		t.Fatal("list wrote state")
	}
	second := ExitProxyEndpoint{Protocol: "http", Host: "198.51.100.3", Port: 8080, Username: "fixture-second-user", Password: "fixture-second-password"}
	added, err := c.AddExitProxyCard(second)
	if err != nil || added.Active || added.ID == "" || added.ID == policy.Generation {
		t.Fatal("add activated or failed", err)
	}
	retry, err := c.AddExitProxyCard(second)
	if err != nil || added.ID != retry.ID {
		t.Fatal("duplicate on retry", err)
	}
	c = New(path, dir, xkeen.Runtime{}, nil)
	after, err := c.ExitProxyCards()
	if err != nil || after.ActiveID != before.ActiveID || len(after.Cards) != 2 {
		t.Fatal("library lost after reopen", err)
	}
	visible, err := json.Marshal(after)
	if err != nil || strings.Contains(string(visible), pw) || strings.Contains(string(visible), second.Password) {
		t.Fatal("secret in cards response")
	}
	for id, want := range map[string]string{added.ID: second.Password, policy.Generation: pw} {
		got, err := c.ExitProxyCardPassword(id)
		if err != nil || got != want {
			t.Fatal("explicit reveal failed")
		}
	}
	if _, err := c.ExitProxyCardPassword("../config.yaml"); err == nil {
		t.Fatal("unexpected lookup")
	}
	disk, err := os.ReadFile(path)
	if err != nil || string(disk) != string(baseline) {
		t.Fatal("list, add or reveal changed routes")
	}
	mode, err := os.Stat(filepath.Join(dir, exitCardsFilename))
	if err != nil || runtime.GOOS != "windows" && mode.Mode().Perm()&0077 != 0 {
		t.Fatal("private file is accessible to other users", err)
	}
	if err := os.WriteFile(filepath.Join(dir, exitCardsFilename), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddExitProxyCard(second); err == nil {
		t.Fatal("silently replaced damaged private library")
	}
}

func TestSavedProxyScopeChoices(t *testing.T) {
	before := ISPSettings{DefaultServices: false, Services: map[string]bool{"claude": true}, KillSwitch: true, Host: "192.0.2.3"}
	card := savedExitCard{ID: "new-card-id", Endpoint: ExitProxyEndpoint{Protocol: "socks5", Host: "198.51.100.2", Port: 10000}}
	for _, scope := range []string{"keep", "all", "services"} {
		after, err := scopedISP(before, &card, scope)
		if err != nil || after.AllTraffic != (scope == "all") || !after.KillSwitch || after.Host != card.Endpoint.Host {
			t.Fatal("scope", scope)
		}
		if scope == "services" {
			if !after.DefaultServices || len(after.Services) > 0 {
				t.Fatal("services not enabled by bulk action")
			}
		} else if !reflect.DeepEqual(after.Services, before.Services) || after.DefaultServices {
			t.Fatal("individual choices lost")
		}
	}
	before.Host = ""
	first, err := scopedISP(before, &card, "keep")
	if err != nil || !first.IndividualModes || !first.AllTraffic || first.mode("youtube") != exitAuto {
		t.Fatal("first selected card must use the common setting")
	}
	if _, err := scopedISP(before, &card, ""); err == nil {
		t.Fatal("ambiguous scope")
	}
}
