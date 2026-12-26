package cardcontroller

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// The cards panel is built with an Xray runtime for the older helpers
// (cards_panel.go); its server checks must still use Mihomo, not Xray.
func TestControllerChecksServersWithMihomo(t *testing.T) {
	bin := os.Getenv("MIHOMO_TEST_BINARY")
	if bin == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	prev := mihomoBinary
	mihomoBinary = bin
	defer func() { mihomoBinary = prev }()
	dir := t.TempDir()
	rt := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: filepath.Join(dir, "no-xray-here"), XrayConfDir: filepath.Join(dir, "configs")}
	c := New(filepath.Join(dir, "config.yaml"), dir, rt, func() []models.Server { return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Nothing listens on port 1: the server is silent.
	server := models.Server{Name: "silent", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:1?type=tcp"}
	checked, err := c.CheckServers([]models.Server{server}, xkeen.ProbeOptions{Context: ctx, StateDir: t.TempDir()})
	if err != nil {
		t.Fatal("the check did not run with Mihomo:", err)
	}
	if len(checked) != 1 || checked[0].CheckError != xkeen.PingNoAnswer || checked[0].ProbeKind != "https" {
		t.Fatalf("checked %+v", checked)
	}
}
