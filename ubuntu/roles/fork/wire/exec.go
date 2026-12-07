package wire

import (
	"encoding/binary"
	"fmt"
)

// OpExec is the operation that runs a command in a fork below the caller, and starts a stopped
// fork first.
const OpExec = "exec"

// The frames of an exec, after its request. The client sends In, InEnd and Size; the service sends
// Started once the fork's boot is over, then Out and Err, and ends with a Reply of ExecReply.
const (
	// TypeIn is bytes of the command's standard input, MaxData at most.
	TypeIn Type = 0x10
	// TypeInEnd closes the command's standard input.
	TypeInEnd Type = 0x11
	// TypeSize is the terminal's new size, as SizePayload writes it.
	TypeSize Type = 0x12
	// TypeStarted says the fork runs and the command starts, so the client may set its terminal raw.
	TypeStarted Type = 0x13
	// TypeOut is bytes of the command's standard output, or of its terminal.
	TypeOut Type = 0x14
	// TypeErr is bytes of the command's standard error. A command on a terminal sends none.
	TypeErr Type = 0x15
	// TypeEnded says the command ended where the fork's removal follows, so that the client gives its
	// terminal back while the Reply waits on the removal.
	TypeEnded Type = 0x16
)

// MaxArgv bounds the words of an exec's command.
const MaxArgv = 256

// ExecRequest is exec's arguments. Name is the fork, or the label of one below the caller. Argv is
// the command, empty for root's login shell. Dir is where it starts, empty for root's home. Term is
// the client's TERM, empty for none. TTY asks for one pseudo-terminal of Rows and Cols. Remove
// removes the fork once the command ends.
type ExecRequest struct {
	Name   string   `json:"name"`
	Argv   []string `json:"argv,omitempty"`
	Dir    string   `json:"dir,omitempty"`
	Term   string   `json:"term,omitempty"`
	TTY    bool     `json:"tty,omitempty"`
	Rows   uint16   `json:"rows,omitempty"`
	Cols   uint16   `json:"cols,omitempty"`
	Remove bool     `json:"remove,omitempty"`
}

// ExecReply is exec's reply: the command's exit code, which the client exits with.
type ExecReply struct {
	Exit int `json:"exit"`
}

// SizePayload is a TypeSize frame's payload: rows, then columns, each two bytes, big-endian.
func SizePayload(rows, cols uint16) []byte {
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, rows), cols)
}

// ParseSize reads a TypeSize frame's payload.
func ParseSize(payload []byte) (rows, cols uint16, err error) {
	if len(payload) != 4 {
		return 0, 0, fmt.Errorf("a size of %d bytes, not 4", len(payload))
	}
	return binary.BigEndian.Uint16(payload), binary.BigEndian.Uint16(payload[2:]), nil
}
