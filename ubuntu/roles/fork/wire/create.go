package wire

// OpCreate is the operation that makes a fork of the caller, or returns the caller's fork that
// holds the label.
const OpCreate = "create"

// CreateRequest is create's arguments: the fork's label among the caller's forks, empty for none,
// and the directory that the fork is made for, empty for none.
type CreateRequest struct {
	Label string `json:"label,omitempty"`
	Dir   string `json:"dir,omitempty"`
}

// CreateReply is create's reply: the fork, as list shows it, and whether create made it.
type CreateReply struct {
	Fork Entry `json:"fork"`
	New  bool  `json:"new"`
}
