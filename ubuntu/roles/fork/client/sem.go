package client

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Hold takes a slot of the semaphore name at the service at socket, and runs run while it holds
// it. The close of the connection at run's end frees the slot. It returns run's exit code. Notes go
// to notes. ctx's end before the slot ends the wait, and run never starts.
func Hold(ctx context.Context, socket, name string, notes io.Writer, run func() (int, error)) (int, error) {
	notes = orDiscard(notes)
	payload, err := wire.Call(wire.OpSemRun, wire.SemRunRequest{Name: name})
	if err != nil {
		return 0, err
	}
	conn, err := dial(ctx, socket)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		stop()
		return 0, err
	}
	if err := waitGranted(ctx, conn, notes); err != nil {
		stop()
		return 0, err
	}
	// The slot is the connection's, so a signal past this point ends run alone, and the close at
	// its end frees the slot. A ctx that ended as the slot came runs nothing.
	if !stop() {
		return 0, ctx.Err()
	}
	finished, lost := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(lost)
		_, _ = conn.Read(make([]byte, 1))
		select {
		case <-finished:
		default:
			_, _ = fmt.Fprintf(notes, "sem: the fork service ended the lease of %s, so the command runs on past its count\n", name)
		}
	}()
	exit, err := run()
	close(finished)
	_ = conn.Close()
	<-lost
	return exit, err
}

// waitGranted reads the service's frames until it grants the slot, and writes each note.
func waitGranted(ctx context.Context, conn io.Reader, notes io.Writer) error {
	for {
		frame, err := wire.ReadFrame(conn, wire.MaxReply)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("the fork service ended the call with no answer: %w", err)
		}
		switch frame.Type {
		case wire.TypeGranted:
			return nil
		case wire.TypeNote:
			_, _ = fmt.Fprintf(notes, "sem: %s\n", plain(string(frame.Payload)))
		case wire.TypeFail:
			var f wire.Fail
			if err := wire.Decode(frame.Payload, &f); err != nil {
				return fmt.Errorf("the fork service's fail does not read: %w", err)
			}
			return &Error{Fail: f}
		default:
			return fmt.Errorf("the fork service sent a frame of type %d, which this ws does not know: the host and the guest run two builds", frame.Type)
		}
	}
}

// SemList asks the service at socket for every semaphore of the host.
func SemList(ctx context.Context, socket string) ([]wire.Semaphore, error) {
	var reply wire.SemListReply
	if err := Call(ctx, socket, wire.OpSemList, nil, &reply, nil); err != nil {
		return nil, err
	}
	return reply.Semaphores, nil
}

// PrintSems writes the semaphores to w under a header: the name, the count, the holders and the
// waiters, each caller with how long it held or waited by now. A dash stands for none.
func PrintSems(w io.Writer, sems []wire.Semaphore, now time.Time) error {
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(t, "NAME\tCOUNT\tHOLDERS\tWAITERS")
	for _, s := range sems {
		_, _ = fmt.Fprintf(t, "%s\t%d\t%s\t%s\n", plain(s.Name), s.Count, callersOf(s.Holders, now), callersOf(s.Waiters, now))
	}
	return t.Flush()
}

// callersOf names each caller with its time, as "ci (since 12m)", or a dash for none.
func callersOf(hs []wire.Holder, now time.Time) string {
	if len(hs) == 0 {
		return "-"
	}
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, fmt.Sprintf("%s (since %s)", plain(h.Caller), ago(now.Sub(h.Since))))
	}
	return strings.Join(out, ", ")
}

// ago is a span in whole seconds, minutes or hours, and in days from two days on: 1d would hide up
// to 23 hours of a span under two days.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d/time.Second)))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}
