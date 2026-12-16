package api

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestGetServersXrayTargetIDs(t *testing.T) {
	h, _, _ := transactionHandlers(t)
	servers := []models.Server{
		{ID: 0, SourceID: "a", Protocol: "vless", RawURI: transactionOldURI},
		{ID: 7, SourceID: "b", Protocol: "vless", RawURI: transactionOldURI},
		{ID: 9, SourceID: "b", Protocol: "vless", RawURI: transactionNewURI},
	}
	if err := h.subscription.RestoreData(models.SubscriptionData{CatalogVersion: 1, Servers: servers}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.HandleGetServers(w, httptest.NewRequest("GET", "/api/servers", nil))
	var result struct {
		Servers []struct {
			serverView
			ID *int `json:"id"` // Distinguish server zero from an omitted ID.
		} `json:"servers"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Servers) != len(servers) {
		t.Fatalf("unexpected Xray catalog, status %d", w.Code)
	}
	for i, got := range result.Servers {
		want := servers[i]
		if got.ID == nil || *got.ID != want.ID || got.SourceID != want.SourceID || got.TargetID == "" || got.TargetID != xkeen.ServiceTargetID(want) {
			t.Fatalf("wrong target for server %d", want.ID)
		}
		if got.RawURI != "" || len(got.RawOutbound) != 0 || len(got.RawProfile) != 0 {
			t.Fatalf("unsanitized server %d", want.ID)
		}
	}
	if result.Servers[0].TargetID != result.Servers[1].TargetID || result.Servers[0].TargetID == result.Servers[2].TargetID {
		t.Fatal("expected one shared target and one distinct target")
	}
}
