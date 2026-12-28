package cardcontroller

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const poolsKey = "x-xkeen-panel-multipools"

type PoolSpec struct {
	Name            string       `json:"name" yaml:"name"`
	SourceIDs       []string     `json:"source_ids" yaml:"source_ids"`
	Countries       []string     `json:"countries" yaml:"countries"`
	IncludeFiltered *bool        `json:"include_filtered,omitempty" yaml:"include_filtered,omitempty"`
	Members         []PoolMember `json:"members,omitempty" yaml:"members,omitempty"`
}

type PoolMember struct {
	SourceID string `json:"source_id" yaml:"source_id"`
	TargetID string `json:"target_id" yaml:"target_id"`
}

type MultiPool struct {
	ID            string `json:"id" yaml:"id"`
	PoolSpec      `yaml:",inline"`
	MemberCount   int `json:"member_count" yaml:"-"`
	EligibleCount int `json:"eligible_count" yaml:"-"`
	limit         int
	// compatOf is the pool behind a proxy twin (see compatPoolID).
	compatOf string
	// exitCard is set for the twin of a device's own proxy.
	exitCard string
	// kept lists the members of the pool's group in the saved profile.
	kept []string
	// at is the moment the members are chosen for, now when zero.
	at time.Time
}

func readPools(doc map[string]interface{}) ([]MultiPool, error) {
	pools := []MultiPool{}
	value, present := doc[poolsKey]
	if !present {
		return pools, nil
	}
	raw, err := json.Marshal(value)
	if err != nil || json.Unmarshal(raw, &pools) != nil || pools == nil || len(pools) > 32 {
		return nil, errors.New("повреждён список мультипулов")
	}
	seen := map[string]bool{}
	for _, pool := range pools {
		// A missing selector would turn a damaged fixed pool into "all".
		// Store empty lists explicitly when that is the user's choice.
		if !validHash(pool.ID) || seen[pool.ID] || pool.Name == "" || pool.SourceIDs == nil || pool.Countries == nil {
			return nil, errors.New("повреждён мультипул")
		}
		seen[pool.ID] = true
	}
	return pools, nil
}

// Group eligibility by the complete outbound identity. A blocked alias must
// never reintroduce the same VPN endpoint under a different country or name.
type poolNode struct {
	id      string
	server  models.Server
	allowed bool
	// The pool worker got no answer from it lately.
	silent bool
}

func (c *Controller) poolNodes(servers []models.Server) []poolNode {
	filter := c.avoidCountries != nil && len(c.avoidCountries()) > 0
	nodes := make([]poolNode, 0, len(servers))
	// Only servers the core carries exactly join a pool. A provider's whole
	// Xray config (a "mode") is not a server the core can carry.
	for _, s := range servers {
		if len(s.RawProfile) != 0 {
			continue
		}
		id := xkeen.ServiceTargetID(s)
		if id != "" && !c.coreCarries(s, id) {
			continue
		}
		// Each subscription labels its own locations. Deduplicate only after
		// applying this entry's country and the requested pool's scope.
		allowed := id != "" && (!filter || c.autoAllowed != nil && c.autoAllowed(s))
		nodes = append(nodes, poolNode{id: id, server: s, allowed: allowed, silent: c.silent.has(id)})
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		ai, bi := probeRank(a.server), probeRank(b.server)
		if ai != bi {
			return ai < bi
		}
		if ai == 0 && a.server.Latency != b.server.Latency {
			return a.server.Latency < b.server.Latency
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.server.ID < b.server.ID
	})
	return nodes
}

func probeRank(s models.Server) int {
	if s.ProbeKind == "https" && s.Latency < 0 {
		return 2
	}
	if s.Latency > 0 || s.ProbeKind == "https" {
		return 0
	}
	return 1
}

func memberKey(n poolNode) PoolMember {
	source := n.server.SourceID
	if source == "" {
		source = "legacy"
	}
	return PoolMember{SourceID: source, TargetID: n.id}
}

func (pool *MultiPool) members(nodes []poolNode) []models.Server {
	eligible := []poolNode{}
	pool.EligibleCount = 0
	seen := map[string]bool{}
	explicit := map[PoolMember]bool{}
	for _, ref := range pool.Members {
		explicit[ref] = true
	}
	limit := xkeen.MaxMultiPoolMembers
	// A proxy twin takes its pool's servers by the same rules, with a limit
	// of its own: it searches wider than the pool, among compatCandidates.
	base := pool.ID
	if pool.compatOf != "" {
		base = pool.compatOf
	}
	if base == allPoolID || pool.compatOf != "" {
		limit = normalizeAutoLimit(pool.limit)
	}
	// A server the router got no answer from goes to the back of «Все локации»
	// rather than out of it: it is taken only when nothing else is left, so a
	// bad minute of the internet can never shrink or empty the pool.
	for _, lastResort := range []bool{false, true} {
		for _, n := range nodes {
			if silent := n.silent && base == allPoolID; silent != lastResort {
				continue
			}
			// One missed check is not a verdict on a server already in the pool.
			if !n.allowed || seen[n.id] || probeRank(n.server) == 2 && base == allPoolID && !slices.Contains(pool.kept, n.id) {
				continue
			}
			member := memberKey(n)
			include := pool.IncludeFiltered == nil || *pool.IncludeFiltered
			if !explicit[member] && (!include || len(pool.SourceIDs) > 0 && !slices.Contains(pool.SourceIDs, member.SourceID) ||
				len(pool.Countries) > 0 && !slices.Contains(pool.Countries, strings.ToUpper(xkeen.ServerCountry(n.server)))) {
				continue
			}
			seen[n.id] = true
			eligible = append(eligible, n)
		}
	}
	pool.EligibleCount = len(eligible)
	rule := keepRule{lost: func(n poolNode) bool {
		return n.silent || xkeen.PingSilent(n.server) || n.server.LoadError != ""
	}, now: pool.at}
	if rule.now.IsZero() {
		rule.now = time.Now()
	}
	switch {
	case pool.compatOf != "":
		// The twin only offers candidates and uses proven ones.
		rule.enough = limit / 2
	case base == allPoolID:
		// Its silent servers are replaced by replaceSilentMembers, which
		// checks the newcomers first.
		rule.lost = func(n poolNode) bool { return n.silent }
	}
	chosen := rule.members(eligible, pool.kept, limit)
	result := make([]models.Server, len(chosen))
	for i, n := range chosen {
		result[i] = n.server
	}
	pool.MemberCount = len(result)
	return result
}

// freshPing is how recent an outsider's number must be to replace a member.
const freshPing = 30 * time.Minute

// keepRule picks the servers of a pool from the eligible ones, best first.
// Taking just the fastest after every check changed the pool about once a
// minute: latencies breathe, a check now and then fails, and an outsider
// measured hours ago looks fast until it is measured again. Every change
// reloads the whole core, which refuses new connections meanwhile. So a member
// stays, in its place, until it is lost or a server outside the pool is
// clearly faster than its best one by a recent check. It must be eligible like any other: a
// server the owner excluded is not in the list and cannot be kept.
type keepRule struct {
	lost func(poolNode) bool
	// With this many members left, the lost ones are not worth a change.
	enough int
	now    time.Time
}

func (r keepRule) members(eligible []poolNode, kept []string, limit int) []poolNode {
	if len(kept) == 0 {
		return eligible[:min(len(eligible), limit)]
	}
	var members []poolNode
	taken := map[string]bool{}
	working := 0
	for _, id := range kept {
		i := slices.IndexFunc(eligible, func(n poolNode) bool { return n.id == id })
		if i < 0 || taken[id] {
			continue
		}
		taken[id] = true
		members = append(members, eligible[i])
		if !r.lost(eligible[i]) {
			working++
		}
	}
	// No member works: then the trouble is the internet, not the servers.
	if len(eligible) > limit && working > 0 && (r.enough == 0 || working < r.enough) {
		members = slices.DeleteFunc(members, func(n poolNode) bool {
			if r.lost(n) {
				delete(taken, n.id)
				return true
			}
			return false
		})
	}
	for len(members) > limit {
		delete(taken, members[len(members)-1].id)
		members = members[:len(members)-1]
	}
	for _, n := range eligible {
		if len(members) < limit && !taken[n.id] {
			taken[n.id] = true
			members = append(members, n)
		}
	}
	for _, n := range eligible {
		if taken[n.id] || n.silent || n.server.Latency <= 0 || r.now.Sub(n.server.LastChecked) > freshPing {
			continue
		}
		// Traffic goes through the fastest member, the others are its spares.
		slowest, best := 0, -1
		for i := range members {
			ms := members[i].server.Latency
			if ms > members[slowest].server.Latency {
				slowest = i
			}
			if ms > 0 && (best < 0 || ms < members[best].server.Latency) {
				best = i
			}
		}
		// One slow answer is not the server's speed: wait for a full median.
		if best < 0 || len(members[best].server.PingSamples) < 3 || !clearlyFaster(members[best].server.Latency, n.server.Latency) {
			break
		}
		taken[n.id] = true
		members[slowest] = n
	}
	return members
}

func (c *Controller) MultiPools() ([]MultiPool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return nil, err
	}
	if len(p.pools) != 0 {
		nodes := c.poolNodes(c.catalog())
		for i := range p.pools {
			p.pools[i].members(nodes)
		}
	}
	return p.pools, nil
}

// PoolMemberIDs lists the catalogue IDs of every server in a pool that some
// route uses now: the servers the panel re-checks most often, because the
// router can switch to any of them at any moment.
func (c *Controller) PoolMemberIDs() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return nil
	}
	var nodes []poolNode
	seen := map[int]bool{}
	ids := []int{}
	for _, key := range p.assigned {
		pool := p.pool(key)
		if pool == nil {
			continue
		}
		if nodes == nil {
			nodes = c.poolNodes(c.catalog())
		}
		for _, s := range pool.members(nodes) {
			if !seen[s.ID] {
				seen[s.ID] = true
				ids = append(ids, s.ID)
			}
		}
	}
	sort.Ints(ids)
	return ids
}

func (p profile) pool(id string) *MultiPool {
	if pool := p.ownPool(id); pool != nil {
		return pool
	}
	base := p.compatBase(id)
	if base == "" {
		return nil
	}
	twin := *p.ownPool(base)
	twin.ID, twin.Name, twin.compatOf, twin.limit = id, compatPoolName, base, compatCandidates
	twin.exitCard = p.deviceTwins()[id].card
	twin.kept = p.groupMembers[id]
	return &twin
}

// ownPool finds a pool the owner or the panel defined, not a proxy twin.
func (p profile) ownPool(id string) *MultiPool {
	for i := range p.pools {
		if p.pools[i].ID == id {
			return &p.pools[i]
		}
	}
	for i := range p.sourcePools {
		if p.sourcePools[i].ID == id {
			return &p.sourcePools[i]
		}
	}
	pool := builtinPool(id)
	if id == allPoolID {
		pool.limit = normalizeAutoLimit(p.autoLimit)
	}
	if pool != nil {
		pool.kept = p.groupMembers[id]
	}
	return pool
}

func (p profile) endpointName(id, name string) bool {
	twin := validHash(id) && p.ownPool(id) != nil && name == nodePrefix+compatPoolID(id)
	if twin {
		// The pool's proxy twin is its endpoint on the way to the proxy.
		id = compatPoolID(id)
	}
	if name != nodePrefix+id {
		return false
	}
	if !twin && p.pool(id) == nil {
		return true
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		if str(object(raw)["name"]) == name {
			return true
		}
	}
	return false
}

func normalizeSpec(spec PoolSpec, knownIDs, previous []string) (PoolSpec, error) {
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" || utf8.RuneCountInString(spec.Name) > 64 || strings.IndexFunc(spec.Name, unicode.IsControl) != -1 {
		return spec, errors.New("укажите название мультипула длиной до 64 символов")
	}
	if spec.SourceIDs == nil {
		spec.SourceIDs = []string{}
	}
	if spec.Countries == nil {
		spec.Countries = []string{}
	}
	for _, source := range spec.SourceIDs {
		if source == "" || !slices.Contains(knownIDs, source) && !slices.Contains(previous, source) {
			return spec, errors.New("выбранная подписка отсутствует")
		}
	}
	for i, country := range spec.Countries {
		country = strings.ToUpper(strings.TrimSpace(country))
		if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
			return spec, errors.New("ожидался двухбуквенный код страны")
		}
		spec.Countries[i] = country
	}
	sort.Strings(spec.SourceIDs)
	sort.Strings(spec.Countries)
	spec.SourceIDs = slices.Compact(spec.SourceIDs)
	spec.Countries = slices.Compact(spec.Countries)
	return spec, nil
}

// EditMultiPool keeps the definition and routes in a single atomic profile.
// Editing an inactive pool only writes metadata. An active change takes the
// same tested reload/rollback path as changing a service assignment.
func (c *Controller) EditMultiPool(ctx context.Context, id string, spec *PoolSpec, sources []string) (MultiPool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return MultiPool{}, err
	}
	if builtinPool(id) != nil || p.sourcePool(id) != "" {
		return MultiPool{}, errors.New("встроенный пул нельзя изменить")
	}
	pool := p.pool(id)
	if id != "" && pool == nil {
		return MultiPool{}, errors.New("мультипул не найден")
	}
	if id == "" {
		if spec == nil || len(p.pools) >= 32 {
			return MultiPool{}, errors.New("достигнут предел в 32 мультипула")
		}
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return MultiPool{}, err
		}
		id = hex.EncodeToString(key[:])
		p.pools = append(p.pools, MultiPool{ID: id})
		pool = &p.pools[len(p.pools)-1]
	}
	used := false
	for _, assigned := range p.assigned {
		if assigned == id {
			used = true
			break
		}
	}
	var result MultiPool
	if spec == nil {
		if used {
			return result, errors.New("сначала смените этот мультипул в маршрутах сервисов или для неопознанного трафика")
		}
		p.pools = slices.DeleteFunc(p.pools, func(item MultiPool) bool { return item.ID == id })
	} else {
		clean, err := normalizeSpec(*spec, sources, pool.SourceIDs)
		if err != nil {
			return result, err
		}
		nodes := c.poolNodes(c.catalog())
		known := make(map[PoolMember]bool)
		for _, ref := range pool.Members {
			known[ref] = true
		}
		for _, n := range nodes {
			known[memberKey(n)] = true
		}
		if len(clean.Members) > xkeen.MaxMultiPoolMembers {
			return result, errors.New("слишком много отдельных конфигураций в мультипуле")
		}
		seen := make(map[PoolMember]bool)
		unique := make([]PoolMember, 0, len(clean.Members))
		for _, member := range clean.Members {
			if !validHash(member.TargetID) || member.SourceID == "" || !known[member] {
				return result, errors.New("одна из выбранных конфигураций отсутствует в подписке")
			}
			if !seen[member] {
				unique = append(unique, member)
				seen[member] = true
			}
		}
		clean.Members = unique
		if clean.IncludeFiltered != nil && !*clean.IncludeFiltered && len(clean.Members) == 0 {
			return result, errors.New("выберите хотя бы одну конфигурацию")
		}
		for _, other := range p.pools {
			if other.ID != id && strings.EqualFold(other.Name, clean.Name) {
				return result, errors.New("мультипул с таким названием уже существует")
			}
		}
		pool.PoolSpec = clean
		result = *pool
		result.members(nodes)
	}
	write := func(next *profile) error {
		if !bytes.Equal(next.raw, p.raw) {
			return errors.New("конфигурация изменилась параллельно")
		}
		next.pools = p.pools
		if spec == nil && str(next.doc[autoScopeKey]) == id {
			delete(next.doc, autoScopeKey)
		}
		if len(next.pools) == 0 {
			delete(next.doc, poolsKey)
		} else {
			next.doc[poolsKey] = next.pools
		}
		return nil
	}
	if used {
		_, err = c.apply(ctx, "", "", write)
		return result, err
	}
	if err = write(&p); err != nil {
		return result, err
	}
	return result, c.savePoolMetadata(p)
}

// Inactive pool edits only change private panel metadata. Keep the current
// kernel and selectors in place and compare the original file before replacing it.
func (c *Controller) savePoolMetadata(p profile) error {
	raw, err := yaml.Marshal(p.doc)
	if err != nil {
		return err
	}
	path, err := stage(filepath.Dir(c.path), raw)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	current, err := os.ReadFile(c.path)
	if err != nil || !bytes.Equal(current, p.raw) {
		return errors.New("конфигурация изменилась параллельно")
	}
	return os.Rename(path, c.path)
}
