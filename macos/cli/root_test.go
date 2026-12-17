package cli

import (
	"strings"
	"testing"
)

func TestMacHelpAndErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		args       []string
		wantStatus int
		wantOut    string
		wantErr    string
	}{
		{"no command", []string{"macos"}, 0, "Available Commands:", ""},
		{"help", []string{"macos", "-h"}, 0, "Available Commands:", ""},
		{"unknown", []string{"macos", "nope"}, 2, "", "ws macos: unknown command \"nope\" for \"ws macos\"\nRun 'ws macos --help' for usage.\n"},
		{"tunnel dropped", []string{"macos", "tunnel", "status"}, 2, "", "ws macos: unknown command \"tunnel\""},
		{"resolver dropped", []string{"macos", "resolver", "x"}, 2, "", "ws macos: unknown command \"resolver\""},
		{"networks dropped", []string{"macos", "networks"}, 2, "", "ws macos: unknown command \"networks\""},
		{"values print two files", []string{"macos", "values", "print", "a", "b"}, 2, "", "ws macos values print: accepts at most 1 arg(s), received 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, stdout, stderr := runWs(fakeProcess(), tc.args...)
			if status != tc.wantStatus || !strings.Contains(stdout, tc.wantOut) || !strings.Contains(stderr, tc.wantErr) {
				t.Errorf("status = %d, stdout = %q, stderr = %q; want %d, %q, %q", status, stdout, stderr, tc.wantStatus, tc.wantOut, tc.wantErr)
			}
		})
	}
}
