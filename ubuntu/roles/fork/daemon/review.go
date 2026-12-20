package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

const (
	// roundLine names the rounds' one semaphore.
	roundLine = "review"
	// roundBound bounds a round from its turn: the fork command's three tries of an hour each, and
	// their pauses.
	roundBound = 4 * time.Hour
	// roundOut caps what a reply keeps of the command's output. JSON may write a byte as six, and
	// the reply stays within wire.MaxReply so.
	roundOut = 512 << 10
	// roundNotes is how many notes a call holds that its client has not yet taken. A slow client
	// misses the rest, and holds up no round.
	roundNotes = 64
	// roundDecrypt bounds the decrypt of the token.
	roundDecrypt = time.Minute
)

// reviewArgv is the fork command of a round, the pull request its last word.
var reviewArgv = []string{"/usr/local/bin/ws", "ubuntu", "guest", "review", "run"}

// flights holds each pull request's rounds by its key: one that runs, and one that waits for it.
// A call joins the waiting one where there is one, so calls at once make one round more at most.
// That round finds the review of the one before at a head reviewed.
type flights struct {
	mu    sync.Mutex
	byKey map[string]*pair
}

type pair struct{ running, waiting *flight }

// flight is one round. Its calls each take its notes and its end.
type flight struct {
	pr    wire.PR
	guest string

	mu    sync.Mutex
	calls map[chan string]struct{}

	done  chan struct{}
	reply wire.ReviewReply
	err   error
}

// review joins the pull request's flight, and returns its reply, or a fail once the client leaves.
func (s *Service) review(c *Call, pr wire.PR, guest string) (any, error) {
	f, notes, err := s.joinFlight(pr, guest)
	if err != nil {
		return nil, err
	}
	defer f.leave(notes)
	for {
		select {
		case line := <-notes:
			c.Note(line)
		case <-f.done:
			for {
				select {
				case line := <-notes:
					c.Note(line)
				default:
					return f.reply, f.err
				}
			}
		case <-c.Ctx.Done():
			return nil, fail("gone", wire.ExitSoftware, "the client closed, and the round of %s goes on", pr)
		}
	}
}

// joinFlight returns the flight that a call of pr joins, with the call's notes, and starts it where
// none runs. The call listens before the round can start, so that it hears the round's first note.
func (s *Service) joinFlight(pr wire.PR, guest string) (*flight, chan string, error) {
	s.flights.mu.Lock()
	defer s.flights.mu.Unlock()
	if s.flights.byKey == nil {
		s.flights.byKey = map[string]*pair{}
	}
	p := s.flights.byKey[pr.Key()]
	switch {
	case p == nil:
		f := newFlight(pr, guest)
		notes := f.listen()
		if err := s.startFlight(f); err != nil {
			return nil, nil, err
		}
		s.flights.byKey[pr.Key()] = &pair{running: f}
		return f, notes, nil
	case p.waiting == nil:
		p.waiting = newFlight(pr, guest)
	}
	return p.waiting, p.waiting.listen(), nil
}

func newFlight(pr wire.PR, guest string) *flight {
	return &flight{pr: pr, guest: guest, calls: map[chan string]struct{}{}, done: make(chan struct{})}
}

// startFlight runs f under the service's base, so that its stop ends the round, and no client's.
func (s *Service) startFlight(f *flight) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || s.base == nil {
		return fail("stopping", wire.ExitTempFail, "the service is stopping")
	}
	base := s.base
	s.wg.Go(func() {
		f.reply, f.err = s.round(base, f)
		close(f.done)
		s.flightEnded(f)
	})
	return nil
}

// flightEnded starts the waiting flight of f's pull request, or forgets the pull request.
func (s *Service) flightEnded(f *flight) {
	s.flights.mu.Lock()
	defer s.flights.mu.Unlock()
	key := f.pr.Key()
	p := s.flights.byKey[key]
	if p.waiting == nil {
		delete(s.flights.byKey, key)
		return
	}
	next := p.waiting
	p.running, p.waiting = next, nil
	if err := s.startFlight(next); err != nil {
		next.err = err
		close(next.done)
		delete(s.flights.byKey, key)
	}
}

func (f *flight) listen() chan string {
	notes := make(chan string, roundNotes)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[notes] = struct{}{}
	return notes
}

func (f *flight) leave(notes chan string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.calls, notes)
}

// note offers the line to each call still there.
func (f *flight) note(line string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for notes := range f.calls {
		select {
		case notes <- line:
		default:
		}
	}
}

// round runs one round: a turn in the line, the token, the fork, and the fork command.
func (s *Service) round(ctx context.Context, f *flight) (wire.ReviewReply, error) {
	note := func(line string) { f.note("round of " + f.pr.String() + ": " + line) }
	// A reload that drops the reviewer drops the line, and refuses the rounds that wait in it.
	unavailable := fail("no-review", wire.ExitUnavailable, "no guest takes WS_REVIEW")
	lease, err := s.rounds.Enter(roundLine, f.pr.String())
	if err != nil {
		return wire.ReviewReply{}, unavailable
	}
	defer lease.Release()
	if err := s.rounds.Wait(ctx, lease, note); err != nil {
		if ctx.Err() != nil {
			return wire.ReviewReply{}, err
		}
		return wire.ReviewReply{}, unavailable
	}
	ctx, cancel := context.WithTimeout(ctx, roundBound)
	defer cancel()
	token, err := s.decryptToken(ctx)
	if err != nil {
		return wire.ReviewReply{}, err
	}
	defer clear(token)
	made, err := s.Create(ctx, f.guest, roundLabel(f.pr), "/root")
	if err != nil {
		return wire.ReviewReply{}, err
	}
	fork := made.Fork.Name
	note("in " + fork)
	// The round counts as an exec before it waits on the fork's lock, as execOp does, so that an
	// idle sweep that holds the lock keeps the fork.
	defer func() { s.idle.touch(fork, s.Now()) }()
	leave := s.execs.enter(fork)
	defer leave()
	if err := s.ready(&Call{Ctx: ctx, Caller: Caller{Root: true}, Svc: s, Note: note}, fork, "/root"); err != nil {
		return wire.ReviewReply{}, err
	}
	return s.runRound(ctx, f.pr, fork, token, note)
}

// decryptToken returns the token, with no newline. An error carries the exit status alone, as
// systemd-creds's output may hold the token.
func (s *Service) decryptToken(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, roundDecrypt)
	defer cancel()
	out, err := s.M.Run(ctx, "systemd-creds", "decrypt", "--name="+handles.ReviewToken, "--newline=no", reviewToken, "-")
	if err != nil {
		clear(out)
		status := "it did not run"
		var exit interface{ ExitCode() int }
		if errors.As(err, &exit) {
			status = fmt.Sprintf("exit status %d", exit.ExitCode())
		}
		return nil, fail("no-token", wire.ExitUnavailable, "the claude token for reviews does not decrypt: %s", status)
	}
	return out, nil
}

// runRound runs the fork command with the token on its standard input, which no argument holds.
func (s *Service) runRound(ctx context.Context, pr wire.PR, fork string, token []byte, note func(string)) (wire.ReviewReply, error) {
	streams, ok := s.M.(effect.Streams)
	if !ok {
		return wire.ReviewReply{}, fail("internal", wire.ExitSoftware, "the service's machine streams no command")
	}
	unit, err := scopeUnit()
	if err != nil {
		return wire.ReviewReply{}, err
	}
	stdin := make([]byte, 0, len(token)+1)
	stdin = append(append(stdin, token...), '\n')
	defer clear(stdin)
	out := &capped{max: roundOut}
	errs := &lines{note: note}
	argv := append(append([]string{}, reviewArgv...), pr.String())
	spec := effect.StreamSpec{Stdin: bytes.NewReader(stdin), Stdout: out, Stderr: errs}
	exit, err := streams.Stream(ctx, spec, "incus", execArgv(wire.ExecRequest{Name: fork, Dir: "/root", Argv: argv}, unit)...)
	errs.flush()
	if err != nil {
		return wire.ReviewReply{}, fmt.Errorf("run the round in %s: %w", fork, err)
	}
	text := string(out.buf)
	if out.over {
		text = strings.TrimSuffix(text, "\n") + fmt.Sprintf("\n[cut at %d KiB]\n", roundOut>>10)
	}
	return wire.ReviewReply{Exit: exit, Out: text}, nil
}

// lines turns a stream into its lines, each a note. A line past the cap of a command's output is
// cut there, and the rest of it dropped.
type lines struct {
	note func(string)
	buf  []byte
	skip bool
}

func (l *lines) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		line, rest, ended := bytes.Cut(p, []byte{'\n'})
		if !l.skip {
			l.buf = append(l.buf, line[:min(len(line), outputCap-len(l.buf))]...)
			if !ended && len(l.buf) == outputCap {
				l.note(string(l.buf))
				l.buf, l.skip = l.buf[:0], true
			}
		}
		if ended {
			if !l.skip {
				l.note(string(l.buf))
			}
			l.buf, l.skip = l.buf[:0], false
		}
		p = rest
	}
	return n, nil
}

func (l *lines) flush() {
	if len(l.buf) > 0 {
		l.note(string(l.buf))
		l.buf = nil
	}
}
