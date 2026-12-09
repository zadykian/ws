package daemon

// parts returns the lifecycle's parts, a line each, in the order of their hooks. A later issue
// adds its own line, and no other.
func parts(s *Service) []Part {
	return []Part{identityPart(s), markPart(s), claudePart(s), sizePart(s), tablesPart(s), mountsPart(s), addressPart(s), guardPart(s), binaryPart(s), idlePart(s)}
}
