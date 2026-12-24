package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
)

// emptyInputs is where the host's last full run under the secrets lists the empty inputs that leave a
// part of it off. A line is an input's name, a tab and the part. No value is in it.
const emptyInputs = "/var/lib/ws/secrets-key/empty-inputs"

// partOff is a part of a host that a run left off, and the empty inputs that it takes.
type partOff struct {
	part   string
	inputs []string
}

// partsOff reads the parts that the last run left off on the host r, each once, in the list's order.
func partsOff(ctx context.Context, m effect.Machine, r reach) ([]partOff, error) {
	out, err := hostFile(ctx, m, r, emptyInputs)
	if err != nil {
		return nil, err
	}
	var off []partOff
	for line := range strings.Lines(string(out)) {
		input, part, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		i := slices.IndexFunc(off, func(p partOff) bool { return p.part == part })
		if i < 0 {
			off, i = append(off, partOff{part: part}), len(off)
		}
		off[i].inputs = append(off[i].inputs, input)
	}
	return off, nil
}

// reportOff returns a line for each part of off on the server name. The tailnet's part is an error in
// place of a line, as a host outside the tailnet is not enrolled.
func reportOff(name string, off []partOff) (lines []string, err error) {
	for _, p := range off {
		if slices.Contains(p.inputs, tailnet.AuthKeyVar) {
			err = errors.New(tailnet.AuthKeyVar + " is empty in the secrets, so the run joined " + name +
				" to no tailnet: set it by ubuntu/runbook.md#the-tailnet, then enroll again")
			continue
		}
		lines = append(lines, fmt.Sprintf("off on %s: %s, as the secrets hold no value of %s", name, p.part, strings.Join(p.inputs, ", ")))
	}
	return lines, err
}
