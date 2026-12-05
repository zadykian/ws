package daemon

// drift joins what each part keeps out of line with the tree, which a reload's check reports.
func (s *Service) drift(t *Tree) []string {
	var out []string
	for _, p := range s.Parts {
		if p.Drift != nil {
			out = append(out, p.Drift(t)...)
		}
	}
	return out
}
