package cardcontroller

// Why a card is blocked, for its status line.
const (
	blockSwitching = "switching"     // the proxy is being replaced
	blockChoose    = "choose_proxy"  // waits for the owner's choice
	blockProxy     = "proxy"         // the proxy does not answer
	blockServers   = "no_compatible" // no VPN server works with the proxy
	blockVPN       = "vpn"
)

// blockReason returns "" for a card that is not blocked. rejected tells that
// the core refuses its connections now. A failing proxy blocks its cards also
// when their VPN server is fixed and the core keeps trying.
func (c *Controller) blockReason(p profile, id string, rejected bool) (reason, detail string) {
	if p.assigned[id] == directTarget {
		return "", ""
	}
	if !p.ispCovers(id) {
		if rejected {
			return blockVPN, ""
		}
		return "", ""
	}
	switch {
	case p.switching != nil:
		return blockSwitching, ""
	case p.isp.waiting():
		return blockChoose, ""
	case !p.isp.Configured():
		if rejected {
			return blockVPN, ""
		}
		return "", ""
	}
	trouble := c.troubles.get(p.activeExitCardID())
	if trouble != nil && !rejected && (trouble.Reason == troubleVPN || trouble.Reason == troubleRefuses) {
		// These depend on the VPN server: the card's own one may well work.
		return "", ""
	}
	if trouble != nil {
		switch trouble.Reason {
		case troubleVPN:
			return blockVPN, trouble.Text
		case troubleRefuses:
			return blockServers, trouble.Text
		}
		return blockProxy, trouble.Text
	}
	if rejected {
		return blockServers, ""
	}
	return "", ""
}
