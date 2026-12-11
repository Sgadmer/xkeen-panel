package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"xkeen-panel/internal/auth"
	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/monitor"
	"xkeen-panel/internal/xkeen"
)

// MountMihomoCards is attached to the server's authenticated group. Exercise
// the same routes here, including the old policy path without a trailing slash.
func TestExitProxyCardEndpointsSeparateCreationRevealAndApply(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("mode: rule\nexternal-controller: 127.0.0.1:19111\nsecret: fixture-controller-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Handlers{config: &models.Config{DataDir: dir}, watchdog: &monitor.Watchdog{}, Cards: cardcontroller.New(path, dir, xkeen.Runtime{}, nil)}
	r := chi.NewRouter()
	owner, _ := loginUser(t)
	user := owner.userManager.GetUser()
	token, err := auth.GenerateToken(user.Username, user.JWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	r.Use(AuthMiddleware(owner.userManager))
	h.MountMihomoCards(r, "127.0.0.1")
	call := func(method, url, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("cache headers for %s %s", method, url)
		}
		return w
	}
	if w := call("GET", "/exit-proxy", ""); w.Code != 200 {
		t.Fatal("missing previous policy endpoint", w.Code)
	}
	const input = `{"host":"198.51.100.86","port":10000,"protocol":"socks5","username":"test-user","password":"fixture-only-secret"}`
	w := call("POST", "/exit-proxy/cards", input)
	if w.Code != 200 || strings.Contains(w.Body.String(), "fixture-only-secret") {
		t.Fatal("card creation disclosed secret or failed", w.Code)
	}
	var v cardcontroller.ExitProxyCard
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.ID == "" || v.Active || !v.HasPassword {
		t.Fatal("wrong new card state", err)
	}
	list := call("GET", "/exit-proxy/cards", "")
	if list.Code != 200 || strings.Contains(list.Body.String(), "fixture-only-secret") || !strings.Contains(list.Body.String(), v.ID) {
		t.Fatal("incorrect card list")
	}
	secretPath := "/exit-proxy/cards/" + v.ID + "/password"
	anonymous := httptest.NewRecorder()
	r.ServeHTTP(anonymous, httptest.NewRequest("POST", secretPath, strings.NewReader("{}")))
	if anonymous.Code != 401 || strings.Contains(anonymous.Body.String(), "fixture-only-secret") {
		t.Fatal("anonymous reveal succeeded")
	}
	w = call("POST", secretPath, `{}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "fixture-only-secret") {
		t.Fatal("explicit reveal failed")
	}
	if w := call("GET", secretPath, ""); w.Code != 405 {
		t.Fatal("GET may not reveal passwords")
	}
	if w := call("POST", "/exit-proxy/cards/"+v.ID+"/apply", `{"scope":"wrong"}`); w.Code != 409 {
		t.Fatal("unknown scope accepted")
	}
	if w := call("POST", "/exit-proxy/cards", input+`{}`); w.Code != 400 {
		t.Fatal("trailing data accepted")
	}
}
