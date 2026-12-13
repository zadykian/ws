package secrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
)

const (
	// FleetCred is the sealed fleet key, which the secrets task opens beside the secrets key.
	FleetCred = KeyDir + "/fleet.cred"
	// FleetName is the fleet key's seal name, which a decrypt must give.
	FleetName = "ws-fleet-key"
	// FleetMax is the most bytes of identities that a seal takes: two lines are under 200.
	FleetMax = 4096
)

// errFleetInput never wraps the parser's error, which may quote the input.
var errFleetInput = errors.New("the fleet key takes one or two age identities, one a line, on standard input")

// parseFleet takes one or two identities, one a line: the one in use, and the one before it while
// a new one waits to land.
func parseFleet(in []byte) ([]*age.X25519Identity, error) {
	text := strings.TrimSuffix(string(in), "\n")
	if len(in) > FleetMax || text == "" {
		return nil, errFleetInput
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 2 {
		return nil, errFleetInput
	}
	ids := make([]*age.X25519Identity, 0, len(lines))
	for _, line := range lines {
		id, err := age.ParseX25519Identity(line)
		if err != nil {
			return nil, errFleetInput
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// SealFleet seals the identities in, as the Mac sends them, by the host's key and its TPM where it
// has one. It writes nothing where the sealed ones are the same, so a second enroll changes nothing.
func SealFleet(ctx context.Context, m effect.Machine, in []byte) (changed bool, err error) {
	ids, err := parseFleet(in)
	if err != nil {
		return false, err
	}
	if _, err := m.Stat(KeyDir); errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("no %s: run ws ubuntu host setup first", KeyDir)
	} else if err != nil {
		return false, err
	}
	var plain []byte
	for _, id := range ids {
		plain = append(plain, id.String()+"\n"...)
	}
	defer clear(plain)
	if _, err := m.RootAttrs(FleetCred); err == nil {
		// A cred that does not open is sealed anew, as the Mac sends the whole set.
		held, err := m.Run(ctx, "systemd-creds", "decrypt", "--name="+FleetName, "--newline=no", FleetCred, "-")
		same := err == nil && bytes.Equal(held, plain)
		clear(held)
		if same {
			return false, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	sealed, err := m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key="+kind.SealKey(m), "--name="+FleetName, "-", "-")
	if err != nil {
		return false, fmt.Errorf("cannot seal the fleet key: %w", err)
	}
	return true, m.WriteAtomic(FleetCred, sealed, effect.Attrs{Mode: credMode})
}
