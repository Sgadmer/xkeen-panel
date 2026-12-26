package cardcontroller

import "maps"

// The card «Google для AI» took its addresses (sign-in, reCAPTCHA, Firebase)
// from the Google card.
const googleAICard = "googleai"

// adoptGoogleAI gives the card its first route once, before the ordinary
// default would. It follows the AI card, so that an AI service and its Google
// sign-in leave with one address. If that were weaker than what Google has
// now (direct instead of VPN, or VPN instead of VPN with the proxy), the card
// keeps Google's route: an update never lowers the protection of an address.
func (p *profile) adoptGoogleAI() {
	if p.assigned[googleAICard] != "" || p.switching != nil {
		return
	}
	auto := p.doc[serviceAutoKey] == true
	target := func(id string) string {
		if p.assigned[id] == "" && auto {
			return defaultServiceTarget(id)
		}
		return p.assigned[id]
	}
	ai, google := target("ai"), target("google")
	if ai == "" || google == "" {
		return // the owner's own rules still classify these addresses
	}
	proxied := func(id string) bool { return (p.isp.Configured() || p.isp.Vacant) && p.isp.usesProxy(id) }
	from, route := "ai", ai
	if google != directTarget && (ai == directTarget || proxied("google") && !proxied("ai")) {
		from, route = "google", google
	}
	p.assigned[googleAICard] = route
	if _, stored := p.doc[ispKey]; !stored {
		return
	}
	copyMode := func(modes map[string]bool) map[string]bool {
		next := maps.Clone(modes)
		if next == nil {
			next = map[string]bool{}
		}
		if on, explicit := next[from]; explicit {
			next[googleAICard] = on
		} else {
			delete(next, googleAICard)
		}
		return next
	}
	p.isp.Services = copyMode(p.isp.Services)
	if p.isp.Saved != nil {
		saved := *p.isp.Saved
		saved.Services = copyMode(saved.Services)
		p.isp.Saved = &saved
	}
	p.doc[ispKey] = p.isp
}
