package gitproxy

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
)

// The credentials that the drop-ins load from /etc/credstore.encrypted by name, as the secrets
// role seals them, and the binary that the service runs. systemd copies those it finds into
// runCredentials/UNIT as the service starts, and passes one it misses by.
const (
	GitHubAppKey   = "ws-github-app-private-key"
	ReviewAppKey   = "ws-github-review-app-private-key"
	GitTokens      = "ws-git-tokens"            //nolint:gosec // G101: a credential's name, no value
	credstore      = "/etc/credstore.encrypted" //nolint:gosec // G101: a directory's path, no value
	runCredentials = "/run/credentials"         //nolint:gosec // G101: a directory's path, no value
	binary         = "/usr/local/bin/ws"
)

// unitsDir holds the units' files and the drop-ins: every instance's two, the App's key and git's
// other tokens, and the reviewer guest's.
const (
	unitsDir       = "/etc/systemd/system"
	everyDropIn    = unitsDir + "/" + instancePrefix + dropInSuffix + "/" + GitHubAppKey + ".conf"
	tokensDropIn   = unitsDir + "/" + instancePrefix + dropInSuffix + "/" + GitTokens + ".conf"
	reviewConf     = ReviewAppKey + ".conf"
	instancePrefix = string(Sockets) + "@"
	dropInSuffix   = ".service.d"
	serviceUnit    = unitsDir + "/" + instancePrefix + ".service"
)

// AppKeyVar is the host's secret input that holds the GitHub App's private key, whole: its PEM has
// newlines. The secrets role seals it as GitHubAppKey.
const AppKeyVar = "WS_GITHUB_APP_PRIVATE_KEY"

// ReviewAppKeyVar is the host's secret input that holds the reviewer App's private key, whole.
const ReviewAppKeyVar = "WS_GITHUB_REVIEW_APP_PRIVATE_KEY"

// AppVar is the variable of the reviewer guest's drop-in that has its git proxy mint as the
// reviewer App, by its key alone. Its presence, not the key's, decides: every instance loads the
// author App's key, so a reviewer with an empty input would act as the author.
const (
	AppVar    = "WS_GIT_PROXY_APP"
	ReviewApp = "review"
)

// Allow is the variable of the tokens' drop-in that names the ranges each git proxy dials though
// private. They are the VPN's floors, where a server of git's may stand.
const Allow = "WS_GIT_PROXY_ALLOW"

// Credentials are the drop-ins that load the credentials. A reload of systemd follows where one
// changes, and a restart of each running git proxy that started before its files last changed.
// floors are the ranges that every git proxy dials for git's other servers. review is the guest of
// WS_REVIEW, or empty.
func Credentials(m effect.Machine, u effect.Units, guests []string, review string, floors []netip.Prefix) ([]resource.Resource, error) {
	header := file.Header("#") + "\n[Service]\n"
	var dirs, drops []resource.Resource
	// Each guest's git proxy watches every instance's drop-ins and its own instance's alone.
	owned, listed := map[string][]resource.Resource{}, map[string]bool{}
	// dropIn lists a drop-in after its directory, once, which no unit file of systemd's makes. A
	// path tells the directories apart, as == panics on the host's machine.
	dropIn := func(guest, p, lines string) {
		if d := path.Dir(p); !listed[d] {
			listed[d] = true
			dirs = append(dirs, file.Dir{M: m, Path: d, Mode: 0o755, CreateOnly: true})
		}
		r := file.File{M: m, Path: p, Mode: 0o644, Content: []byte(header + lines)}
		drops, owned[guest] = append(drops, r), append(owned[guest], r)
	}
	dropIn("", everyDropIn, "LoadCredentialEncrypted="+GitHubAppKey+"\n")
	dropIn("", tokensDropIn, tokensLines(floors))
	if review != "" {
		dropIn(review, instanceDropIn(review, reviewConf), "LoadCredentialEncrypted="+ReviewAppKey+"\nEnvironment="+AppVar+"="+ReviewApp+"\n")
	}
	held, err := m.ReadDir(unitsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	// The reviewer's drop-in stays in its guest's directory alone, so it moves with WS_REVIEW.
	for _, d := range held {
		name, ok := strings.CutPrefix(d, instancePrefix)
		if !ok {
			continue
		}
		if name, ok = strings.CutSuffix(name, dropInSuffix); ok && name != "" && name != review {
			r := file.Absent{M: m, Path: instanceDropIn(name, reviewConf)}
			drops, owned[name] = append(drops, r), append(owned[name], r)
		}
	}
	rs := append(slices.Concat(dirs, drops), systemd.DaemonReload{U: u, Watch: drops})
	for _, g := range guests {
		watched := []string{binary, everyDropIn, credstore + "/" + GitHubAppKey, serviceUnit, tokensDropIn, credstore + "/" + GitTokens}
		if g == review {
			watched = append(watched, instanceDropIn(g, reviewConf), credstore+"/"+ReviewAppKey)
		}
		watch := slices.Concat(owned[""], owned[g])
		rs = append(rs, staleGitProxy{m: m, u: u, service: Sockets.Service(g), files: watched, watch: watch})
	}
	return rs, nil
}

// instanceDropIn is the drop-in conf of the guest name's instance, which one guest alone holds.
func instanceDropIn(name, conf string) string {
	return unitsDir + "/" + instancePrefix + name + dropInSuffix + "/" + conf
}

// tokensLines load git's other tokens and let the git proxy reach the floors, by systemd's filter
// and by its own dialer. A host with no tokens seals none, and systemd passes the line by.
func tokensLines(floors []netip.Prefix) string {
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

// staleGitProxy restarts a running git proxy that started before one of its files last changed,
// or that holds a credential gone from the store. A drop-in that this run writes counts as
// changed, as its mtime moves after the plan.
type staleGitProxy struct {
	m       effect.Machine
	u       effect.Units
	service string
	files   []string
	watch   []resource.Resource
}

// Plan compares each file's mtime with the service's start, as systemd shows it.
func (s staleGitProxy) Plan(ctx context.Context) ([]resource.Change, error) {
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
		} else if gone, err := s.holds(f); err != nil {
			return nil, err
		} else if gone {
			return []resource.Change{restart{s.u, s.service, f + " went"}}, nil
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
			return []resource.Change{restart{s.u, s.service, held[i] + " changed"}}, nil
		}
	}
	return nil, nil
}

// holds reports whether the running service holds f, a credential of the store that is missing
// there now. Its copy outlives the sealed file, so a removed input would keep its token.
func (s staleGitProxy) holds(f string) (bool, error) {
	name, ok := strings.CutPrefix(f, credstore+"/")
	if !ok {
		return false, nil
	}
	_, err := s.m.Stat(path.Join(runCredentials, s.service, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// restart restarts a git proxy, whose files changed since it started: why says which and how.
type restart struct {
	u       effect.Units
	service string
	why     string
}

func (r restart) String() string {
	return fmt.Sprintf("restart %s, as %s since it started", r.service, r.why)
}

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, r.service) }
