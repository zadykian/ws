package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshkey"
)

// The STORE of each key that list shows: a file of root's, or the host's agent, which serves a
// guest's key that the host holds. The Mac's seward fills the same column.
const (
	sshStore  = "file"
	hostStore = "host"
)

// agentTimeout bounds the dial of the host's agent and its answer, so that a hung agent fails the
// line and not the list.
const agentTimeout = 5 * time.Second

// newSSHListCmd returns ws ubuntu ssh list, which asks the host's agent at agentSocket for the key
// of a .pub that has no key file beside it.
func newSSHListCmd(p enginecli.Env, agentSocket string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list the keys of root's ~/.ssh, a line each of NAME, TYPE, FINGERPRINT and STORE",
		Long: "A guest's key that the host's agent holds has the STORE host. A key that ws cannot read gets " +
			"-, - and error, its reason goes to stderr, and list exits 1 once it has listed every key. It refuses " +
			"a link at /root/.ssh.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			names, err := sshKeyNames(p.Machine)
			if err != nil {
				return err
			}
			failed := false
			for _, name := range names {
				line, err := sshLine(c.Context(), p.Machine, name, agentSocket)
				if err != nil {
					failed = true
					_, _ = fmt.Fprintf(c.OutOrStdout(), "%s\t-\t-\terror\n", name)
					_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s: %s: %v\n", c.CommandPath(), name, err)
					continue
				}
				_, _ = fmt.Fprintln(c.OutOrStdout(), line)
			}
			if failed {
				return engine.ExitStatus{Code: 1}
			}
			return nil
		},
	}
}

// sshKeyNames returns the name of each .pub in ~/.ssh that the rule allows. A directory that is
// missing holds none.
func sshKeyNames(m effect.Machine) ([]string, error) {
	dir := rootUser.Home + "/" + sshDir
	info, err := m.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Link != "" {
		return nil, fmt.Errorf("%s is a link to %s: replace it with the directory itself", dir, info.Link)
	}
	files, err := m.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f, ".pub"); ok && sshkey.Check(name) == nil {
			names = append(names, name)
		}
	}
	return names, nil
}

// sshLine returns the line of the key NAME, or the reason why its files are no key. A .pub alone
// is the host's key where the host's agent at agentSocket lists it.
func sshLine(ctx context.Context, m effect.Machine, name, agentSocket string) (string, error) {
	pub, found, err := sshFile(m, name+".pub")
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("the .pub is gone")
	}
	key, found, err := sshFile(m, name)
	if err != nil {
		return "", err
	}
	public, _, _, _, parseErr := ssh.ParseAuthorizedKey(pub)
	store := sshStore
	switch {
	case !found && parseErr != nil:
		return "", fmt.Errorf("no key %s beside the .pub", name)
	case !found:
		err := inHostAgent(ctx, agentSocket, public)
		if errors.Is(err, errNoHostAgent) {
			return "", fmt.Errorf("no key %s beside the .pub", name)
		}
		if err != nil {
			return "", fmt.Errorf("no key %s beside the .pub, %w", name, err)
		}
		store = hostStore
	case !isPrivateKey(key):
		return "", fmt.Errorf("%s is no OpenSSH private key", name)
	case parseErr != nil:
		return "", fmt.Errorf("the .pub holds no public key: %w", parseErr)
	}
	return strings.Join([]string{name, public.Type(), ssh.FingerprintSHA256(public), store}, "\t"), nil
}

// errNoHostAgent is a machine with no host's agent, as a host is: the reason of a file alone
// stands.
var errNoHostAgent = errors.New("no host's agent")

// inHostAgent returns nil where the agent at socket lists key. Its other errors extend the reason
// of a missing file.
func inHostAgent(ctx context.Context, socket string, key ssh.PublicKey) error {
	ctx, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if errors.Is(err, fs.ErrNotExist) {
		return errNoHostAgent
	}
	if err != nil {
		return fmt.Errorf("and the host's agent at %s: %w", socket, err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(agentTimeout))
	keys, err := agent.NewClient(conn).List()
	if err != nil {
		return fmt.Errorf("and the host's agent at %s: %w", socket, err)
	}
	for _, k := range keys {
		if bytes.Equal(k.Marshal(), key.Marshal()) {
			return nil
		}
	}
	return fmt.Errorf("nor in the host's agent at %s", socket)
}
