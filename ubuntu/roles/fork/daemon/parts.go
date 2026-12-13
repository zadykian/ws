package daemon

// parts returns the lifecycle's parts, in the order of their hooks.
func parts(s *Service) []Part {
	return []Part{identityPart(s), markPart(s), claudePart(s), historyPart(s), sizePart(s), tablesPart(s), mountsPart(s), addressPart(s), guardPart(s), binaryPart(s), idlePart(s)}
}
