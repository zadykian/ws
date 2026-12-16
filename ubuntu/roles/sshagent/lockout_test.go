package sshagent

import "testing"

// getcap is tpm2_getcap properties-variable's opening, of a TPM whose lockoutAuth is set.
const getcap = `TPM2_PT_PERMANENT:
  ownerAuthSet:              0
  endorsementAuthSet:        0
  lockoutAuthSet:            1
  reserved1:                 0
  disableClear:              0
  inLockout:                 0
  tpmGeneratedEPS:           0
  reserved2:                 0
TPM2_PT_STARTUP_CLEAR:
  phEnable:                  1
`

func TestLockoutSetReadsTheFlagUnderPermanent(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		getcap: true,
		"TPM2_PT_PERMANENT:\n  lockoutAuthSet:            0\n": false,
	} {
		if got, err := LockoutSet([]byte(text)); err != nil || got != want {
			t.Errorf("LockoutSet(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
}

func TestLockoutSetRefusesAnotherText(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"",
		"TPM2_PT_STARTUP_CLEAR:\n  lockoutAuthSet:            1\n",
		"TPM2_PT_PERMANENT:\n  lockoutAuthSet:            yes\n",
	} {
		if _, err := LockoutSet([]byte(text)); err == nil {
			t.Errorf("LockoutSet(%q) passed, want an error", text)
		}
	}
}
