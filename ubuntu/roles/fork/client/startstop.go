package client

import (
	"context"
	"io"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Start asks the service at socket to start a fork below the caller, by its name or its label, and
// returns it once its boot is over. Each note, as the start, goes to notes.
func Start(ctx context.Context, socket, name string, notes io.Writer) (wire.Entry, error) {
	var entry wire.Entry
	err := Call(ctx, socket, wire.OpStart, wire.StartRequest{Name: name}, &entry, notes)
	return entry, err
}

// Stop asks the service at socket to stop a fork below the caller. A command that runs there
// refuses it unless req.Force, with the exit code wire.ExitRunning.
func Stop(ctx context.Context, socket string, req wire.StopRequest) (wire.Entry, error) {
	var entry wire.Entry
	err := Call(ctx, socket, wire.OpStop, req, &entry, nil)
	return entry, err
}
