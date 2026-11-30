package sshagent

import (
	"errors"
	"fmt"
	"strings"
)

// LockoutStep is what the maintainer does where the TPM's lockoutAuth is unset: anyone who is root
// may then clear the TPM, and every key in it with it.
const LockoutStep = "the TPM's lockoutAuth is unset, so root may clear the TPM and its keys: " +
	"set it as ubuntu/runbook.md#the-tpms-lockout says"

// LockoutSet reads lockoutAuthSet under TPM2_PT_PERMANENT, from tpm2_getcap properties-variable.
func LockoutSet(text []byte) (bool, error) {
	permanent := false
	for line := range strings.Lines(string(text)) {
		if !strings.HasPrefix(line, " ") {
			permanent = strings.TrimSpace(line) == "TPM2_PT_PERMANENT:"
			continue
		}
		name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !permanent || !ok || name != "lockoutAuthSet" {
			continue
		}
		switch strings.TrimSpace(value) {
		case "1":
			return true, nil
		case "0":
			return false, nil
		}
		return false, fmt.Errorf("lockoutAuthSet is %q, want 1 or 0", strings.TrimSpace(value))
	}
	return false, errors.New("tpm2_getcap gave no lockoutAuthSet under TPM2_PT_PERMANENT")
}
