// Package caddy is the host's Caddy: its binary, built with the modules that the package's lacks.
package caddy

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/apt"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/setup"
)

const (
	// Binary is Caddy as its unit runs it, the one that xcaddy builds.
	Binary = "/usr/bin/caddy"
	// Stock is where dpkg keeps the package's own binary, by the diversion that ws adds.
	Stock = Binary + ".deb"
	// coreModule is Caddy itself among the modules of a build.
	coreModule = "github.com/caddyserver/caddy/v2"
	// buildParent holds a build's temporary files, 2 GB of them: /tmp is in memory.
	buildParent = "/var/tmp"
	// BuildCaches holds Go's module and build caches across builds, root's alone, as a cached
	// build's output is trusted as it stands.
	BuildCaches = "/var/cache/ws/caddy-build"
)

// modulesText pins the modules that the package's Caddy lacks, each MODULE@VERSION on a line of
// its own. make pins bumps them there.
//
//go:embed files/modules.txt
var modulesText string

// Build is Caddy's binary, built with the modules of files/modules.txt in place of the package's.
// tree is the directory whose mise config pins Go and xcaddy.
func Build(m effect.Machine, tree string) []resource.Resource {
	return []resource.Resource{
		file.Dir{M: m, Path: BuildCaches, Mode: 0o700},
		build{m: m, tree: tree, modules: strings.Fields(modulesText)},
	}
}

// build takes the package's version of Caddy, so that one pin names both. The binary names its
// own versions, so no stamp stands beside it.
type build struct {
	m       effect.Machine
	tree    string
	modules []string
}

func (b build) Plan(ctx context.Context) ([]resource.Change, error) {
	states, err := apt.PackageStates(ctx, b.m, "caddy")
	if err != nil {
		return nil, err
	}
	pkg := states["caddy"]
	if !pkg.Installed() {
		return nil, errors.New("the package caddy is not installed: ws ubuntu host setup installs it")
	}
	goBin, err := b.tool(ctx, "go")
	if err != nil {
		return nil, err
	}
	out, err := b.m.Run(ctx, "env", "GOENV=off", "GOTOOLCHAIN=local", goBin, "env", "GOVERSION")
	if err != nil {
		return nil, err
	}
	c := buildCaddy{b: b, version: "v" + pkg.Version, goBin: goBin, goVersion: strings.TrimSpace(string(out))}
	out, err = b.m.Run(ctx, "dpkg-divert", "--truename", Binary)
	if err != nil {
		return nil, err
	}
	switch at := strings.TrimSpace(string(out)); at {
	case Binary:
		c.due = "the package's own stands there"
	case Stock:
		c.diverted = true
		c.due = c.lacks(ctx, Binary)
	default:
		return nil, fmt.Errorf("%s is diverted to %s, and not by ws: move any file at %s away, then run dpkg-divert --rename --remove %s", Binary, at, Binary, Binary)
	}
	if c.due == "" {
		return nil, nil
	}
	return []resource.Change{c}, nil
}

// tool returns the path of a program that mise installed for the tree.
func (b build) tool(ctx context.Context, name string) (string, error) {
	out, err := b.m.Run(ctx, setup.MisePath, "-C", b.tree, "which", name)
	return strings.TrimSpace(string(out)), err
}

// buildCaddy builds the binary in a directory of its own, checks it, and puts it in place. It
// diverts the package's once the new one stands built, so a failed build changes nothing.
type buildCaddy struct {
	b                         build
	version, goBin, goVersion string
	diverted                  bool
	// due is why the binary in place is not the build.
	due string
}

func (c buildCaddy) String() string {
	return "build Caddy " + c.version + " by xcaddy as " + Binary + " with " + strings.Join(c.b.modules, " and ") + ": " + c.due
}

func (c buildCaddy) Apply(ctx context.Context) error {
	m := c.b.m
	xcaddy, err := c.b.tool(ctx, "xcaddy")
	if err != nil {
		return err
	}
	made, err := m.Run(ctx, "mktemp", "-d", "-p", buildParent, "ws-caddy.XXXXXXXXXX")
	if err != nil {
		return err
	}
	dir := strings.TrimSpace(string(made))
	defer func() { _, _ = m.RunRoot(context.WithoutCancel(ctx), "rm", "-rf", "--", dir) }()
	if err := m.Mkdir(dir+"/tmp", 0o700); err != nil {
		return err
	}
	built := dir + "/caddy"
	args := append(append([]string{"-i"}, c.env(dir)...), xcaddy, "build", c.version, "--output", built)
	for _, mod := range c.b.modules {
		args = append(args, "--with", mod)
	}
	if err := m.PassInput(ctx, nil, "env", args...); err != nil {
		return fmt.Errorf("building Caddy %s: %w", c.version, err)
	}
	if lacks := c.lacks(ctx, built); lacks != "" {
		return fmt.Errorf("the new build of Caddy is refused, and %s stays: %s", Binary, lacks)
	}
	return c.install(ctx, built)
}

// env is the build's whole environment, so that no secret of the run reaches a module's code. Go
// checks each module against its checksum database, and takes it from the proxy alone. Its caches
// outlive the build, so the next one downloads and compiles what moved alone.
func (c buildCaddy) env(dir string) []string {
	return []string{
		"PATH=" + path.Dir(c.goBin) + ":" + strings.TrimPrefix(account.SystemPath, "PATH="),
		"HOME=" + dir, "TMPDIR=" + dir + "/tmp",
		"GOPATH=" + dir + "/go", "GOMODCACHE=" + BuildCaches + "/mod", "GOCACHE=" + BuildCaches + "/go-build",
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOFLAGS=-modcacherw",
		"GOPROXY=https://proxy.golang.org", "GOSUMDB=sum.golang.org",
	}
}

// install puts the built binary in place, after the diversion, which moves what stands there. The
// unit service/caddy restarts a Caddy that runs another binary.
func (c buildCaddy) install(ctx context.Context, built string) error {
	m := c.b.m
	data, err := m.ReadFile(built)
	if err != nil {
		return err
	}
	if !c.diverted {
		if _, err := m.RunRoot(ctx, "dpkg-divert", "--local", "--rename", "--divert", Stock, "--add", Binary); err != nil {
			return err
		}
	}
	return m.WriteAtomic(Binary, data, effect.Attrs{Mode: 0o755})
}

// lacks says what the binary at file is short of as this build of Caddy, or nothing. caddy
// build-info prints Go's version, then a line a module: dep, its path, its version and its sum.
func (c buildCaddy) lacks(ctx context.Context, file string) string {
	out, err := c.b.m.Run(ctx, file, "build-info")
	if err != nil {
		return fmt.Sprintf("%s build-info fails: %v", file, err)
	}
	held := map[string]string{}
	for line := range strings.Lines(string(out)) {
		switch f := strings.Fields(line); {
		case len(f) == 2 && f[0] == "go":
			held["go"] = f[1]
		case len(f) >= 3 && f[0] == "dep":
			held[f[1]] = f[2]
		}
	}
	want := append([]string{"go@" + c.goVersion, coreModule + "@" + c.version}, c.b.modules...)
	for _, w := range want {
		name, version, _ := strings.Cut(w, "@")
		if got := held[name]; got != version {
			if got == "" {
				got = "none"
			}
			return fmt.Sprintf("%s of %s is %s, not %s", name, file, got, version)
		}
	}
	return ""
}
