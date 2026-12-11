package wire

// OpList is the operation that lists the caller's subtree of forks. It takes no arguments.
const OpList = "list"

// Entry is a fork as list shows it.
type Entry struct {
	Name string `json:"name"`
	// Parent is the name of the instance that the fork was made from.
	Parent string `json:"parent"`
	// Label is the fork's --label among its parent's forks, empty where it has none.
	Label string `json:"label,omitempty"`
	// State is the instance's state in lower case, as running or stopped.
	State string `json:"state"`
	// Dir is the first directory that a command started in, empty where none did.
	Dir string `json:"dir,omitempty"`
	// Depth counts the levels between the fork and a listed guest, which is 0.
	Depth int `json:"depth"`
}

// ListReply is list's reply: the forks, by depth and name.
type ListReply struct {
	Forks []Entry `json:"forks"`
}
