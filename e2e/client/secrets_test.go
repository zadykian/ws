package client

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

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
