package wire

// OpRemove is the operation that removes a fork below the caller, with its parts.
const OpRemove = "remove"

// RemoveRequest is remove's arguments: the fork, by its name or its label. Force removes a fork
// that runs a command or holds work, and Tree takes its own forks with it, deepest first. Check
// removes and refuses none, and names both, so that a person asked once decides for them all.
type RemoveRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
	Tree  bool   `json:"tree,omitempty"`
	Check bool   `json:"check,omitempty"`
}

// RemoveReply is remove's reply: the forks removed, in their order. A check's reply holds those it
// would remove, the fork first, and of them the count of each that runs a command, and the forks
// that hold work.
type RemoveReply struct {
	Forks    []string       `json:"forks"`
	Commands map[string]int `json:"commands,omitempty"`
	Guarded  []Work         `json:"guarded,omitempty"`
}

// Work is a fork that holds work, as the guard found it, or that the service could not check.
type Work struct {
	Name      string `json:"name"`
	Unchecked bool   `json:"unchecked,omitempty"`
	Fault     string `json:"fault,omitempty"`
	Repos     []Repo `json:"repos,omitempty"`
}
