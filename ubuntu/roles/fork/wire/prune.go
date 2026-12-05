package wire

// OpPrune is root's operation that removes the forks stopped for longer than WS_FORKS keep.
const OpPrune = "prune"

// PruneReply is prune's reply: the forks removed, and those past keep that stay, as they hold work
// or the guard could not check them.
type PruneReply struct {
	Removed []string `json:"removed"`
	Kept    []Work   `json:"kept,omitempty"`
}
