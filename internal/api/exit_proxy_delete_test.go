package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"xkeen-panel/internal/auth"
	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/monitor"
	"xkeen-panel/internal/xkeen"
)

func TestExitProxyRemovalRequiresCurrentConfirmation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("mode: rule\nexternal-controller: 127.0.0.1:19111\nsecret: fixture-controller-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Handlers{watchdog: &monitor.Watchdog{}, Cards: cardcontroller.New(path, dir, xkeen.Runtime{}, nil)}
	saved, err := h.Cards.AddExitProxyCard(cardcontroller.ExitProxyEndpoint{Host: "192.0.2.111", Port: 10100, Protocol: "socks5", Username: "fixture-user", Password: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := loginUser(t)
	user := owner.userManager.GetUser()
	token, err := auth.GenerateToken(user.Username, user.JWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Use(AuthMiddleware(owner.userManager))
	h.mountExitProxy(r)
	request := func(body string, authenticated bool) *httptest.ResponseRecorder {
		t.Helper()
		resp := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/exit-proxy/cards/"+saved.ID, strings.NewReader(body))
		if authenticated {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		r.ServeHTTP(resp, req)
		if authenticated && resp.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("removal response is cacheable")
		}
		if strings.Contains(resp.Body.String(), "fixture-secret") {
			t.Fatal("removal disclosed proxy password")
		}
		return resp
	}
	const confirmed = `{"state":"saved","kill_switch":true}`
	if w := request(confirmed, false); w.Code != http.StatusUnauthorized {
		t.Fatal("anonymous delete", w.Code)
	}
	for _, body := range []string{"", `{}`, `null`, `{"state":"saved"}`, `{"state":"inactive","kill_switch":true}`, `{"state":"active","kill_switch":true}`, `{"state":"saved","kill_switch":null}`, `{"state":"saved","kill_switch":true,"extra":false}`, confirmed + `{}`} {
		if w := request(body, true); w.Code != 400 {
			t.Fatalf("invalid confirmation got %d", w.Code)
		}
	}
	for _, body := range []string{`{"state":"pending","kill_switch":true,"all_traffic":false}`, `{"state":"active","kill_switch":true,"all_traffic":false}`, `{"state":"saved","kill_switch":false}`} {
		if w := request(body, true); w.Code != 409 {
			t.Fatalf("stale confirmation got %d", w.Code)
		}
	}
	for range 2 {
		w := request(confirmed, true)
		var library cardcontroller.ExitProxyCards
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &library) != nil || library.Cards == nil || len(library.Cards) != 0 || library.ActiveID != "" || library.WaitingForProxy {
			t.Fatal("wrong library after delete", w.Code)
		}
	}
}
