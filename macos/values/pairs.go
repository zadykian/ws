package values

import "strings"

// pairs checks the keys that go together, as Parse read them, and returns the first refusal. Each
// key passed its own check, so that a network and an address parse.
func pairs(c Conf) []Error {
	refuse := func(msg string) []Error { return []Error{{0, msg}} }
	switch {
	case c.RemoteSSHPort != "" && c.Remote == "":
		return refuse("WS_REMOTE_SSH_PORT needs WS_REMOTE")
	// A cloud VM is reached at its name or address alone.
	case c.Target == "cloud" && c.RemoteSSHPort == "":
		return refuse("WS_TARGET=cloud needs WS_REMOTE and WS_REMOTE_SSH_PORT")
	}
	if away := foreign(c); len(away) > 0 {
		return refuse("WS_TARGET=" + c.Target + " has another target's key: " +
			strings.Join(away, " ") + " (macos/values/README.md)")
	}
	return ikewardPairs(c)
}

// foreign lists the keys of another target's way, which would lead ssh to a host that this target
// lacks.
func foreign(c Conf) []string {
	var away []string
	if c.Target != "cloud" && c.Remote != "" {
		away = append(away, "WS_REMOTE")
	}
	if c.Target != "cloud" && c.RemoteSSHPort != "" {
		away = append(away, "WS_REMOTE_SSH_PORT")
	}
	if c.Target != "lan" && c.CableService != "" {
		away = append(away, "WS_CABLE_SERVICE")
	}
	if c.Target != "lan" && c.CablePort != "" {
		away = append(away, "WS_CABLE_INTERFACE")
	}
	return away
}
