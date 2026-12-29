package values

// On says whether the host runs the VPN: WS_VPN_ENABLED is true, and the load read VPNFile, which
// the secrets task writes where WS_VPN_SSWAN is set too. A run without the task sees no input, so
// the file carries the switch.
func (v Ikeward) On() bool { return v.VPN && v.DNS != "" }
