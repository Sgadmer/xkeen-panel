package cardcontroller

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestExitProxyPolicyPersistenceAndSecrets(t *testing.T) {
	defaults, err := readISPSettings(map[string]interface{}{})
	if err != nil || !defaults.KillSwitch || !defaults.ServiceEnabled("claude") || defaults.AllTraffic || defaults.Configured() {
		t.Fatal("incorrect defaults")
	}
	host, user, pass := "192.0.2.17", "fixture-user", "fixture-pass"
	s, err := defaults.patched(ExitProxyPatch{Host: &host, Username: &user, Password: &pass})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(map[string]interface{}{ispKey: s})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]interface{}
	if err = yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	reopened, err := readISPSettings(parsed)
	if err != nil || !reflect.DeepEqual(reopened, s) {
		t.Fatal("private policy did not survive round trip")
	}
	public, _ := json.Marshal(s.public())
	for _, secret := range []string{user, pass, s.Generation} {
		if strings.Contains(string(public), secret) {
			t.Fatal("private value returned")
		}
	}
	other := "198.51.100.43"
	if _, err = s.patched(ExitProxyPatch{Host: &other}); err == nil {
		t.Fatal("credentials reused at another endpoint")
	}
	one, err := s.patched(ExitProxyPatch{Services: map[string]bool{"openai": false}})
	if err != nil || one.Generation != s.Generation || !s.ServiceEnabled("openai") {
		t.Fatal("card edit changed an unrelated value")
	}
	group, err := one.patched(ExitProxyPatch{ServiceScope: "except_ai"})
	if err != nil || !group.ServiceEnabled("claude") || group.ServiceEnabled("youtube") || group.ServiceEnabled("openai") {
		t.Fatal("protected group choices lost")
	}
	none, _ := group.patched(ExitProxyPatch{ServiceScope: "none"})
	all, _ := none.patched(ExitProxyPatch{ServiceScope: "all"})
	if none.ServiceEnabled("claude") || !all.ServiceEnabled("openai") {
		t.Fatal("bulk switch failed")
	}
	groupOff, _ := all.patched(ExitProxyPatch{ServiceScope: "disable_ai"})
	if groupOff.ServiceEnabled("analytics") || !groupOff.ServiceEnabled("youtube") {
		t.Fatal("protected group scope leaked")
	}
}
