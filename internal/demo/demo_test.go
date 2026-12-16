package demo

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMihomoServiceTargetsMatchServers(t *testing.T) {
	servers, _ := demoMihomo("/api/servers")
	routes, _ := demoMihomo("/api/service-routes")
	byID := map[string]object{}
	unmatched := map[string]bool{}
	for _, target := range routes.(object)["targets"].([]object) {
		id := target["id"].(string)
		if id == "" || byID[id] != nil {
			t.Fatalf("missing or duplicate target %q", id)
		}
		byID[id] = target
		if target["kind"] == "server" {
			unmatched[id] = true
		}
	}
	for _, row := range servers.(object)["servers"].([]object) {
		id := row["target_id"].(string)
		target := byID[id]
		if !unmatched[id] || target["name"] != row["name"] || target["country"] != row["country"] {
			t.Fatalf("server %v does not match a route target", row["id"])
		}
		delete(unmatched, id)
	}
	if len(unmatched) != 0 {
		t.Fatalf("route targets with no matching server: %v", unmatched)
	}
	for _, card := range routes.(object)["services"].([]object) {
		id := card["target"].(string)
		if id != "direct" && byID[id] == nil {
			t.Fatalf("card %v has unknown target %q", card["id"], id)
		}
	}
}

func TestMihomoScopeServerIDs(t *testing.T) {
	raw, _ := demoMihomo("/api/multipools")
	rows := demoServerRows()
	seen := map[string]bool{}
	for _, scope := range raw.(object)["scopes"].([]object) {
		kind := scope["kind"].(string)
		seen[kind] = true
		ids := scope["server_ids"].([]int)
		if len(ids) != scope["member_count"] {
			t.Fatalf("bad member count for %v", scope["id"])
		}
		for _, id := range ids {
			row := rows[id]
			switch kind {
			case "all":
				if row["pool_tag"] == nil {
					t.Fatal("demo pool row missing", id)
				}
			case "source":
				if row["source_name"] != scope["name"] {
					t.Fatal("wrong source", id)
				}
			case "country":
				if row["country"] != scope["country"] {
					t.Fatal("wrong country", id)
				}
			case "custom":
				if row["source_id"] != "north" || (row["country"] != "NL" && row["country"] != "SE") {
					t.Fatal("wrong custom pool member", id)
				}
			}
		}
	}
	if len(seen) != 4 {
		t.Fatal("missing demo scope", seen)
	}
}

func TestSettingPreviewIsSyntheticAndDoesNotApply(t *testing.T) {
	h := Handler(fstest.MapFS{})
	getState := func() string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/components", nil))
		var state map[string]json.RawMessage
		if json.Unmarshal(w.Body.Bytes(), &state) != nil {
			t.Fatal("invalid demo state")
		}
		return string(state["settings"])
	}
	before := getState()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/components/preview", strings.NewReader(`{"component":"settings","setting":"ipv6","enabled":false}`)))
	var plan struct {
		Change struct {
			ID      string   `json:"setting_id"`
			Current bool     `json:"current"`
			Desired bool     `json:"desired"`
			Effects []string `json:"effects"`
		} `json:"change"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &plan) != nil || plan.Change.ID != "ipv6" || !plan.Change.Current || plan.Change.Desired || len(plan.Change.Effects) == 0 {
		t.Fatalf("missing synthetic change confirmation: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/components/apply", strings.NewReader(`{"plan_id":"synthetic-preview-ipv6"}`)))
	if w.Code != 403 || getState() != before {
		t.Fatal("demo preview or apply mutated the fixture")
	}
}

func TestDemoNeverPerformsMutationsAndContainsOnlySyntheticState(t *testing.T) {
	h := Handler(fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<head></head><body>frontend</body>")}})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/components/apply", strings.NewReader(`{"component":"xray"}`)))
	if w.Code != 403 {
		t.Fatal("demo allowed a component operation")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/settings/access", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "synthetic-demo-session") {
		t.Fatal("demo frontend unavailable")
	}
}
