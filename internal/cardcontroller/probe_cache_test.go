package cardcontroller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedProbeAcceptsOnlyExpectedReply(t *testing.T) {
	primary := "https://one.example.com"
	var hits atomic.Int32
	var secondary atomic.Bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/proxies/worker/delay" {
			q := r.URL.Query()
			if q.Get("timeout") != "8000" || q.Get("expected") == "" {
				t.Error("missing controls")
			}
			hits.Add(1)
			time.Sleep(5 * time.Millisecond)
			json.NewEncoder(w).Encode(map[string]int{"delay": 123})
			return
		}
		if r.URL.Path != "/proxies/worker" {
			t.Error("wrong adapter")
		}
		state := func(ok bool) any {
			delay := 0
			if ok {
				delay = 123
			}
			return map[string]any{"alive": ok, "history": []any{map[string]any{"time": time.Now(), "delay": delay}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"extra": map[string]any{primary: state(false), secondControl(primary): state(secondary.Load())}})
	}))
	defer api.Close()
	f := filepath.Join(t.TempDir(), "profile")
	if err := os.WriteFile(f, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Controller{path: f}
	file, _ := os.Lstat(f)
	sample := func() string {
		return c.measured(t.Context(), coreAPI{base: api.URL, client: api.Client()}, "worker", primary, mainProbeInterval, file).state
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if sample() != "bad" {
				t.Error("HTTP error reported healthy")
			}
		})
	}
	wg.Wait()
	if hits.Load() != 2 {
		t.Fatal("duplicate work", hits.Load())
	}
	secondary.Store(true)
	c.RecheckPaths()
	if sample() != "ok" || hits.Load() != 4 {
		t.Fatal("independent check", hits.Load())
	}
	c.probeEpoch.Add(1)
	if sample() != "ok" || hits.Load() != 6 {
		t.Fatal("stale result after switch")
	}
}
func TestSTUNThroughProxyRequiresMatchingPacket(t *testing.T) {
	for n := 0; n < 512; n++ {
		raw := make([]byte, n)
		if n > 3 {
			raw[3] = byte(n % 5)
		}
		if relayAnswer(nil, raw) {
			t.Fatal(n)
		}
	}
}
