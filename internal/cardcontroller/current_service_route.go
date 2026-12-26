package cardcontroller

import (
	"strings"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

type workerSelection struct {
	label       string
	pool        bool
	poolCountry string
	exit        ConnectionExit
}

// workerSnapshot names the panel's endpoints for one view: a server node
// is that server, a pool group is that pool. The core reports which member a
// pool uses, so nothing outside the core is asked.
type workerSnapshot struct {
	profile profile
	proxies map[string]map[string]interface{}
	servers func() []models.Server
	catalog map[string]ConnectionExit
}

func newWorkerSnapshot(p profile, servers func() []models.Server) *workerSnapshot {
	proxies := map[string]map[string]interface{}{}
	for _, raw := range list(p.doc["proxies"]) {
		proxy := object(raw)
		proxies[str(proxy["name"])] = proxy
	}
	return &workerSnapshot{profile: p, proxies: proxies, servers: servers}
}

func (w *workerSnapshot) lookup(id string) ConnectionExit {
	if w.catalog == nil {
		var servers []models.Server
		if w.servers != nil {
			servers = w.servers()
		}
		w.catalog = diagnosticCatalog(servers)
	}
	return w.catalog[id]
}

func (w *workerSnapshot) resolve(tag string) workerSelection {
	id, managed := strings.CutPrefix(tag, nodePrefix)
	if !managed || !validHash(id) {
		return workerSelection{}
	}
	if pool := w.profile.pool(id); pool != nil {
		return workerSelection{label: publicRouteName(pool.Name, nil), pool: true, poolCountry: countryPoolCodes[id]}
	}
	exit := w.lookup(id)
	return workerSelection{label: exit.Name, exit: exit}
}

// Follow the reported active path. A load balancer chooses per connection;
// its Now field is insufficient to identify the next connection's exit.
func (w *workerSnapshot) current(group string, live map[string]selector, providerNode func(string) selector) *xkeen.CurrentServiceRoute {
	if group == "" {
		return nil
	}
	route := &xkeen.CurrentServiceRoute{Kind: "unknown"}
	seen := map[string]bool{}
	for tag := group; tag != "" && !seen[tag]; {
		seen[tag] = true
		node, ok := live[tag]
		if !ok && tag != group {
			node = providerNode(tag)
		}
		switch strings.ToLower(node.Type) {
		case "loadbalance", "load-balance", "relay":
			route.Pool = publicRouteName(tag, nil)
			return route
		case "urltest", "url-test", "fallback":
			if label := publicRouteName(tag, nil); label != "" {
				route.Pool = label
			}
		case "selector", "select":
			if pool := w.resolve(tag); pool.pool {
				route.Pool, route.PoolCountry = pool.label, pool.poolCountry
			}
		default:
			if node.Now != "" || len(node.All) != 0 {
				return route
			}
			if hop := w.profile.firstHop(tag); hop != tag {
				tag = hop
				continue
			}
			exit := nativeConnectionExit(tag, node.Type)
			if strings.HasPrefix(tag, nodePrefix) && exit.Kind == "server" {
				worker := w.resolve(tag)
				if worker.pool || worker.exit.Kind != "server" {
					route.Pool = worker.label
					route.PoolCountry = worker.poolCountry
				}
				exit = worker.exit
			}
			switch exit.Kind {
			case "server":
				if label := publicRouteName(exit.Name, nil); label != "" {
					route.Kind, route.Name, route.Country, route.Source = "server", label, exit.Country, exit.Source
				}
			case "direct", "reject":
				route.Kind = exit.Kind
			}
			return route
		}
		tag = node.Now
	}
	return route
}
