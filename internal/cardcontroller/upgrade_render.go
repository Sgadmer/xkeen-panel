package cardcontroller

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// After the panel is updated, the core must get the new version's rules at
// once. The automatic reload would wait for old connections to close (soft
// swap), which can take hours; the first reload after an update is strict
// instead and closes connections that still run over replaced routes. The
// version that last rendered the profile is kept next to the controller state.
const renderedVersionFile = "rendered-version"

// SetPanelVersion is called once before the background workers start.
func (c *Controller) SetPanelVersion(v string) { c.panelVersion = strings.TrimSpace(v) }

func (c *Controller) renderedVersionPath() string {
	return filepath.Join(c.stateDir, renderedVersionFile)
}

// upgradePending: this binary has not rendered the profile yet.
func (c *Controller) upgradePending() bool {
	if c.panelVersion == "" || c.stateDir == "" {
		return false
	}
	raw, err := os.ReadFile(c.renderedVersionPath())
	return err != nil || strings.TrimSpace(string(raw)) != c.panelVersion
}

func (c *Controller) markRendered() error {
	next := c.renderedVersionPath() + ".next"
	if err := os.WriteFile(next, []byte(c.panelVersion+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(next, c.renderedVersionPath())
}

// Called under c.mu.
func (c *Controller) upgradeRender(ctx context.Context) error {
	err := c.finishPoolUpdate(c.reconcile(ctx, nil))
	if err != nil {
		return err
	}
	if err := c.markRendered(); err != nil {
		c.panelLog("Не удалось записать версию, собравшую правила: %v", err)
		return nil
	}
	c.panelLog("Панель обновлена до %s: правила ядра пересобраны сразу, соединения через заменённые маршруты закрыты", c.panelVersion)
	return nil
}
