package cardcontroller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const autoScopeKey = "x-xkeen-panel-auto-scope"
const autoLimitKey = "x-xkeen-panel-auto-limit"

func scopeHash(key string) string {
	sum := sha256.Sum256([]byte("xkeen-panel-scope-v1:" + key))
	return hex.EncodeToString(sum[:])
}

var allPoolID = scopeHash("all")

// Keep the identity of an assigned country pool even after its last server
// disappears. Rendering an empty pool then produces the existing REJECT guard.
var countryPoolCodes = func() map[string]string {
	result := make(map[string]string, 26*26)
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			code := string([]rune{a, b})
			result[scopeHash("country:"+code)] = code
		}
	}
	return result
}()

// Every subscription pool in use remembers its subscription here (pool id to
// subscription id), so the pool stays known while the catalogue does not list
// that subscription.
const sourcePoolsKey = "x-xkeen-panel-source-pools"

// rememberSourcePools records the subscription pools the routes point at now.
func (p *profile) rememberSourcePools() {
	kept := map[string]interface{}{}
	for _, target := range p.assigned {
		if source := p.sourcePool(target); source != "" {
			kept[target] = source
		}
	}
	if len(kept) == 0 {
		delete(p.doc, sourcePoolsKey)
	} else {
		p.doc[sourcePoolsKey] = kept
	}
}

func sourcePool(source, name string) MultiPool {
	if name == "" {
		name = "Подписка"
	}
	return MultiPool{ID: scopeHash("source:" + source), PoolSpec: PoolSpec{Name: name, SourceIDs: []string{source}, Countries: []string{}}}
}

// sourcePools lists one pool per subscription that has ordinary servers.
func sourcePools(servers []models.Server) []MultiPool {
	result := []MultiPool{}
	seen := map[string]bool{}
	for _, s := range servers {
		if len(s.RawProfile) != 0 {
			continue
		}
		source := memberKey(poolNode{server: s}).SourceID
		if !seen[source] {
			seen[source] = true
			result = append(result, sourcePool(source, s.SourceName))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// CheckSourcePoolUnused refuses to remove a subscription while its own pool
// serves a route: the pool would become empty and that traffic would stop.
func (c *Controller) CheckSourcePoolUnused(source string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return err
	}
	id := scopeHash("source:" + source)
	var users []string
	for service, target := range p.assigned {
		if target != id {
			continue
		}
		name := groupNames[service]
		if service == defaultID {
			name = "неопознанный трафик"
		}
		for _, custom := range xkeen.CustomServices() {
			if custom.ID == service {
				name = custom.Name
			}
		}
		if name == "" {
			name = service
		}
		users = append(users, name)
	}
	if len(users) == 0 {
		return nil
	}
	sort.Strings(users)
	return errors.New("пул этой подписки выбран: " + strings.Join(users, ", ") + ". Сначала выберите для них другой маршрут")
}

// sourcePool returns the subscription behind a built-in subscription pool.
func (p profile) sourcePool(id string) string {
	for _, pool := range p.sourcePools {
		if pool.ID == id {
			return pool.SourceIDs[0]
		}
	}
	return ""
}

// A pool that cards with the exit proxy use gets a twin of its own: the same
// servers (without the pool's size limit, up to compatCandidates), from which
// the panel picks only a server whose whole chain «server → exit proxy» it
// has checked. Cards without the proxy keep the pool itself, so the two never
// steer one shared choice. The twin is never chosen by the user and exists
// only while some card uses the proxy through its pool.
const (
	compatPoolName   = "Совместимые с прокси"
	compatCandidates = 32
)

var compatIDs sync.Map // base pool id → its twin's id

func compatPoolID(base string) string {
	if id, ok := compatIDs.Load(base); ok {
		return id.(string)
	}
	id := scopeHash("proxy-compatible:" + base)
	compatIDs.Store(base, id)
	return id
}

// compatBase finds the pool behind a twin's id among the pools the routes use.
func (p profile) compatBase(id string) string {
	for _, key := range p.assigned {
		if key != id && validHash(key) && compatPoolID(key) == id && p.ownPool(key) != nil {
			return key
		}
	}
	return p.deviceTwins()[id].base
}

// compatNeeded lists the pools whose twin a card with the exit proxy uses
// now. While the proxy is being switched, removed or kept as a VPN-only
// reserve the cards do not reach the proxy adapter, and no twin is made.
func (p profile) compatNeeded() map[string]bool {
	need := map[string]bool{}
	if !p.isp.Configured() || p.isp.Vacant || p.switching != nil {
		return need
	}
	ids := []string{defaultID}
	for id := range groupNames {
		ids = append(ids, id)
	}
	for _, custom := range xkeen.CustomServices() {
		ids = append(ids, custom.ID)
	}
	for _, id := range ids {
		key := p.assigned[id]
		if key == "" {
			key = p.assigned[defaultID]
		}
		if validHash(key) && p.ispCovers(id) && p.ownPool(key) != nil {
			need[key] = true
		}
	}
	return need
}

func builtinPool(id string) *MultiPool {
	if id == allPoolID {
		return &MultiPool{ID: id, PoolSpec: PoolSpec{Name: "Все локации"}}
	}
	if code, ok := countryPoolCodes[id]; ok {
		return &MultiPool{ID: id, PoolSpec: PoolSpec{Name: code, Countries: []string{code}}}
	}
	return nil
}

type AutoScope struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	Country           string `json:"country,omitempty"`
	MemberCount       int    `json:"member_count"`
	ServerIDs         []int  `json:"server_ids"`
	EligibleCount     int    `json:"eligible_count"`
	Limit             int    `json:"limit,omitempty"`
	CatalogCount      *int   `json:"catalog_count,omitempty"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// Preserve the same ranking, filters, deduplication and limit as the route.
func (pool *MultiPool) memberIDs(nodes []poolNode) []int {
	members := pool.members(nodes)
	ids := make([]int, len(members))
	for i, server := range members {
		ids[i] = server.ID
	}
	return ids
}

func (pool *MultiPool) scope(kind string, nodes []poolNode) AutoScope {
	ids := pool.memberIDs(nodes)
	return AutoScope{ID: pool.ID, Name: pool.Name, Kind: kind, ServerIDs: ids, MemberCount: len(ids), EligibleCount: pool.EligibleCount, Limit: pool.limit}
}

// ProbePoolIDs resolves one pool against the catalogue snapshot the job will
// actually measure. It never changes the active scope or starts the job.
func (c *Controller) ProbePoolIDs(id string, servers []models.Server) ([]int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return nil, err
	}
	pool := p.pool(id)
	if pool == nil {
		return nil, errors.New("пул не найден")
	}
	return pool.memberIDs(c.poolNodes(servers)), nil
}

func scopes(p profile, nodes []poolNode) []AutoScope {
	byCountry := make(map[string][]poolNode)
	for _, node := range nodes {
		code := strings.ToUpper(xkeen.ServerCountry(node.server))
		if len(code) == 2 {
			byCountry[code] = append(byCountry[code], node)
		}
	}
	keepAssigned := func(id string) {
		if code := countryPoolCodes[id]; code != "" && byCountry[code] == nil {
			byCountry[code] = nil
		}
	}
	for _, id := range p.assigned {
		keepAssigned(id)
	}
	keepAssigned(p.scopeID())
	countries := make([]string, 0, len(byCountry))
	for code := range byCountry {
		if countryPoolCodes[scopeHash("country:"+code)] == code {
			countries = append(countries, code)
		}
	}
	sort.Strings(countries)
	result := []AutoScope{p.pool(allPoolID).scope("all", nodes)}
	for _, code := range countries {
		result = append(result, countryScope(code, byCountry[code]))
	}
	for _, pool := range p.sourcePools {
		result = append(result, pool.scope("source", nodes))
	}
	for i := range p.pools {
		result = append(result, p.pools[i].scope("custom", nodes))
	}
	return result
}

func countryScope(code string, nodes []poolNode) AutoScope {
	pool := builtinPool(scopeHash("country:" + code))
	scope := pool.scope("country", nodes)
	configs := make(map[string]bool)
	unsupported := 0
	for _, node := range nodes {
		if node.id == "" {
			unsupported++
		} else {
			configs[node.id] = true
		}
	}
	count := len(configs) + unsupported
	scope.Country, scope.CatalogCount = code, &count
	if scope.MemberCount == 0 {
		switch {
		case len(configs) > 0:
			scope.UnavailableReason = "country_filter"
		case unsupported > 0:
			scope.UnavailableReason = "unsupported"
		default:
			scope.UnavailableReason = "no_servers"
		}
	}
	return scope
}

func (p profile) scopeID() string {
	if id := str(p.doc[autoScopeKey]); id != "" {
		return id
	}
	// Older panels could already use an explicitly selected custom multipool.
	if id := p.assigned[defaultID]; p.pool(id) != nil {
		return id
	}
	return allPoolID
}

func (c *Controller) PoolCatalog() ([]MultiPool, []AutoScope, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return nil, nil, err
	}
	nodes := c.poolNodes(c.catalog())
	// Computing the scopes also fills in the counts on p.pools.
	views := scopes(p, nodes)
	return p.pools, views, nil
}

func (c *Controller) SetScope(ctx context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setScope(ctx, id)
}

func validAutoLimit(n int) bool { return n >= 1 && n <= xkeen.MaxMultiPoolMembers }

func normalizeAutoLimit(n int) int {
	if n <= 0 {
		return xkeen.DefaultPoolMaxNodes
	}
	return min(n, xkeen.MaxMultiPoolMembers)
}

func (c *Controller) ChangeAutoPoolLimit(ctx context.Context, n int) error {
	if !validAutoLimit(n) {
		return errors.New("недопустимый размер пула")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return err
	}
	if p.autoLimit == n {
		return nil
	}
	previous := p.pool(allPoolID)
	p.doc[autoLimitKey], p.autoLimit = n, n
	for _, id := range p.assigned {
		if id != allPoolID {
			continue
		}
		nodes := c.poolNodes(c.catalog())
		// Both selections are prefixes of the same ranking. Equal sizes mean
		// that only the setting changed and the existing worker can stay live.
		if len(previous.members(nodes)) != len(p.pool(allPoolID).members(nodes)) {
			// Setting a required target without a service changes no assignments
			// and makes preparation of the replacement worker mandatory.
			_, err = c.apply(ctx, "", allPoolID, func(next *profile) error {
				if !bytes.Equal(next.raw, p.raw) {
					return errors.New("конфигурация изменилась параллельно")
				}
				next.doc[autoLimitKey], next.autoLimit = n, n
				return nil
			})
			return err
		}
		break
	}
	return c.savePoolMetadata(p)
}

func (c *Controller) setScope(ctx context.Context, id string) error {
	p, err := c.read()
	if err != nil {
		return err
	}
	if id == "" {
		id = p.scopeID()
	}
	pool := p.pool(id)
	if pool == nil {
		return errors.New("пул не найден")
	}
	if len(pool.members(c.poolNodes(c.catalog()))) == 0 {
		return errors.New("в выбранном пуле нет доступных узлов")
	}
	result, err := c.apply(ctx, defaultID, id, func(next *profile) error {
		next.doc[autoScopeKey] = id
		delete(next.doc, defaultSourceKey)
		delete(next.doc, replacementKey)
		return nil
	})
	if err != nil {
		return err
	}
	if !result.Active || c.pending[defaultID] {
		return errors.New("маршрут применён, завершение прежних соединений ещё не подтверждено")
	}
	return nil
}

func poolViews(servers []models.Server) []xkeen.PoolNodeView {
	result := make([]xkeen.PoolNodeView, 0, len(servers))
	for _, s := range servers {
		result = append(result, xkeen.PoolNodeView{Tag: xkeen.ServiceTargetID(s), ServerID: s.ID, Name: s.Name, Address: s.Address, Port: s.Port, Country: xkeen.ServerCountry(s), Latency: s.Latency})
	}
	return result
}
