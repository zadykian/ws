package values

// pairs checks the keys that go together, as Parse read them, and returns the first refusal. Each
// key passed its own check, so that a network and an address parse.
func pairs(c Conf) []Error {
	refuse := func(msg string) []Error { return []Error{{Msg: msg}} }
	// ssh reaches every server at its public address and port where the tailnet fails. Neither has
	// a default, as each is a home router's or a provider's.
	var missing []string
	for _, k := range []struct{ name, value string }{
		{"WS_PUBLIC_ADDRESS", c.PublicAddress}, {"WS_PUBLIC_SSH_PORT", c.PublicSSHPort},
	} {
		if k.value == "" {
			missing = append(missing, k.name)
		}
	}
	if len(missing) > 0 {
		return refuse("every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: add " + List(missing))
	}
	return nil
}
