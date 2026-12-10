package wire

// OpRemove is the operation that removes a fork below the caller, with its parts.
const OpRemove = "remove"

// RemoveRequest is remove's arguments: the fork, by its name or its label. Force removes a fork
// that holds work, and Tree takes the fork's own forks with it, deepest first. Check removes none,
// and names the forks that hold work, so that a person asked once decides for them all.
type RemoveRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
	Tree  bool   `json:"tree,omitempty"`
	Check bool   `json:"check,omitempty"`
}

// RemoveReply is remove's reply: the forks removed, in their order. A check's reply holds those it
// would remove, the fork first, and the forks of them that hold work.
type RemoveReply struct {
	Forks   []string `json:"forks"`
	Guarded []Work   `json:"guarded,omitempty"`
}

// Work is a fork that holds work, as the guard found it, or that it could not check.
type Work struct {
	Name      string `json:"name"`
	Unchecked bool   `json:"unchecked,omitempty"`
	Fault     string `json:"fault,omitempty"`
	Repos     []Repo `json:"repos,omitempty"`
}
