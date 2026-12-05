package daemon

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// exitUsage is the exit code of a request that does not read, as sysexits.h gives it.
const exitUsage = 64

// Call is what an operation runs with: its caller, the tree as the dispatcher read it, nil for an
// operation that needs none, and the service. The caller comes from the listener, never from the
// request.
type Call struct {
	Ctx    context.Context
	Caller Caller
	Tree   *Tree
	Svc    *Service
	// Note sends a line of progress to the client's standard error.
	Note func(line string)
	// In reads the client's frames past its request, and Send writes a frame of a stream, for an
	// operation that streams.
	In   io.Reader
	Send func(t wire.Type, payload []byte) error
}

// Operation is one named call. Its scope is declared, and the dispatcher checks it before its code
// runs: Handle is the one way to make one.
type Operation struct {
	Name  string
	Scope Scope
	// Within bounds the operation after its request is read. Zero means no bound.
	Within time.Duration
	// Streams says that the operation reads its connection past the request. The dispatcher reads
	// any other's, so that the client's end ends the call.
	Streams bool
	// needsTree says that the dispatcher reads the tree before the call. Handle sets it. An
	// operation that reads no tree, or reads its own, clears it, so that its calls wait on no list.
	needsTree bool
	serve     func(*Call, json.RawMessage) (any, error)
}

// Handle makes an operation of name, whose arguments decode as T. names points at the fields that
// name instances. The dispatcher turns a label there into its fork's name, then checks them by the
// scope before run. An operation on a subtree that names none is a fault of the code, caught as the
// operations are listed.
func Handle[T any](name string, s Scope, names func(*T) []*string, run func(*Call, T) (any, error)) Operation {
	if s == OnSubtree && names == nil {
		panic("fork: the operation " + name + " acts on a subtree and names none")
	}
	return Operation{Name: name, Scope: s, needsTree: true, serve: func(c *Call, raw json.RawMessage) (any, error) {
		var args T
		if err := wire.Decode(raw, &args); err != nil {
			return nil, fail("bad-request", exitUsage, "the arguments of %s do not read: %v", name, err)
		}
		var named []string
		if names != nil {
			for _, field := range names(&args) {
				*field = c.Tree.Resolve(c.Caller, *field)
				named = append(named, *field)
			}
		}
		if err := c.Tree.Authorize(c.Caller, s, named); err != nil {
			return nil, err
		}
		return run(c, args)
	}}
}

// run checks and runs the operation for the call.
func (o Operation) run(c *Call, raw json.RawMessage) (any, error) {
	if o.Within > 0 {
		var cancel context.CancelFunc
		c.Ctx, cancel = context.WithTimeout(c.Ctx, o.Within)
		defer cancel()
	}
	return o.serve(c, raw)
}

// find returns the operation called name.
func find(ops []Operation, name string) (Operation, bool) {
	for _, o := range ops {
		if o.Name == name {
			return o, true
		}
	}
	return Operation{}, false
}
