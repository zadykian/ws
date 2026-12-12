package secrets

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
)

// ProfileProvider is the age provider of a server's own file. Its name differs from
// SharedProvider's, as fnox merges providers by name, and a profile's would replace the shared one.
const ProfileProvider = "host"

// ProfileFile is the file of the server hostname's own values, which fnox reads under the profile
// of that name.
func ProfileFile(hostname string) string {
	return "fnox." + hostname + ".toml"
}

// Files are the clone's fnox files by name: SharedFile and each profile's.
type Files map[string][]byte

// profileFileName matches a profile's file, and names its profile.
var profileFileName = regexp.MustCompile(`^fnox\.(.+)\.toml$`)

// isProfileFile says whether name is a profile's file. fnox.local.toml is fnox's local override of
// a checkout, which no server reads.
func isProfileFile(name string) bool {
	m := profileFileName.FindStringSubmatch(name)
	return m != nil && m[1] != "local"
}

// readFiles reads the fnox files at the top of the clone's directory dir.
func readFiles(m effect.Machine, dir string) (Files, error) {
	names, err := m.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot list the clone %s: %w", dir, err)
	}
	f := Files{}
	for _, name := range names {
		if name != SharedFile && !isProfileFile(name) {
			continue
		}
		data, err := m.ReadFile(path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", name, err)
		}
		f[name] = data
	}
	return f, nil
}

// writeFiles writes the files of f that names lists into the clone's directory dir. A profile's
// file that f lacks is one that a drop took, as a guest's, and goes: git add stages the removal.
func writeFiles(ctx context.Context, m effect.Machine, dir string, f Files, names []string) error {
	for _, name := range names {
		data, ok := f[name]
		if !ok {
			if !isProfileFile(name) {
				return fmt.Errorf("no file %s to write", name)
			}
			if _, err := m.Run(ctx, "rm", "-f", "--", path.Join(dir, name)); err != nil {
				return fmt.Errorf("cannot remove %s: %w", name, err)
			}
			continue
		}
		if err := m.WriteFile(path.Join(dir, name), data, 0o644); err != nil {
			return fmt.Errorf("cannot write %s: %w", name, err)
		}
	}
	return nil
}

// hostnameForm is one DNS label, which serves unchanged as a profile, a file's name, a label and a
// deploy key's title. The host's secrets task checks the same.
var hostnameForm = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CheckHostname refuses a hostname that names no profile: one that is not a DNS label, or that a
// recipient's label, the fleet's included, or fnox itself takes. fnox.local.toml is fnox's local
// override, and default its profile without -P.
func CheckHostname(h string) error {
	if !hostnameForm.MatchString(h) || slices.Contains([]string{NanoLabel, BackupLabel, FleetLabel, "local", "default"}, h) {
		return fmt.Errorf("the hostname %q names no profile: set a hostname of one label at ws, "+
			"lowercase letters, digits and -, other than %s, %s, %s, local and default", h, NanoLabel, BackupLabel, FleetLabel)
	}
	return nil
}

// reencrypt encrypts the values of each changed file of f again, to the recipients its table holds
// now. fnox.toml takes the shared provider, and a profile's file its own. A file of no value has
// nothing to encrypt, so fnox runs on none. fnox asks for the Nano's PIN and touch on the terminal.
func reencrypt(ctx context.Context, c *Clone, f Files, changed []string) error {
	for _, name := range changed {
		if _, ok := f[name]; !ok {
			continue
		}
		held, err := hasSecrets(f[name])
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", name, err)
		}
		if !held {
			continue
		}
		args := []string{"reencrypt", "-p", SharedProvider, "-f"}
		if m := profileFileName.FindStringSubmatch(name); m != nil {
			args = []string{"-P", m[1], "reencrypt", "-p", ProfileProvider, "-f"}
		}
		if err := c.FnoxPass(ctx, args...); err != nil {
			return fmt.Errorf("cannot encrypt the values of %s again: %w", name, err)
		}
	}
	return nil
}

// hasSecrets says whether a fnox file holds a secret, as fnox's reencrypt has nothing to do in one
// that holds none.
func hasSecrets(text []byte) (bool, error) {
	var conf struct {
		Secrets map[string]any `toml:"secrets"`
	}
	if err := toml.Unmarshal(text, &conf); err != nil {
		return false, err
	}
	return len(conf.Secrets) > 0, nil
}
