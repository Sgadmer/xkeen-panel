package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// After an update from a version that rendered fallback groups, Mihomo keeps
// established sockets on their old chains across the hot reload. Every socket
// that crossed an old DIRECT failover or an old VPN-only ISP reserve must be
// closed on the first reconciliation, while the owner's explicit direct routes
// and sockets already on the new strict routes stay open.
func TestUpgradeClosesSocketsOfRemovedFallbackGroups(t *testing.T) {
	vpn := nodePrefix + strings.Repeat("a", 64)
	ispNode := ispTag(ispNodePrefix, strings.Repeat("f", 32), vpn)
	failover := failoverName("openai", vpn)
	reserve := ispTag(ispFallbackPrefix, ispNode, vpn)
	nativeFailover := failoverName("native", "NativeVPN")

	type flow struct {
		ID       string            `json:"id"`
		Chains   []string          `json:"chains"`
		Rule     string            `json:"rule,omitempty"`
		Metadata map[string]string `json:"metadata"`
	}
	flows := []flow{
		{"old-direct-failover", []string{"DIRECT", failover, cardPrefix + "openai"}, "", map[string]string{"host": "chatgpt.com"}},
		{"old-vpn-failover", []string{vpn, failover, cardPrefix + "openai"}, "", map[string]string{"host": "chatgpt.com"}},
		{"old-native-direct", []string{"DIRECT", nativeFailover}, "Match", map[string]string{"host": "example.test"}},
		{"old-reserve-vpn-only", []string{vpn, reserve, cardPrefix + "claude"}, "", map[string]string{"host": "claude.ai"}},
		{"old-reserve-proxy", []string{ispNode, reserve, cardPrefix + "claude"}, "", map[string]string{"host": "claude.ai"}},
		{"owner-direct-card", []string{"DIRECT", cardPrefix + "steam"}, "", map[string]string{"host": "store.steampowered.com"}},
		{"owner-direct-rule", []string{"DIRECT"}, "DomainSuffix", map[string]string{"host": "home.example"}},
		{"strict-vpn", []string{vpn, cardPrefix + "openai"}, "", map[string]string{"host": "chatgpt.com"}},
		{"strict-proxy", []string{ispNode, cardPrefix + "claude"}, "", map[string]string{"host": "claude.ai"}},
	}
	var closed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			closed = append(closed, strings.TrimPrefix(r.URL.Path, "/connections/"))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": flows})
	}))
	defer srv.Close()
	api := coreAPI{base: srv.URL, client: srv.Client()}

	// The new profile: strict one-member selectors only, no fallback groups.
	expected := map[string]string{
		cardPrefix + "openai": vpn,
		cardPrefix + "claude": ispNode,
		cardPrefix + "steam":  "DIRECT",
	}
	doc := map[string]interface{}{"rules": []string{"DOMAIN-SUFFIX,home.example,DIRECT", "MATCH,NativeVPN"}}
	if !(&Controller{}).drainObsoleteFallback(context.Background(), api, expected, doc) {
		t.Fatal("drain reported failure")
	}
	want := []string{"old-direct-failover", "old-vpn-failover", "old-native-direct", "old-reserve-vpn-only", "old-reserve-proxy"}
	if !slices.Equal(closed, want) {
		t.Fatalf("closed %v, want %v", closed, want)
	}
}
