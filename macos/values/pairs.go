package values

// pairs refuses a file that lacks a key which every server needs. Its one refusal names each that
// is missing, and its Key is the first.
func pairs(c Conf) []Error {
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
		return []Error{{Key: missing[0],
			Msg: "every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: add " + List(missing)}}
	}
	return nil
}
