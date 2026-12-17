package xkeen

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"

	"xkeen-panel/internal/models"
)

// MaxMultiPoolMembers is the maximum number of outbounds the guarded profile
// compiler accepts. The caller selects a deterministic subset for larger pools.
const MaxMultiPoolMembers = 256

// MultiPoolProfile makes one isolated, probed VPN worker for the whole pool.
// Membership order must be stable so equivalent pools share a worker.
func MultiPoolProfile(servers []models.Server) (models.Server, error) {
	return MultiPoolProfileWith(servers, nil)
}

// MultiPoolProfileWith also takes a provider's complete profile as a member:
// member returns the outbound to that profile's own worker (see
// PrepareProfileMember). Without it a profile member is refused.
func MultiPoolProfileWith(servers []models.Server, member func(server models.Server, id, tag string) (map[string]interface{}, error)) (models.Server, error) {
	if len(servers) == 0 || len(servers) > MaxMultiPoolMembers {
		return models.Server{}, errors.New("недопустимое число узлов мультипула")
	}
	const selector = "member-"
	outbounds := make([]interface{}, 0, len(servers))
	for _, server := range servers {
		id := ServiceTargetID(server)
		if id != "" && len(server.RawProfile) != 0 && member != nil {
			out, err := member(server, id, selector+id)
			if err != nil {
				return models.Server{}, err
			}
			outbounds = append(outbounds, out)
			continue
		}
		out, err := BuildServerOutbound(server, selector+id, nil)
		if err != nil || id == "" || len(server.RawProfile) != 0 || !permittedServiceOutbound(out) {
			return models.Server{}, errors.New("в мультипуле оказался неподдерживаемый узел")
		}
		outbounds = append(outbounds, out)
	}
	// Measurement order can change on every check while membership stays the
	// same. An identical set must always produce the same worker generation.
	sort.Slice(outbounds, func(i, j int) bool {
		return mapOf(outbounds[i])["tag"].(string) < mapOf(outbounds[j])["tag"].(string)
	})
	// Until the first probe round finishes leastPing has no live node and
	// returns its fallback. A blackhole there cut every device off for minutes
	// after each subscription update. The first member by tag is a VPN node like
	// any other and keeps the generation stable; serviceWorkerConfig keeps an
	// explicit fallbackTag and still adds the terminal blackhole for resolver
	// traffic.
	balancer := balancerBlock("pool", selector)
	balancer["fallbackTag"] = mapOf(outbounds[0])["tag"]
	profile := map[string]interface{}{
		"outbounds": outbounds,
		"routing": map[string]interface{}{
			"balancers": []interface{}{balancer},
			"rules": []interface{}{map[string]interface{}{
				"type": "field", "network": "tcp,udp", "balancerTag": "pool",
			}},
		},
		"observatory": observatoryBlock(selector, len(servers)),
	}
	raw, err := json.Marshal(profile)
	return models.Server{Protocol: "xray-profile", RawProfile: raw, GeneratedPool: true}, err
}

// ReuseSmallPool permits only the exact previous generation of this
// compiled profile. Never infer worker identity from a name or member count.
// A new worker always gets the new interval.
func ReuseSmallPool(candidate models.Server, count int, running func(string) bool) models.Server {
	if count < 1 || count > 8 || !candidate.GeneratedPool || !json.Valid(candidate.RawProfile) {
		return candidate
	}
	current := []byte(`"probeInterval":"5m"`)
	if bytes.Count(candidate.RawProfile, current) != 1 {
		return candidate
	}
	older := candidate
	older.RawProfile = bytes.Replace(candidate.RawProfile, current, []byte(`"probeInterval":"1m"`), 1)
	if id := ServiceTargetID(older); id != "" && running(id) {
		return older
	}
	return candidate
}
