package ssh

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
)

// userConfig is ~/.ssh/config as the facts' check reads it.
type userConfig struct {
	Exists bool
	Text   string
	// IncludeLine is the line of its Include of /etc/ws/ssh_config, or 0.
	IncludeLine int
}

// validate stops where ssh refuses the new /etc/ws/ssh_config, alone or as ssh will read it after
// the run. It checks the new file first, then ~/.ssh/config, then the system's file.
// ~/.ssh/config's Include of /etc/ws/ssh_config is left out, as it would read the file that the run
// replaces. It writes its files in a directory of its own, and removes it. ssh -G asks for no
// terminal by -T: with no command and no terminal on stdin, ssh prints that it gives none.
func validate(ctx context.Context, m effect.Machine, home string, u userConfig, hosts []sshcfg.Host, text []byte) error {
	out, err := m.Run(ctx, "mktemp", "-d")
	if err != nil {
		return fmt.Errorf("cannot make a scratch directory: %w", err)
	}
	dir := strings.TrimSpace(string(out))
	defer func() { _, _ = m.Run(ctx, "rm", "-rf", dir) }()
	next := dir + "/new"
	if err := m.WriteFile(next, text, 0o600); err != nil {
		return fmt.Errorf("cannot write %s: %w", next, err)
	}
	for _, h := range hosts {
		if err := probe(ctx, m, next, h, func(err error) error {
			return fmt.Errorf("ssh refuses the config it would write, as %s", stderrOf(err))
		}); err != nil {
			return err
		}
	}
	whole := "Include \"" + next + "\"\n"
	user := dir + "/user"
	if u.Exists {
		lines := strings.Split(u.Text, "\n")
		if n := u.IncludeLine; n > 0 && n <= len(lines) {
			lines[n-1] = ""
		}
		if err := m.WriteFile(user, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			return fmt.Errorf("cannot write %s: %w", user, err)
		}
		whole += "Match all\nInclude \"" + user + "\"\n"
	}
	if _, err := m.Stat("/etc/ssh/ssh_config"); !errors.Is(err, fs.ErrNotExist) {
		whole += "Match all\nInclude /etc/ssh/ssh_config\n"
	}
	all := dir + "/whole"
	if err := m.WriteFile(all, []byte(whole), 0o600); err != nil {
		return fmt.Errorf("cannot write %s: %w", all, err)
	}
	for _, h := range hosts {
		if err := probe(ctx, m, all, h, func(err error) error { return refusedWhole(err, user, home) }); err != nil {
			return err
		}
	}
	return nil
}

// refusedWhole words the refusal of ssh when it reads ~/.ssh/config after the new file.
func refusedWhole(err error, user, home string) error {
	e := strings.ReplaceAll(stderrOf(err), user, home+"/.ssh/config")
	switch {
	case strings.Contains(e, sshcfg.File):
		return fmt.Errorf("ssh refuses /etc/ws/ssh_config, which ~/.ssh/config also reads, as %s: "+
			"remove that Include, and run mise -C /opt/ws/macos bootstrap again", e)
	case strings.Contains(e, "Bad configuration option"):
		return fmt.Errorf("ssh refuses ~/.ssh/config read after the new /etc/ws/ssh_config, as %s: "+
			"put the IgnoreUnknown that a file it includes needs in ~/.ssh/config too", e)
	}
	return fmt.Errorf("ssh refuses ~/.ssh/config read after the new /etc/ws/ssh_config, as %s", e)
}

// probe reads h, its server's name and one guest of h by ssh -G in the config file, and checks
// each against h's blocks. refused words a failure of ssh. ssh -G runs the Match's nc, so it reads
// h at the address that now answers.
func probe(ctx context.Context, m effect.Machine, config string, h sshcfg.Host, refused func(error) error) error {
	for _, name := range []string{sshcfg.HostOf(h.Name), h.Name, "probe." + h.Name} {
		out, err := m.Run(ctx, "ssh", "-T", "-G", "-F", config, name)
		if err != nil {
			return refused(err)
		}
		if err := readsAs(h, name, out); err != nil {
			return err
		}
	}
	return nil
}

// readsAs checks the output of ssh -G for name against h's blocks. The host reads at its tailnet
// address on port 22 or at its fallback and port, never at another, and with no jump. The server's
// name reads as its guest main, and each guest through the host. All log in as root. A key that
// ssh does not print is not checked.
func readsAs(h sshcfg.Host, name string, out []byte) error {
	got := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		key, val, _ := strings.Cut(l, " ")
		got[key] = strings.TrimSpace(val)
	}
	host, main := sshcfg.HostOf(h.Name), sshcfg.MainGuest+"."+h.Name
	switch {
	case got["user"] != "" && got["user"] != sshcfg.User:
		return readsWrong(h, name, "user "+got["user"], "sets "+sshcfg.User)
	case name == host && got["hostname"] != "" && !slices.Contains(ends(h), got["hostname"]+":"+got["port"]):
		return readsWrong(h, name, "hostname "+got["hostname"]+" port "+got["port"],
			"sets "+strings.Join(ends(h), " or "))
	case name == host && got["proxyjump"] != "" && got["proxyjump"] != "none":
		return readsWrong(h, name, "proxyjump "+got["proxyjump"], "sets no proxyjump")
	case name != host && got["proxyjump"] != host:
		return readsWrong(h, name, "proxyjump "+got["proxyjump"], "sets proxyjump "+host)
	case name == h.Name && got["hostname"] != "" && got["hostname"] != main:
		return readsWrong(h, name, "hostname "+got["hostname"], "sets hostname "+main)
	case name != host && name != h.Name && got["hostname"] != "" && got["hostname"] != name:
		return readsWrong(h, name, "hostname "+got["hostname"], "sets no hostname, so ssh reads "+name)
	}
	return nil
}

// ends are the HOSTNAME:PORT that ssh may read h at: its tailnet address, where it has one, and
// its fallback, in the lower case that ssh -G prints.
func ends(h sshcfg.Host) []string {
	var out []string
	if h.Tailnet.IsValid() {
		out = append(out, h.Tailnet.String()+":22")
	}
	return append(out, strings.ToLower(h.Fallback)+":"+strconv.Itoa(h.Port))
}

// readsWrong words ssh's reading of name that differs from what /etc/ws/ssh_config sets.
func readsWrong(h sshcfg.Host, name, read, sets string) error {
	return fmt.Errorf("ssh reads %s as %s: /etc/ws/ssh_config %s for %s, which another file of ssh's changes",
		name, read, sets, h.Name)
}

// stderrOf is the text of a failed command's error, which holds its standard error.
func stderrOf(err error) string {
	_, msg, _ := strings.Cut(err.Error(), ": exit status")
	_, msg, found := strings.Cut(msg, ": ")
	if !found {
		return err.Error()
	}
	return msg
}
