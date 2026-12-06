package ikeward

import (
	"context"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/ikewardinstall"
)

// runDir is where the profile's files go for one run: in /run, where only root may enter. They keep
// their names, which name the files that install writes.
const runDir = "/run/ikeward-profile"

// Profile is the VPN's client profile, as the run's env gives it: the two files ikeward reads, and
// the .p12's password, empty where it has none.
type Profile struct {
	P12, Sswan []byte
	Password   string
}

// InRun reports whether the run's env, by lookup, sets either file's variable. A run of the
// secrets task sets them, from ikeward's mise.secrets.toml. A run without them leaves the VPN alone.
func InRun(lookup func(string) (string, bool)) bool {
	_, p12Set := lookup(ikewardinstall.P12Var)
	_, sswanSet := lookup(ikewardinstall.SswanVar)
	return p12Set || sswanSet
}

// ProfileFrom reads the profile from the run's env by lookup. set is InRun's answer. An error
// names the variable alone, never its value.
func ProfileFrom(lookup func(string) (string, bool)) (p Profile, set bool, err error) {
	if !InRun(lookup) {
		return Profile{}, false, nil
	}
	p12, _ := lookup(ikewardinstall.P12Var)
	sswan, _ := lookup(ikewardinstall.SswanVar)
	if p.P12, err = ikewardinstall.DecodeP12(p12); err != nil {
		return Profile{}, true, err
	}
	p.Sswan = []byte(sswan)
	p.Password, _ = lookup(ikewardinstall.PasswordVar)
	return p, true, nil
}

// profile is the profile's files, and the names they are written under.
type profile struct {
	m     effect.Machine
	name  string // the profile's path less the extension
	files Profile
}

// present reports whether the run gives both files.
func (p profile) present() bool { return len(p.files.P12) > 0 && len(p.files.Sswan) > 0 }

// base is the path of the written files, less the extension.
func (p profile) base() string { return path.Join(runDir, path.Base(p.name)) }

// with writes the files, with no output of their names or bytes, and runs f. It removes them
// whether f fails or not, even those a run killed before left in the directory.
func (p profile) with(ctx context.Context, f func() error) error {
	name := path.Base(p.name)
	files := []effect.SecretFile{{Name: name + ".p12", Data: p.files.P12}, {Name: name + ".sswan", Data: p.files.Sswan}}
	return effect.WithSecretDir(ctx, p.m, runDir, files, f)
}
