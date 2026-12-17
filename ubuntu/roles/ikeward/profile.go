package ikeward

import (
	"context"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
)

// runDir is root's alone. The .sswan takes one fixed name there, as install names its own files by
// it, and a host runs one VPN.
const (
	runDir    = "/run/ikeward-profile"
	sswanName = "vpnclient.sswan"
)

// Profile is the VPN's client profile, as the run's env gives it: the .sswan, and the password of
// the .p12 in it, empty where it has none.
type Profile struct {
	Sswan    []byte
	Password string
}

// InRun reports whether the run's env, by lookup, sets SswanVar, as a run of the secrets task does.
func InRun(lookup func(string) (string, bool)) bool {
	_, set := lookup(SswanVar)
	return set
}

// ProfileFrom reads the profile from the run's env by lookup. set is InRun's answer.
func ProfileFrom(lookup func(string) (string, bool)) (p Profile, set bool) {
	if !InRun(lookup) {
		return Profile{}, false
	}
	sswan, _ := lookup(SswanVar)
	password, _ := lookup(PasswordVar)
	return Profile{Sswan: []byte(sswan), Password: password}, true
}

type profile struct {
	m     effect.Machine
	files Profile
}

func (p profile) present() bool { return len(p.files.Sswan) > 0 }

func (profile) sswan() string { return path.Join(runDir, sswanName) }

// with writes the .sswan, with no output of its name or bytes, and runs f. It removes the file
// whether f fails or not, with what a killed run left.
func (p profile) with(ctx context.Context, f func() error) error {
	files := []effect.SecretFile{{Name: sswanName, Data: p.files.Sswan}}
	return effect.WithSecretDir(ctx, p.m, runDir, files, f)
}
