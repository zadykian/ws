package caddy_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// The fake host's tree, its tools by mise, and the directory that its build works in. Its versions
// are made up, but the modules are the real pins, as the role embeds them.
const (
	tree     = "/tree"
	goBin    = "/tools/go/bin/go"
	xcaddy   = "/tools/xcaddy/bin/xcaddy"
	work     = "/var/tmp/ws-caddy.x"
	truename = "dpkg-divert --truename /usr/bin/caddy"
	divert   = "dpkg-divert --local --rename --divert /usr/bin/caddy.deb --add /usr/bin/caddy"
	goAt     = "go1.0.1"
	caddyAt  = "v2.0.1"
)

// pins are the modules of files/modules.txt, each MODULE@VERSION.
func pins(t *testing.T) []string {
	t.Helper()
	text, err := os.ReadFile("files/modules.txt")
	if err != nil {
		t.Fatal(err)
	}
	mods := strings.Fields(string(text))
	if len(mods) == 0 {
		t.Fatal("files/modules.txt pins no module")
	}
	return mods
}

// info is what caddy build-info prints of a binary built by goVersion from mods.
func info(goVersion string, mods ...string) effecttest.Result {
	text := "go\t" + goVersion + "\npath\tcaddy\nmod\tcaddy\t(devel)\t\ndep\texample.com/other\tv0.1.0\th1:x=\n"
	for _, mod := range mods {
		name, version, _ := strings.Cut(mod, "@")
		text += "dep\t" + name + "\t" + version + "\th1:x=\n"
	}
	return effecttest.Result{Out: []byte(text + "build\tCGO_ENABLED=0\n")}
}

// buildLine is the build's whole command line: its environment, the version and each module.
func buildLine(t *testing.T) string {
	line := "env -i PATH=/tools/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOME=" + work +
		" TMPDIR=" + work + "/tmp GOPATH=" + work + "/go GOMODCACHE=" + caddy.BuildCaches + "/mod GOCACHE=" + caddy.BuildCaches + "/go-build" +
		" GOENV=off GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-modcacherw" +
		" GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org " + xcaddy + " build " + caddyAt + " --output " + work + "/caddy"
	for _, mod := range pins(t) {
		line += " --with " + mod
	}
	return line
}

// buildMachine is a host with the package and its tools. xcaddy builds a right binary there.
func buildMachine(t *testing.T) *effecttest.Machine {
	t.Helper()
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"caddy": {Version: strings.TrimPrefix(caddyAt, "v"), Status: "ii"}}
	m.Files[caddy.Binary] = []byte("stock")
	m.Dirs[caddy.BuildCaches] = 0o700
	right := info(goAt, append(pins(t), "github.com/caddyserver/caddy/v2@"+caddyAt)...)
	for line, out := range map[string]string{
		"/usr/local/bin/mise -C " + tree + " which go":                goBin + "\n",
		"/usr/local/bin/mise -C " + tree + " which xcaddy":            xcaddy + "\n",
		"env GOENV=off GOTOOLCHAIN=local " + goBin + " env GOVERSION": goAt + "\n",
		truename: caddy.Binary + "\n",
		"mktemp -d -p /var/tmp ws-caddy.XXXXXXXXXX": work + "\n",
		buildLine(t): "", divert: "",
	} {
		m.Results[line] = effecttest.Result{Out: []byte(out)}
	}
	m.Files[work+"/caddy"] = []byte("built")
	m.Results[work+"/caddy build-info"] = right
	m.After = map[string]map[string]effecttest.Result{divert: {
		truename: {Out: []byte(caddy.Stock + "\n")}, caddy.Binary + " build-info": right,
	}}
	return m
}

// diverted is buildMachine once a run built its binary, whose build-info is then have.
func diverted(t *testing.T, have effecttest.Result) *effecttest.Machine {
	t.Helper()
	m := buildMachine(t)
	m.Results[truename] = effecttest.Result{Out: []byte(caddy.Stock + "\n")}
	m.Results[caddy.Binary+" build-info"] = have
	m.Files[caddy.Binary], m.Files[caddy.Stock] = []byte("old"), []byte("stock")
	return m
}

// runBuild plans the build, and applies it with apply set. It returns the headlines.
func runBuild(t *testing.T, m *effecttest.Machine, apply bool) ([]string, error) {
	t.Helper()
	var got []string
	for _, r := range caddy.Build(m, tree) {
		cs, err := r.Plan(t.Context())
		if err != nil {
			return got, err
		}
		for _, c := range cs {
			got = append(got, step.Headline(c))
			if !apply {
				continue
			}
			if err := c.Apply(t.Context()); err != nil {
				return got, err
			}
		}
	}
	return got, nil
}

// cleared reports whether the last call removed the build's directory.
func cleared(m *effecttest.Machine) bool {
	return len(m.Calls) > 0 && m.Calls[len(m.Calls)-1] == "root rm -rf -- "+work
}

func TestBuildPutsItsBinaryInPlaceOfThePackagesOnce(t *testing.T) {
	t.Parallel()
	m := buildMachine(t)
	got, err := runBuild(t, m, true)
	want := "build Caddy " + caddyAt + " by xcaddy as /usr/bin/caddy with " + strings.Join(pins(t), " and ") + ": the package's own stands there"
	if err != nil || !slices.Equal(got, []string{want}) {
		t.Fatalf("run = %q, %v; want %q", got, err, want)
	}
	if string(m.Files[caddy.Binary]) != "built" || m.Modes[caddy.Binary] != 0o755 {
		t.Errorf("%s holds %q at %o", caddy.Binary, m.Files[caddy.Binary], m.Modes[caddy.Binary])
	}
	// The diversion waits for a checked build, so that a failed one leaves the package's in place.
	// The write waits for the diversion, which would move the new binary over the package's name.
	order := []string{"mkdir " + work + "/tmp 700", "run " + buildLine(t), "run " + work + "/caddy build-info",
		"root " + divert, "atomic " + caddy.Binary + " 755"}
	at := -1
	for _, call := range order {
		i := slices.Index(m.Calls, call)
		if i <= at {
			t.Errorf("%q at %d, after %d; calls %q", call, i, at, m.Calls)
		}
		at = i
	}
	if !cleared(m) {
		t.Errorf("calls %q, want the directory gone last", m.Calls)
	}
	if got, err := runBuild(t, m, true); err != nil || got != nil {
		t.Errorf("second run = %q, %v; want none", got, err)
	}
}

// Each version that moves builds anew over ws's own binary, and keeps the diversion.
func TestBuildRunsAnewWhereAVersionMoves(t *testing.T) {
	t.Parallel()
	mods, core := pins(t), "github.com/caddyserver/caddy/v2@"
	name, version, _ := strings.Cut(mods[0], "@")
	for why, have := range map[string]effecttest.Result{
		"go of /usr/bin/caddy is go1.0.0, not " + goAt:                                info("go1.0.0", append(pins(t), core+caddyAt)...),
		"github.com/caddyserver/caddy/v2 of /usr/bin/caddy is v2.0.0, not " + caddyAt: info(goAt, append(pins(t), core+"v2.0.0")...),
		name + " of /usr/bin/caddy is v0.0.0, not " + version:                         info(goAt, append(pins(t)[1:], core+caddyAt, name+"@v0.0.0")...),
		name + " of /usr/bin/caddy is none, not " + version:                           info(goAt, append(pins(t)[1:], core+caddyAt)...),
		"/usr/bin/caddy build-info fails: no such file":                               {Err: errors.New("no such file")},
	} {
		m := diverted(t, have)
		got, err := runBuild(t, m, true)
		if err != nil || len(got) != 1 || !strings.HasSuffix(got[0], ": "+why) {
			t.Errorf("run = %q, %v; want it due as %q", got, err, why)
		}
		if string(m.Files[caddy.Binary]) != "built" || string(m.Files[caddy.Stock]) != "stock" || slices.Contains(m.Calls, "root "+divert) {
			t.Errorf("%s: %q, the package's %q, calls %q", why, m.Files[caddy.Binary], m.Files[caddy.Stock], m.Calls)
		}
	}
}

// A build that fails, or whose binary lacks a module, changes nothing and leaves no files.
func TestBuildKeepsTheBinaryInPlaceWhereTheNewOneIsNotRight(t *testing.T) {
	t.Parallel()
	for want, spoil := range map[string]func(*effecttest.Machine){
		"building Caddy " + caddyAt + ": no network": func(m *effecttest.Machine) {
			m.Results[buildLine(t)] = effecttest.Result{Err: errors.New("no network")}
		},
		"the new build of Caddy is refused, and /usr/bin/caddy stays": func(m *effecttest.Machine) {
			m.Results[work+"/caddy build-info"] = info(goAt, "github.com/caddyserver/caddy/v2@"+caddyAt)
		},
	} {
		m := buildMachine(t)
		spoil(m)
		if _, err := runBuild(t, m, true); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("run = %v, want %q", err, want)
		}
		if string(m.Files[caddy.Binary]) != "stock" || slices.Contains(m.Calls, "root "+divert) || !cleared(m) {
			t.Errorf("%s: %q, cleared %v, calls %q", want, m.Files[caddy.Binary], cleared(m), m.Calls)
		}
	}
}

func TestBuildRefusesAnotherDiversionAndAMissingPackage(t *testing.T) {
	t.Parallel()
	m := buildMachine(t)
	m.Results[truename] = effecttest.Result{Out: []byte("/usr/bin/caddy.mine\n")}
	if got, err := runBuild(t, m, true); err == nil || !strings.Contains(err.Error(),
		"diverted to /usr/bin/caddy.mine, and not by ws: move any file at /usr/bin/caddy away, then run dpkg-divert --rename --remove /usr/bin/caddy") {
		t.Errorf("run = %q, %v; want the diversion refused", got, err)
	}
	m = buildMachine(t)
	m.Packages = effecttest.Packages{}
	if got, err := runBuild(t, m, true); err == nil || !strings.Contains(err.Error(), "the package caddy is not installed") {
		t.Errorf("run = %q, %v; want the package asked for", got, err)
	}
}

// A check plans alone: it builds nothing, and asks for no xcaddy.
func TestBuildsPlanChangesNothing(t *testing.T) {
	t.Parallel()
	m := buildMachine(t)
	if got, err := runBuild(t, m, false); err != nil || len(got) != 1 {
		t.Fatalf("plan = %q, %v; want the build due", got, err)
	}
	for _, call := range m.Calls {
		if !strings.HasPrefix(call, "run ") && !strings.HasPrefix(call, "stat ") || strings.Contains(call, "xcaddy") ||
			strings.Contains(call, "mktemp") {
			t.Errorf("a plan ran %q", call)
		}
	}
}

// Go's caches stand in root's directory of their own, which a build leaves in place for the next.
func TestBuildKeepsGosCachesForTheNext(t *testing.T) {
	t.Parallel()
	m := buildMachine(t)
	delete(m.Dirs, caddy.BuildCaches)
	got, err := runBuild(t, m, true)
	want := "create directory " + caddy.BuildCaches + ", owner 0:0, mode 700"
	if err != nil || len(got) != 2 || got[0] != want {
		t.Fatalf("run = %q, %v; want %q first, then the build", got, err, want)
	}
	if mode, ok := m.Dirs[caddy.BuildCaches]; !ok || mode != 0o700 {
		t.Errorf("%s: got %o, made %v; want 700", caddy.BuildCaches, mode, ok)
	}
	if !slices.Contains(m.Calls, "run "+buildLine(t)) {
		t.Errorf("calls %q, want the build with its caches in %s", m.Calls, caddy.BuildCaches)
	}
}
