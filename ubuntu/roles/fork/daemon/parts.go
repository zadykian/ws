package daemon

// parts returns the lifecycle's parts, a line each, in the order of their hooks. A later issue
// adds its own line, and no other.
func parts(_ *Service) []Part {
	return []Part{}
}
