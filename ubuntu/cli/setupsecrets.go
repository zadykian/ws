package cli

import (
	"errors"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
)

// taskInputs are what the task secrets refuses to run without: the host's deploy key, sealed, and its
// .pub, which enroll registers. The plain bootstrap makes both. The fleet key comes from the Mac, so
// the task's own refusal names enroll where none stands.
var taskInputs = []string{"/var/lib/ws/keys/host/deploy.cred", "/var/lib/ws/keys/host/deploy.pub"}

// bootstraps says which of mise's runs setup takes: the plain bootstrap, the task secrets, or both
// in that order where the task's inputs are missing. The task runs on a host where withSecrets is
// set or the clone stands, so that a later run stays under them.
func bootstraps(m effect.Machine, side setupSide, withSecrets bool) (plain, task bool, err error) {
	if !side.host {
		return true, false, nil
	}
	if !withSecrets {
		_, err := m.Stat(cloneDir)
		switch {
		case err == nil:
			withSecrets = true
		case !errors.Is(err, fs.ErrNotExist):
			return false, false, err
		}
	}
	if !withSecrets {
		return true, false, nil
	}
	for _, input := range taskInputs {
		_, err := m.Stat(input)
		if errors.Is(err, fs.ErrNotExist) {
			return true, true, nil
		}
		if err != nil {
			return false, false, err
		}
	}
	return false, true, nil
}
