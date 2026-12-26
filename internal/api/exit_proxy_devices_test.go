package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/monitor"
	"xkeen-panel/internal/xkeen"
)

// The whole way of the owner's choice from the page's request to the
// controller: the router's own list decides who may get a proxy.
func TestDeviceProxyRequests(t *testing.T) {
	router := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := "{}"
		switch strings.TrimPrefix(r.URL.Path, "/rci/") {
		case "show/ip/policy":
			answer = `{"Policy0":{"description":"xkeen","mark":"ffffaaa"}}`
		case "show/ip/hotspot":
			answer = `{"host":[{"mac":"02:00:00:00:00:0a","name":"Phone","registered":true},{"mac":"02:00:00:00:00:0b","name":"TV","registered":true}]}`
		case "show/rc/ip/hotspot":
			answer = `{"host":[{"mac":"02:00:00:00:00:0a","policy":"Policy0"},{"mac":"02:00:00:00:00:0b","permit":true}]}`
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer router.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("mode: rule\nexternal-controller: 127.0.0.1:19111\nsecret: fixture-controller-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Handlers{config: &models.Config{DataDir: dir}, watchdog: &monitor.Watchdog{}, Cards: cardcontroller.New(path, dir, xkeen.Runtime{}, nil),
		Devices: NewDevicesHandler(xkeen.NewDetector(dir, "", "", "", "", path, filepath.Join(dir, "xkeen.json")), router.URL)}
	r := chi.NewRouter()
	h.mountExitProxy(r)
	put := func(body string) (int, string) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("PUT", "/exit-proxy/devices", strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	const card = "aabbccddeeff00112233445566778899"
	// A device in the VPN gets past every check up to the core's profile,
	// which this fixture does not have.
	for _, mac := range []string{"02:00:00:00:00:0a", "02:00:00:00:00:0A"} {
		if code, body := put(`{"changes":{"` + mac + `":"` + card + `"}}`); code != 409 || !strings.Contains(body, "включите маршруты карточек") {
			t.Fatal("a device of the VPN was refused", code, body)
		}
	}
	if code, body := put(`{"changes":{"02:00:00:00:00:0a":"` + card + `","02:00:00:00:00:0b":"` + card + `"}}`); code != 409 || !strings.Contains(body, "мимо VPN: TV.") {
		t.Fatal("a device outside the VPN was accepted", code, body)
	}
	if code, body := put(`{"changes":{"02:00:00:00:00:0c":"` + card + `"}}`); code != 502 || !strings.Contains(body, "не знает") {
		t.Fatal(code, body)
	}
	if code, body := put(`{"changes":{"02:00:00:00:00:0b":""}}`); code != 409 || strings.Contains(body, "мимо VPN") {
		t.Fatal("returning a device to the common proxy must not need the VPN", code, body)
	}
	if code, _ := put(`{"changes":{}}`); code != 409 {
		t.Fatal(code)
	}
}
