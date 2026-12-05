package wire

// OpRemove is the operation that removes a fork below the caller, with its parts.
const OpRemove = "remove"

// RemoveRequest is remove's arguments: the fork, by its name or its label. Force removes a fork
// that holds work, and Tree takes the fork's own forks with it, deepest first.
type RemoveRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
	Tree  bool   `json:"tree,omitempty"`
}

// RemoveReply is remove's reply: the forks removed, in their order.
type RemoveReply struct {
	Forks []string `json:"forks"`
}

// Work is a fork that holds work, as the guard found it, or that it could not check.
type Work struct {
	Name      string `json:"name"`
	Unchecked bool   `json:"unchecked,omitempty"`
	Fault     string `json:"fault,omitempty"`
	Repos     []Repo `json:"repos,omitempty"`
}
