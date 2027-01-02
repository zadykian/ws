package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// reach is how ws macos servers enroll and remove get to a host.
type reach struct {
	// name is the server that the command acts on.
	name string
	// ssh is the name that ssh logs in to the host itself by, host.NAME, and the alias of its key.
	ssh string
	// target is ssh's arguments to ssh.
	target []string
}

// reachOf returns how a command reaches the server s, by the Mac's ssh config. It refuses a server
// whose own file is refused.
func reachOf(s values.Server) (reach, error) {
	if err := s.FileErr(); err != nil {
		return reach{}, err
	}
	host := sshcfg.HostOf(s.Name)
	return reach{name: s.Name, ssh: host, target: []string{host}}, nil
}

// command returns ssh's arguments that run args at the host.
func (r reach) command(args ...string) []string {
	return append(append([]string(nil), r.target...), args...)
}

// checkHostname refuses a host whose hostname is not its server's name, by which the Mac finds the
// host's deploy key and its node of the tailnet.
func checkHostname(ctx context.Context, m effect.Machine, r reach) error {
	out, err := m.Run(ctx, "ssh", r.command("hostname")...)
	if err != nil {
		return fmt.Errorf("cannot read the hostname of %s by ssh: %w: enroll again once the host answers", r.name, err)
	}
	if hostname := strings.TrimSpace(string(out)); hostname != r.name {
		return fmt.Errorf("the hostname of %s is %q: run hostnamectl hostname %s on the host, then enroll again",
			r.name, hostname, r.name)
	}
	return nil
}

// deployKeyOf reads the host's deploy key by ssh, over the link that known_hosts trusts.
func deployKeyOf(ctx context.Context, m effect.Machine, r reach) (string, error) {
	text, err := hostFile(ctx, m, r, secrets.DeployPub)
	if err != nil {
		return "", err
	}
	key, err := secrets.DeployKeyOf(text)
	if err != nil {
		return "", fmt.Errorf("%s: %w: run ws ubuntu host setup there", r.name, err)
	}
	return key, nil
}

// hostFile reads file on the host by ssh. cat's exit 1 is a file that is not there, as ssh's own
// failure exits 255.
func hostFile(ctx context.Context, m effect.Machine, r reach, file string) ([]byte, error) {
	out, err := m.Run(ctx, "ssh", r.command("cat", file)...)
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, fmt.Errorf("%s holds no %s: run ws ubuntu host setup there first", r.name, file)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s of %s by ssh: %w: run the command again once the host answers", file, r.name, err)
	}
	return out, nil
}

// confirmDeploy asks before Deploy replaces deploy keys of the server name. It names each key that
// goes, with what a host that holds it loses.
func confirmDeploy(ctx context.Context, c *cobra.Command, terminal bool, name string, t secrets.Taking) error {
	var q strings.Builder
	_, _ = fmt.Fprintf(&q, "\nThe deploy key of %s replaces:\n\n", name)
	for _, d := range t.DeployKeys {
		if d.Key == t.DeployKey {
			_, _ = fmt.Fprintf(&q, "    - the deploy key %s goes, as it holds this host's key, which comes back "+
				"titled %s\n", d.Title, name)
		} else {
			_, _ = fmt.Fprintf(&q, "    - the deploy key %s, of another key, goes, and a host that still holds it "+
				"fetches the secrets no more\n", d.Title)
		}
	}
	_, _ = fmt.Fprint(&q, "\nA rebuilt or renamed host's older keys go so.\n"+
		"yes deletes them at GitHub, and any other answer changes nothing.\nMay they go?")
	return ask(ctx, c, terminal, q.String(), "the deploy key of "+name, "the older deploy keys stay",
		"nothing changed")
}

// ask puts question to the user, and gives an error for any answer but yes. It asks at a terminal
// alone, as an answer that a pipe gives is nobody's. what names the subject, no is what a no means,
// and left is what a refusal leaves, as "nothing changed".
func ask(ctx context.Context, c *cobra.Command, terminal bool, question, what, no, left string) error {
	if !terminal {
		return fmt.Errorf("no terminal to ask on about %s, so %s: run it at a terminal", what, left)
	}
	_, _ = fmt.Fprint(c.ErrOrStderr(), question+" (yes/no) [no]: ")
	answer, err := readLine(ctx, c.InOrStdin())
	if err != nil {
		return fmt.Errorf("no answer on %s, so %s: %w", what, left, err)
	}
	if answer != "yes" {
		return fmt.Errorf("%s, so %s", no, left)
	}
	return nil
}

// readLine reads a line of in, trimmed. It reads a byte at a time, so that the next question finds
// the next line.
func readLine(ctx context.Context, in io.Reader) (string, error) {
	return await(ctx, func() (string, error) {
		var line []byte
		b := make([]byte, 1)
		for {
			n, err := in.Read(b)
			if n == 1 && b[0] == '\n' {
				break
			}
			line = append(line, b[:n]...)
			if errors.Is(err, io.EOF) && len(line) > 0 {
				break
			}
			if err != nil {
				return "", err
			}
		}
		return strings.TrimSpace(string(line)), nil
	})
}

// await returns what read returns. ctx's end stops the wait, as a signal reaches ws as ctx's end
// alone, and read stays blocked past it until the process ends.
func await[T any](ctx context.Context, read func() (T, error)) (T, error) {
	type reply struct {
		got T
		err error
	}
	done := make(chan reply, 1)
	go func() {
		got, err := read()
		done <- reply{got, err}
	}()
	select {
	case r := <-done:
		return r.got, r.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}
