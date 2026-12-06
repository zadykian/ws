// Package tsclitest holds what the tests of the app's command line share: the key that a fake
// machine answers it by, and the status that it prints.
package tsclitest

import (
	"encoding/json"
	"strings"

	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli"
)

// Line is the key of a run of the app's command line with args in effecttest's Results, and its
// Calls hold "run " before it. tscli's own argv builds it, so a change there reaches each test.
func Line(args ...string) string {
	name, argv := tscli.Command(args...)
	return strings.Join(append([]string{name}, argv...), " ")
}

// StatusJSON is what status --json prints for s, marshalled from the type that ws reads it by.
func StatusJSON(s tailnet.Status) []byte {
	out, err := json.Marshal(s)
	if err != nil {
		panic(err) // the type holds nothing that fails to marshal
	}
	return out
}
