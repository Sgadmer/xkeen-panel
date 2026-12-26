package keenetic

// Plain hotspot and configuration commands used by the closed-policy
// installer. None of them saves on its own: the caller saves once, after it
// has checked the result.

// SetHostPolicy puts a device into a policy. An empty policy clears it.
func (c *Client) SetHostPolicy(mac, policy string) error {
	if policy == "" {
		return c.post("ip/hotspot/host", map[string]interface{}{"mac": mac, "policy": false})
	}
	return c.post("ip/hotspot/host", map[string]interface{}{"mac": mac, "policy": policy})
}

// SetHostConform sets whether a device follows its segment's default policy.
func (c *Client) SetHostConform(mac string, conform bool) error {
	return c.post("ip/hotspot/host", map[string]interface{}{"mac": mac, "conform": conform})
}

// SetSegmentPolicy sets the policy a segment gives to devices that follow it.
// An empty policy removes the segment default.
func (c *Client) SetSegmentPolicy(iface, policy string) error {
	if policy == "" {
		return c.post("ip/hotspot/policy", map[string]interface{}{"interface": iface, "no": true})
	}
	return c.post("ip/hotspot/policy", map[string]interface{}{"interface": iface, "policy": policy})
}

// SaveConfig stores the running configuration so it survives a reboot.
func (c *Client) SaveConfig() error {
	return c.post("system/configuration/save", map[string]interface{}{})
}
