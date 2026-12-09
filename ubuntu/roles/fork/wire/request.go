package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxName bounds an instance's name, a guest's or a fork's, as a hostname's label: 63 characters at
// most.
const MaxName = 63

// Request is a call's first frame: the operation, and its arguments as that operation's own type.
type Request struct {
	Op   string          `json:"op"`
	Args json.RawMessage `json:"args,omitempty"`
}

// Reply ends a call that went well. Data is the operation's own type.
type Reply struct {
	Data json.RawMessage `json:"data,omitempty"`
}

// Fail ends a call that did not. Exit is the exit code that the client returns, which the
// operation sets, and 0 where it sets none.
type Fail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Exit    int    `json:"exit,omitempty"`
}

// Error says what failed, as the client prints it.
func (f Fail) Error() string { return f.Message }

// Decode reads payload as one JSON value into v. It refuses a field that v lacks, so that two
// builds that differ fail loudly, and any text after the value. An empty payload leaves v alone.
func Decode(payload []byte, v any) error {
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("text after the JSON value")
	}
	return nil
}

// Call is a request with its arguments marshaled, ready to write as a TypeRequest frame.
func Call(op string, args any) ([]byte, error) {
	r := Request{Op: op}
	if args != nil {
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		r.Args = raw
	}
	return json.Marshal(r)
}
