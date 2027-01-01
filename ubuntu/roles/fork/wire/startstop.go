package wire

// OpStart and OpStop are the operations that start and stop a fork below the caller. Each replies
// with the fork as list shows it.
const (
	OpStart = "start"
	OpStop  = "stop"
)

// ExitRunning is the exit code of a stop or a removal that the fork's running commands refuse,
// which Force overrides. Its fail's code is busy.
const ExitRunning = 4

// StartRequest is start's arguments: the fork, by its name or its label.
type StartRequest struct {
	Name string `json:"name"`
}

// StopRequest is stop's arguments: the fork, by its name or its label. Force stops it while a
// command of an exec still runs there.
type StopRequest struct {
	Name  string `json:"name"`
	Force bool   `json:"force,omitempty"`
}
