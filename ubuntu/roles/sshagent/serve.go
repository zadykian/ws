// Package sshagent is the sshagent role's code. The host holds the keys, and serves each guest its
// own by an ssh agent of ws's.
// OpenSSH's ssh-agent would drop a guest's proxy, whose uid is neither 0 nor the agent's own.
// x/crypto's keyring would take a removal and a lock, which stop a guest's own signing.
package sshagent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// errFixed is what each call that would change the agent returns. A guest's root could otherwise
// remove the key, or lock it, and stop its own signing until the agent restarts.
var errFixed = errors.New("this agent serves one fixed key: it adds, removes, locks and unlocks none")

// One is an ssh agent of one key, which it lists and signs with alone.
type One struct {
	signer  ssh.Signer
	comment string
}

var _ agent.ExtendedAgent = One{}

// New parses a private key of no passphrase, in PEM, and returns its agent. comment names the key
// in the agent's list, as a .pub's comment does.
func New(key []byte, comment string) (One, error) {
	raw, err := ssh.ParseRawPrivateKey(key)
	if err != nil {
		return One{}, fmt.Errorf("parse the key: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return One{}, fmt.Errorf("sign with the key: %w", err)
	}
	return One{signer: signer, comment: comment}, nil
}

// List gives the one key.
func (a One) List() ([]*agent.Key, error) {
	pub := a.signer.PublicKey()
	return []*agent.Key{{Format: pub.Type(), Blob: pub.Marshal(), Comment: a.comment}}, nil
}

// Sign signs data with the key, where key is its public half.
func (a One) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	return a.SignWithFlags(key, data, 0)
}

// SignWithFlags is Sign. The flags choose an RSA key's hash alone, and the key is none.
func (a One) SignWithFlags(key ssh.PublicKey, data []byte, _ agent.SignatureFlags) (*ssh.Signature, error) {
	if !bytes.Equal(key.Marshal(), a.signer.PublicKey().Marshal()) {
		return nil, errors.New("this agent holds no such key")
	}
	return a.signer.Sign(rand.Reader, data)
}

// Signers gives the one key's signer.
func (a One) Signers() ([]ssh.Signer, error) { return []ssh.Signer{a.signer}, nil }

// Add refuses.
func (One) Add(agent.AddedKey) error { return errFixed }

// Remove refuses.
func (One) Remove(ssh.PublicKey) error { return errFixed }

// RemoveAll refuses.
func (One) RemoveAll() error { return errFixed }

// Lock refuses.
func (One) Lock([]byte) error { return errFixed }

// Unlock refuses.
func (One) Unlock([]byte) error { return errFixed }

// Extension knows none.
func (One) Extension(string, []byte) ([]byte, error) { return nil, agent.ErrExtensionUnsupported }

// What a client may make the agent hold, as a guest's root reaches its own: 64 requests of 256 KiB
// at most. The unit's MemoryMax= stands above it, and README.md gives the sums.
const (
	// maxConns is how many connections the agent serves at once. The next waits for one to end,
	// as OpenSSH's ssh-agent stops its accept at its limit of files.
	maxConns = 64
	// maxRequest is OpenSSH's own cap, AGENT_MAX_LEN, which no client of ssh-agent passes.
	// x/crypto takes 16 MiB, and allocates it before the body comes.
	maxRequest = 256 << 10
	// requestTime is how long a request may take once its length came: its body and the answer.
	requestTime = 10 * time.Second
)

// limits bound the connections at once, a request's bytes, and its time.
type limits struct {
	conns   int
	request uint32
	time    time.Duration
}

// Serve answers each connection of l by a, until ctx ends, and then closes l. A connection that
// fails ends alone. log takes its error, and a line for each refusal. Neither holds a key.
func Serve(ctx context.Context, l net.Listener, a One, log func(string)) error {
	return serve(ctx, l, a, log, limits{conns: maxConns, request: maxRequest, time: requestTime})
}

// serve is Serve under lim.
func serve(ctx context.Context, l net.Listener, a One, log func(string), lim limits) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	free := make(chan struct{}, lim.conns)
	var wait time.Duration
	for {
		select {
		case free <- struct{}{}:
		case <-ctx.Done():
			return nil
		}
		conn, err := l.Accept()
		if err != nil {
			<-free
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("accept: %w", err)
			}
			// Any other failure may pass, as the host's limit of files or its memory: an exit would
			// leave the guest no agent once systemd's start limit trips. So it waits, and tries again.
			wait = min(max(2*wait, 5*time.Millisecond), time.Second)
			log(fmt.Sprintf("accept: %v: again in %v", err, wait))
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil
			}
			continue
		}
		wait = 0
		go func() {
			defer func() { <-free }()
			defer func() { _ = conn.Close() }()
			if err := lim.answer(conn, a, log); !isEnd(err) {
				log("a connection ended: " + err.Error())
			}
		}()
	}
}

// The types of the protocol's messages that a refusal's line turns on, as PROTOCOL.agent numbers them.
const (
	typeFailure   = 5
	typeExtension = 27
)

// answer answers conn's requests in turn, until one fails, with io.EOF where the client closed its
// end. It reads each length itself, so that x/crypto allocates lim.request at most, and times the
// request from there: a client may idle between two.
func (lim limits) answer(conn net.Conn, a One, log func(string)) error {
	// The length, then the type that starts the body.
	var head [5]byte
	for {
		if err := conn.SetDeadline(time.Time{}); err != nil {
			return err
		}
		if _, err := io.ReadFull(conn, head[:4]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(head[:])
		if n == 0 || n > lim.request {
			return fmt.Errorf("a request of %d bytes, past the cap of %d", n, lim.request)
		}
		if err := conn.SetDeadline(time.Now().Add(lim.time)); err != nil {
			return err
		}
		if _, err := io.ReadFull(conn, head[4:]); err != nil {
			return err
		}
		// ServeAgent answers the one request, and ends with io.EOF at the end of its reader.
		rep := &reply{w: conn}
		one := struct {
			io.Reader
			io.Writer
		}{io.MultiReader(bytes.NewReader(head[:]), io.LimitReader(conn, int64(n)-1)), rep}
		if err := agent.ServeAgent(a, one); !errors.Is(err, io.EOF) {
			return err
		}
		// ssh asks for an extension at each login, and a failure is the right answer to one that the
		// agent lacks. So a line for each would use up the journal's limit.
		if rep.typ == typeFailure && head[4] != typeExtension {
			log(fmt.Sprintf("refused a request of type %d", head[4]))
		}
	}
}

// reply passes one answer on to w, and keeps its type, the byte after its length. x/crypto writes
// the length and the body by two calls, so n counts the bytes.
type reply struct {
	w   io.Writer
	n   int
	typ byte
}

func (r *reply) Write(p []byte) (int, error) {
	if at := 4 - r.n; at >= 0 && at < len(p) {
		r.typ = p[at]
	}
	n, err := r.w.Write(p)
	r.n += n
	return n, err
}

// isEnd tells a client that closed its end from a failure.
func isEnd(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}
