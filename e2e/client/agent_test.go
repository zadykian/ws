package client

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The Mac's locks in the tree in /opt/ws, which hold each tool's pin.
const locks = "/opt/ws/macos/mise"

// seward is the copy of seward that mise bootstrap makes, which its agent runs.
const seward = "/usr/local/bin/seward"

// waiting bounds each wait for an agent that launchd starts, seward's or gpg's.
const waiting = 30 * time.Second

// sewardAgent checks seward as mise bootstrap copied it: its agent must run that copy as mise's
// user service, and restart where the run copies a new seward. The runner is a virtual machine, so
// the keys are the user's own files in the file store.
func (m *mac) sewardAgent(t *testing.T) {
	ctx := t.Context()
	m.misesCopy(t, "seward", seward)
	pin, err := locked(locks, "github:zadykian/seward")
	e2e.Error(t, err)
	v := e2e.Run(ctx, seward, "--version")
	if err := v.Ended(); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(v.Text(), "seward "+pin); err != nil {
		e2e.Error(t, fmt.Errorf("seward --version: %w", err))
	}

	sock := m.home + "/.ssh/seward.sock"
	first, err := agentPid(ctx)
	e2e.Fatal(t, err)
	e2e.Error(t, runsCopy(ctx, first))
	e2e.Error(t, serves(ctx, sock))

	// A new pin gives mise a new seward, which the run copies and whose agent it restarts. Another
	// program in the copy's place, a new file as the unit writes one, stands for the old build.
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "install", "-o", "root", "-g", "wheel", "-m", "0755", "/usr/bin/true",
		"/usr/local/bin/.seward.ci").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "sudo", "mv", "-f", "/usr/local/bin/.seward.ci", seward).Exits(0))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap with another program in %s failed: %w", seward, err))
	}
	second, err := agentPid(ctx)
	e2e.Fatal(t, err)
	if second == first {
		e2e.Error(t, fmt.Errorf("the agent kept pid %s where the run copied a new seward", first))
	}
	if from, err := which(ctx, "seward"); err != nil {
		e2e.Error(t, err)
	} else if err := same(seward, from); err != nil {
		e2e.Error(t, fmt.Errorf("the bootstrap left %s unlike mise's: %w", seward, err))
	}
	e2e.Error(t, runsCopy(ctx, second))
	e2e.Error(t, serves(ctx, sock))

	m.storeKeys(t, sock)
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after the restart: %w", err))
	}
}

// misesCopy checks that the file is mise's copy of the tool, root's and 0755.
func (m *mac) misesCopy(t *testing.T, tool, file string) {
	t.Helper()
	ctx := t.Context()
	if from, err := which(ctx, tool); err != nil {
		e2e.Error(t, err)
	} else {
		e2e.Error(t, same(file, from))
	}
	e2e.Error(t, stats(ctx, file, "%Su:%Sg %Lp", "root:wheel 755"))
}

// agentPid waits for the pid that launchd gives seward's agent, mise's user service, and gives it.
func agentPid(ctx context.Context) (string, error) {
	service := "gui/" + strconv.Itoa(os.Getuid()) + "/dev.mise.seward"
	pid := ""
	err := e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		r := e2e.Run(ctx, "launchctl", "print", service)
		for line := range strings.Lines(r.Stdout) {
			if f := strings.Fields(line); len(f) > 2 && f[0] == "pid" {
				pid = f[2]
				return nil
			}
		}
		return fmt.Errorf("launchd gives %s no pid", service)
	})
	return pid, err
}

// runsCopy holds where the process maps seward's copy, by its inode. lsof keeps the path of a
// replaced file, so the inode alone names the build.
func runsCopy(ctx context.Context, pid string) error {
	inode := e2e.Run(ctx, "stat", "-f", "%i", seward)
	if err := inode.Exits(0); err != nil {
		return err
	}
	r := e2e.Run(ctx, "lsof", "-a", "-p", pid, "-d", "txt", "-F", "i")
	if err := r.Ended(); err != nil {
		return err
	}
	if !lineIn(r.Stdout, "i"+inode.Text()) {
		return fmt.Errorf("the agent's pid %s does not run %s: lsof prints %q", pid, seward, r.Stdout)
	}
	return nil
}

// serves waits for the agent's socket to answer ssh-add -L with 0 or 1. Exit 2 says that no agent
// answered, and 1 that it holds no key.
func serves(ctx context.Context, sock string) error {
	return e2e.Poll(ctx, waiting, e2e.Step, func(ctx context.Context) error {
		r := e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+sock, "ssh-add", "-L")
		if r.Code == 0 || r.Code == 1 {
			return nil
		}
		return fmt.Errorf("ssh-add -L on %s exits %d: no agent answers", sock, r.Code)
	})
}

// storeKeys checks each key in the file store, which the fact .VM chose on this runner.
func (m *mac) storeKeys(t *testing.T, sock string) {
	ctx := t.Context()
	list := e2e.Run(ctx, seward, "list")
	e2e.Error(t, list.Exits(0))
	agent := e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+sock, "ssh-add", "-L")
	e2e.Error(t, agent.Exits(0))
	user := e2e.Run(ctx, "id", "-un")
	e2e.Fatal(t, user.Exits(0))
	for _, name := range []string{"ws-auth", "ws-sign"} {
		if !slices.ContainsFunc(strings.Split(list.Stdout, "\n"), func(line string) bool {
			f := strings.Split(line, "\t")
			return len(f) > 3 && f[0] == name && f[3] == "file"
		}) {
			e2e.Error(t, fmt.Errorf("seward list names no %s with the store file: %s", name, list.Text()))
		}
		key := m.home + "/.ssh/" + name
		for _, f := range []struct{ file, mode string }{{key, "600"}, {key + ".pub", "644"}} {
			if err := stats(ctx, f.file, "%Su", user.Text()); err != nil {
				e2e.Error(t, fmt.Errorf("%s is not the user's: %w", f.file, err))
			}
			e2e.Error(t, stats(ctx, f.file, "%Lp", f.mode))
		}
		// An empty body would match every line, so the .pub must hold one.
		pub, _ := read(key + ".pub")
		var body string
		if f := strings.Fields(pub); len(f) > 1 {
			body = f[1]
		}
		if body == "" {
			e2e.Error(t, fmt.Errorf("%s.pub holds no key, or cannot be read", key))
		} else if !strings.Contains(agent.Stdout, body) {
			e2e.Error(t, fmt.Errorf("the agent on %s does not list %s", sock, name))
		}
	}
}

// secrets checks the secrets' tools that mise bootstrap copied into /usr/local/bin. A stand-in in
// place of each must give way to mise's at the next bootstrap. fnox must encrypt to a
// recipient of the Nano's kind with no YubiKey, by the link age-plugin-tag. An SSH key that is a recipient too must read it back, as a server's
// host key does.
func (m *mac) secrets(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	tools := []string{"fnox", "age-plugin-yubikey"}
	for _, tool := range tools {
		m.misesCopy(t, tool, "/usr/local/bin/"+tool)
	}
	// A stand-in of root's in place of each, as a copy there that differs.
	for _, tool := range tools {
		tee := e2e.Cmd{Args: []string{"sudo", "tee", "/usr/local/bin/" + tool}, Stdin: strings.NewReader("#!/bin/sh\n")}
		e2e.Fatal(t, tee.Run(ctx).Exits(0))
	}
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap over the stand-ins of fnox and age-plugin-yubikey failed: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after the stand-ins gave way: %w", err))
	}
	for _, tool := range tools {
		m.misesCopy(t, tool, "/usr/local/bin/"+tool)
	}
	for _, tool := range []string{"github:jdx/fnox", "age-plugin-yubikey"} {
		name := tool[strings.LastIndex(tool, "/")+1:]
		pin, err := locked(locks, tool)
		e2e.Error(t, err)
		v := e2e.Run(ctx, "/usr/local/bin/"+name, "--version")
		if err := v.Ended(); err != nil {
			e2e.Error(t, err)
		} else if err := e2e.Equal(v.Text(), name+" "+pin); err != nil {
			e2e.Error(t, fmt.Errorf("%s --version: %w", name, err))
		}
	}

	// A repository of one value. fnox reads fnox.toml from the directory it runs in, and its key
	// from FNOX_CONFIG_DIR where no FNOX_AGE_KEY_FILE names one: both stay in the case's own
	// directory.
	e2e.Fatal(t, e2e.Run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ws-ci", "-f", dir+"/host").Exits(0))
	pub, err := read(dir + "/host.pub")
	e2e.Fatal(t, err)
	recipient := strings.Join(strings.Fields(pub)[:min(2, len(strings.Fields(pub)))], " ")
	config := "root = true\nif_missing = \"error\"\n\n[providers.age]\ntype = \"age\"\n\n" +
		"[providers.age.recipients]\n" +
		"nano = \"age1tag1qwe0kafsjrar4txm6heqnhpfuggzr0gvznz7fvygxrlq90u5mq2pysxtw6h\"\n" +
		"ws-ci = \"" + recipient + "\"\n"
	e2e.Fatal(t, os.WriteFile(dir+"/fnox.toml", []byte(config), 0o600))
	env := []string{"env", "-u", "FNOX_AGE_KEY", "FNOX_CONFIG_DIR=" + dir + "/config",
		"PATH=/usr/local/bin:" + os.Getenv("PATH")}
	set := e2e.Cmd{Args: append(slices.Clone(env), "fnox", "set", "A", "--provider", "age"), Dir: dir,
		Stdin: strings.NewReader("v")}
	if err := set.Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("fnox cannot encrypt a value to the Nano's recipient and the SSH key: %w", err))
		return
	}
	get := e2e.Cmd{Args: append(slices.Clone(env), "FNOX_AGE_KEY_FILE="+dir+"/host", "fnox", "get", "A"), Dir: dir}.Run(ctx)
	if err := get.Ended(); err != nil {
		e2e.Error(t, err)
	} else if err := e2e.Equal(get.Text(), "v"); err != nil {
		e2e.Error(t, fmt.Errorf("fnox cannot read the value back by the SSH key: %w", err))
	}
}

// sshKeys runs ws macos ssh keygen, list and remove, which hand the call to seward, on a scratch
// key in the file store.
func (m *mac) sshKeys(t *testing.T) {
	ctx := t.Context()
	name := "ws-case-59"
	key := m.home + "/.ssh/" + name
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, ws, "macos", "ssh", "remove", name, "--yes")
	})
	e2e.Fatal(t, shown(ctx, ws, "macos", "ssh", "keygen", name, "--store", "file").Exits(0))
	if !isFile(key) || !isFile(key+".pub") {
		e2e.Error(t, fmt.Errorf("keygen left no %s and %s.pub", key, key))
	}
	listed := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `\t.*\tfile$`)
	if r := e2e.Run(ctx, ws, "macos", "ssh", "list"); r.Exits(0) != nil {
		e2e.Error(t, r.Exits(0))
	} else if !listed.MatchString(r.Stdout) {
		e2e.Error(t, fmt.Errorf("list shows no %s with the store file:\n%s", name, r.Stdout))
	}
	if err := e2e.Run(ctx, ws, "macos", "ssh", "remove", name).Exits(2); err != nil {
		e2e.Error(t, fmt.Errorf("remove with no terminal and no --yes: %w", err))
	}
	if !isFile(key) || !isFile(key+".pub") {
		e2e.Error(t, fmt.Errorf("a refused remove deleted a file of %s", name))
	}
	e2e.Fatal(t, shown(ctx, ws, "macos", "ssh", "remove", name, "--yes").Exits(0))
	if exists(key) || exists(key+".pub") {
		e2e.Error(t, fmt.Errorf("remove --yes left a file of %s", name))
	}
}

// isFile holds where the path names a regular file, as test -f does.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// exists holds where the path names a file, as test -e does.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
