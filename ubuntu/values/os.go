package values

// OS names the system that the templates render for, as Go spells it. The Mac's facts give darwin
// by the same name, so that a template both sides share tells them apart.
func (Values) OS() string { return "linux" }
