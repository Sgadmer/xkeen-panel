package cardcontroller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"xkeen-panel/internal/xkeen"
)

// A panel restart leaves Mihomo and detached pool workers running. Rebuild
// the drain list from their actual connections before the first prune. The
// caller holds c.mu and reads the original profile before any requested edit.
func (c *Controller) resumeActivePools(ctx context.Context, p profile) error {
	if p.switching != nil || p.isp.Vacant {
		return nil
	}
	type route struct{ id, target string }
	routes := map[string]route{}
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := object(raw)
		name := str(group["name"])
		targets := namesOf(group["proxies"])
		if str(group["type"]) != "select" || !strings.HasPrefix(name, cardPrefix) || len(targets) != 1 {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(name, cardPrefix), "bound-"), "-inherited")
		if id != defaultID && !knownCard(id) {
			continue
		}
		key := p.assigned[id]
		if key == "" && name == cardPrefix+id+"-inherited" {
			key = p.assigned[defaultID]
		}
		if p.pool(key) == nil {
			continue
		}
		hop := p.firstHop(p.routePrimary(id, targets[0]))
		if p.endpointName(key, hop) {
			routes[name] = route{id, targets[0]}
			// The current worker can itself retire on this first refresh.
			if c.poolDeps == nil {
				c.poolDeps = make(map[string][]string)
			}
			worker := strings.TrimPrefix(hop, nodePrefix+key+"-")
			if _, found := c.poolDeps[worker]; !found {
				c.poolDeps[worker] = c.resumePoolDeps(worker)
			}
		}
	}
	if len(routes) == 0 {
		return nil
	}
	chains, known := c.openChains(ctx, p.api)
	if !known {
		return errors.New("не удалось проверить открытые соединения пулов при запуске панели")
	}
	// Mihomo may publish the ISP tracker and its dialer as separate
	// connections. Only the exact generation-bound adapter can pair them.
	dialers := make(map[string]string)
	if p.isp.Configured() && p.isp.Generation != "" {
		for _, chain := range chains {
			if len(chain) != 1 {
				continue
			}
			tag, ok := strings.CutPrefix(chain[0], nodePrefix)
			pool, worker, split := strings.Cut(tag, "-")
			if ok && split && validHash(pool) && validHash(worker) && p.pool(pool) != nil {
				dialers[ispTag(ispNodePrefix, p.isp.Generation, chain[0])] = chain[0]
			}
		}
	}
	for _, chain := range chains {
		for _, card := range chain {
			want, ok := routes[card]
			if !ok {
				continue
			}
			full := chain
			for _, tag := range chain {
				if hop := dialers[tag]; hop != "" && !slices.Contains(chain, hop) {
					full = append(slices.Clone(chain), hop)
					break
				}
			}
			worker, primary, wrapper := p.resumablePoolHop(want.id, want.target, full)
			if worker == "" {
				continue
			}
			c.retire(worker, primary)
			item := c.retired[worker]
			item.until = time.Time{}
			if wrapper != "" {
				if item.wrappers == nil {
					item.wrappers = map[string]string{}
				}
				item.wrappers[wrapper] = primary
			}
			c.retired[worker] = item
		}
	}
	for worker, item := range c.retired {
		item.deps = c.poolDeps[worker]
		if item.deps == nil {
			item.deps = c.resumePoolDeps(worker)
		}
		c.retired[worker] = item
	}
	return nil
}

// Require the same card, logical pool, exit generation and fallback policy.
// A dialer tag alone cannot prove that the old connection used the proxy.
func (p profile) resumablePoolHop(id, want string, chain []string) (worker, primary, wrapper string) {
	if p.switching != nil || p.isp.Vacant {
		return "", "", ""
	}
	key := p.assigned[id]
	card := cardPrefix + id
	if key == "" {
		key = p.assigned[defaultID]
		card += "-inherited"
	} else if slices.Contains(chain, dedicatedGroup(id)) {
		card = dedicatedGroup(id)
	}
	if p.pool(key) == nil || !slices.Contains(chain, card) {
		return "", "", ""
	}
	current := p.routePrimary(id, want)
	hop := p.firstHop(current)
	if !p.endpointName(key, hop) {
		return "", "", ""
	}
	var previous string
	for _, tag := range chain {
		if strings.HasPrefix(tag, nodePrefix+key+"-") {
			previous = tag
			break
		}
	}
	worker = replacedWorker(key, key, previous, hop, true)
	if worker == "" {
		return "", "", ""
	}
	allowed := []string{card, previous}
	primary = previous
	if p.ispCovers(id) {
		if p.isp.Generation == "" || current != ispTag(ispNodePrefix, p.isp.Generation, hop) {
			return "", "", ""
		}
		primary = ispTag(ispNodePrefix, p.isp.Generation, previous)
		allowed = append(allowed, primary)
		if want != current {
			wrapper = ispTag(ispFallbackPrefix, primary, previous)
		}
	} else {
		if current != hop {
			return "", "", ""
		}
		if want != current {
			wrapper = failoverName(id, previous)
		}
	}
	if wrapper != "" {
		allowed = append(allowed, wrapper)
	}
	if len(allowed) != len(chain) {
		return "", "", ""
	}
	for _, tag := range allowed {
		if !slices.Contains(chain, tag) {
			return "", "", ""
		}
	}
	return worker, primary, wrapper
}

func (c *Controller) resumedPoolFlow(p profile, id, want string, chain []string) bool {
	if c.pending[id] || len(c.retired) == 0 {
		return false
	}
	worker, primary, _ := p.resumablePoolHop(id, want, chain)
	if worker != "" {
		return c.retired[worker].endpoints[primary]
	}
	if !p.ispCovers(id) {
		return false
	}
	key := p.assigned[id]
	if key == "" {
		key = p.assigned[defaultID]
	}
	// Reconstruct the already verified first hop when checking the ISP
	// tracker on the first policy reconciliation. Never trust its card alone.
	for prev, item := range c.retired {
		hop := nodePrefix + key + "-" + prev
		tag := ispTag(ispNodePrefix, p.isp.Generation, hop)
		if !item.endpoints[tag] || !slices.Contains(chain, tag) {
			continue
		}
		verified, _, _ := p.resumablePoolHop(id, want, append(slices.Clone(chain), hop))
		if verified == prev {
			return true
		}
	}
	return false
}

// Dependencies of older generations need not be present in the new
// catalogue. Read only local member tags from the generated worker files.
func (c *Controller) resumePoolDeps(worker string) []string {
	if !filepath.IsAbs(c.rt.XrayConfDir) || !validHash(worker) {
		return nil
	}
	base := filepath.Join(filepath.Dir(c.rt.XrayConfDir), "xkeen-panel-cards", "xkeen-panel-service-workers")
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil
	}
	defer dir.Close()
	versions, _ := fs.ReadDir(dir.FS(), worker)
	var deps []string
	for _, v := range versions {
		if !v.IsDir() || !validHash(v.Name()) {
			continue
		}
		f, err := dir.Open(filepath.Join(worker, v.Name(), "config.json"))
		if err != nil {
			continue
		}
		var cfg struct {
			Outbounds []struct {
				Tag, Protocol string
				Settings      struct{ Address string }
			}
		}
		err = json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(&cfg)
		f.Close()
		if err != nil {
			continue
		}
		for _, o := range cfg.Outbounds {
			if o.Protocol != "vless" || o.Settings.Address != "127.0.0.1" || !xkeen.IsProfileInternalTag(o.Tag) {
				continue
			}
			if child, ok := strings.CutPrefix(o.Tag[69:], "ob-member-"); ok && validHash(child) && !slices.Contains(deps, child) {
				deps = append(deps, child)
			}
		}
	}
	return deps
}
