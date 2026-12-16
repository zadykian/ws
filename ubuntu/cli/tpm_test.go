package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/sshagent"
)

// runLockout runs ws ubuntu host tpm lockout on m, and returns its standard output and error.
func runLockout(m *effecttest.Machine) (string, error) {
	c := newTPMCmd(enginecli.Env{Machine: m})
	var out bytes.Buffer
	c.SetArgs([]string{"lockout"})
	c.SetOut(&out)
	c.SetErr(&out)
	err := c.Execute()
	return out.String(), err
}

func TestTPMLockoutSaysTheRunbooksStepAndPasses(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]effecttest.Result{
		"unset":     {Out: []byte("TPM2_PT_PERMANENT:\n  lockoutAuthSet:            0\n")},
		"no answer": {Err: errors.New("tpm2_getcap: exit status 1")},
	} {
		m := effecttest.NewMachine()
		m.Results["tpm2_getcap properties-variable"] = result
		out, err := runLockout(m)
		if err != nil || !strings.Contains(out, sshagent.LockoutStep) {
			t.Errorf("%s: %q, %v; want the step, and a pass", name, out, err)
		}
	}
}

func TestTPMLockoutSaysNothingWhereItIsSet(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["tpm2_getcap properties-variable"] = effecttest.Result{Out: []byte("TPM2_PT_PERMANENT:\n  lockoutAuthSet:            1\n")}
	if out, err := runLockout(m); err != nil || out != "" {
		t.Errorf("lockout = %q, %v; want nothing", out, err)
	}
}
