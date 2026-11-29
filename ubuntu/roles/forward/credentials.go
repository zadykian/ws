package forward

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/engine/core/step"
)

// The credentials that the drop-ins load from /etc/credstore.encrypted by name, as the secrets
// role seals them, and the binary that the service runs.
const (
	GitHubToken = "ws-github-token"          //nolint:gosec // G101: a credential's name, no value
	GitTokens   = "ws-git-tokens"            //nolint:gosec // G101: a credential's name, no value
	credstore   = "/etc/credstore.encrypted" //nolint:gosec // G101: a directory's path, no value
	binary      = "/usr/local/bin/ws"
)

// The drop-ins: every instance's, and the one of the guest that reaches the VPN.
const (
	everyDropIn    = unitsDir + "/ws-forward@.service.d/" + GitHubToken + ".conf"
	privateConf    = GitTokens + ".conf"
	instancePrefix = "ws-forward@"
	dropInSuffix   = ".service.d"
	serviceUnit    = unitsDir + "/ws-forward@.service"
)

// Allow is the variable of the private guest's drop-in that names the ranges its forwarder dials
// though private: the VPN's floors.
const Allow = "WS_FORWARD_ALLOW"

// Credentials are the drop-ins that load the credentials, a reload of systemd where one changes,
// and a restart of each running forwarder that started before its files last changed. private is
// the guest that reaches the VPN, or empty, and floors are the ranges it dials there.
func Credentials(m effect.Machine, u effect.Units, guests []string, private string, floors []netip.Prefix) ([]resource.Resource, error) {
	header := file.Header("#") + "\n[Service]\n"
	var dirs, drops []resource.Resource
	// dropIn lists a drop-in after its directory, which no unit file of systemd's makes.
	dropIn := func(p, lines string) {
		dirs = append(dirs, file.Dir{M: m, Path: path.Dir(p), Mode: 0o755, CreateOnly: true})
		drops = append(drops, file.File{M: m, Path: p, Mode: 0o644, Content: []byte(header + lines)})
	}
	dropIn(everyDropIn, "LoadCredentialEncrypted="+GitHubToken+"\n")
	if private != "" {
		dropIn(privateDropIn(private), privateLines(floors))
	}
	held, err := m.ReadDir(unitsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, d := range held {
		name, ok := strings.CutPrefix(d, instancePrefix)
		if !ok {
			continue
		}
		if name, ok = strings.CutSuffix(name, dropInSuffix); ok && name != "" && name != private {
			drops = append(drops, file.Absent{M: m, Path: privateDropIn(name)})
		}
	}
	rs := append(slices.Concat(dirs, drops), systemd.DaemonReload{U: u, Watch: drops})
	for _, g := range guests {
		watched := []string{binary, everyDropIn, credstore + "/" + GitHubToken, serviceUnit}
		if g == private {
			watched = append(watched, privateDropIn(g), credstore+"/"+GitTokens)
		}
		rs = append(rs, staleForwarder{m: m, u: u, service: Service(g), files: watched, watch: drops})
	}
	return rs, nil
}

// privateDropIn is the drop-in of the guest name's instance that only the VPN's guest holds.
func privateDropIn(name string) string {
	return unitsDir + "/" + instancePrefix + name + dropInSuffix + "/" + privateConf
}

// privateLines load git's other tokens and let the forwarder reach the floors, by systemd's filter
// and by its own dialer.
func privateLines(floors []netip.Prefix) string {
	lines := "LoadCredentialEncrypted=" + GitTokens + "\n"
	if len(floors) == 0 {
		return lines
	}
	var ranges []string
	for _, f := range floors {
		ranges = append(ranges, f.String())
	}
	joined := strings.Join(ranges, " ")
	return lines + "IPAddressAllow=" + joined + "\nEnvironment=\"" + Allow + "=" + joined + "\"\n"
}

// staleForwarder restarts a running forwarder that started before one of its files last changed:
// a credential sealed anew, a drop-in, the service's unit or ws's binary. A missing file counts as none. A drop-in
// that this run writes counts too, as its mtime moves after the plan.
type staleForwarder struct {
	m       effect.Machine
	u       effect.Units
	service string
	files   []string
	watch   []resource.Resource
}

// Plan compares each file's mtime with the service's start, as systemd shows it.
func (s staleForwarder) Plan(ctx context.Context) ([]resource.Change, error) {
	st, err := s.u.State(ctx, s.service)
	if err != nil || !st.Active {
		return nil, err
	}
	for _, r := range s.watch {
		if cs, err := r.Plan(ctx); err != nil || len(cs) > 0 {
			return []resource.Change{restart{s.u, s.service, "a drop-in"}}, err
		}
	}
	out, err := s.m.Run(ctx, "systemctl", "show", "--timestamp=unix", "-P", "ActiveEnterTimestamp", s.service)
	if err != nil {
		return nil, err
	}
	start, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(string(out)), "@"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("the start of %s: %w", s.service, err)
	}
	var held []string
	for _, f := range s.files {
		if _, err := s.m.Stat(f); err == nil {
			held = append(held, f)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if len(held) == 0 {
		return nil, nil
	}
	out, err = s.m.Run(ctx, "stat", append([]string{"-L", "-c", "%Y"}, held...)...)
	if err != nil {
		return nil, err
	}
	mtimes := strings.Fields(string(out))
	if len(mtimes) != len(held) {
		return nil, fmt.Errorf("stat gave %d mtimes of %d files", len(mtimes), len(held))
	}
	// A file of the same second as the start counts as read, so that a second run restarts none.
	for i, line := range mtimes {
		if mtime, err := strconv.ParseInt(line, 10, 64); err != nil {
			return nil, fmt.Errorf("the mtime of %s: %w", held[i], err)
		} else if mtime > start {
			return []resource.Change{restart{s.u, s.service, held[i]}}, nil
		}
	}
	return nil, nil
}

// restart restarts a forwarder, whose files changed since it started.
type restart struct {
	u       effect.Units
	service string
	file    string
}

func (r restart) String() string {
	return fmt.Sprintf("restart %s, as %s changed since it started", r.service, r.file)
}

func (restart) Kind() step.ChangeKind { return step.Restart }

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, r.service) }
