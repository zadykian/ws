package aptcache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
)

const (
	// AuthFile is the file that holds acng's admin password. acng reads every *.conf of its
	// directory in order, so this one follows the package's security.conf.
	AuthFile = "/etc/apt-cacher-ng/zzz_ws_auth.conf"
	// Group is the group of the package's user, which reads AuthFile.
	Group = "apt-cacher-ng"
	// Service is acng's unit, which reads AuthFile as it starts.
	Service = "apt-cacher-ng.service"

	authHeader = "# Written by github.com/zadykian/ws, which keeps the password it drew here.\n"
)

// Password is the step that writes AuthFile once, with the password of acng's admin. No one logs in
// with it: it shuts a client out of the report page, which expires and deletes the store, and the
// daily expiry reads it. The step draws it on the machine. Only root and acng's group read it.
func Password(m effect.Machine, u effect.Units) resource.Group {
	return resource.Group{Title: "apt-cacher-ng password", Parts: []resource.Resource{password{m, u}}}
}

type password struct {
	m effect.Machine
	u effect.Units
}

// gid reads the group's id, which the package's postinst makes.
func (p password) gid(ctx context.Context) (int, error) {
	out, err := p.m.Run(ctx, "getent", "group", Group)
	if err != nil {
		return 0, fmt.Errorf("the group %s is missing, which the apt:apt-cacher-ng package makes: %w", Group, err)
	}
	fields := strings.Split(strings.TrimSpace(string(out)), ":")
	if len(fields) != 4 {
		return 0, fmt.Errorf("getent group %s gave %q", Group, out)
	}
	return strconv.Atoi(fields[2])
}

type generate struct {
	password
	gid int
}

func (generate) String() string { return "generate the admin's password" }

func (generate) Kind() step.ChangeKind { return step.Write }

func (c generate) Apply(context.Context) error {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	conf := authHeader + "AdminAuth: ws:" + hex.EncodeToString(raw[:]) + "\n"
	return c.m.WriteAtomic(AuthFile, []byte(conf), effect.Attrs{UID: 0, GID: c.gid, Mode: 0o640})
}

// restart restarts acng, which reads AuthFile as it starts.
type restart struct{ password }

func (restart) String() string { return "restart " + Service + ", for the admin's password" }

func (restart) Kind() step.ChangeKind { return step.Restart }

// Forced makes the restart apply after a failed change, as a handler does.
func (restart) Forced() bool { return true }

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, Service) }

// Plan draws the password where AuthFile is missing, and keeps the content of one that is there,
// whatever it holds, but its owner, group and mode. Each change restarts acng.
func (p password) Plan(ctx context.Context) ([]resource.Change, error) {
	gid, err := p.gid(ctx)
	if err != nil {
		return nil, err
	}
	have, err := p.m.ReadRootFile(AuthFile)
	var cs []resource.Change
	switch {
	case errors.Is(err, fs.ErrNotExist):
		cs = []resource.Change{generate{p, gid}}
	case err != nil:
		return nil, err
	default:
		cs, err = file.File{M: p.m, Path: AuthFile, Content: have, GID: gid, Mode: 0o640, Secret: true}.Plan(ctx)
		if err != nil {
			return nil, err
		}
	}
	if len(cs) > 0 {
		cs = append(cs, restart{p})
	}
	return cs, nil
}
