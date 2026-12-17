package registry

import (
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/resourcetest"
	"github.com/zadykian/ws/ubuntu/values"
)

const cacheDropInDir = unitsDir + "/ws-registry@cache.service.d"

var twoMirrors = values.Registry{Mirrors: []string{"docker.io", "ghcr.io"}, Mirror: "4GiB"}

// A mirror's config names its upstream and its ports, holds no credential, and keeps its data below
// the mount, in a directory of its own.
func TestInstanceConfigOfGHCR(t *testing.T) {
	t.Parallel()
	got := string(Config("ghcr.io", 2))
	for _, want := range []string{
		"remoteurl: https://ghcr.io\n", "addr: 127.0.0.1:14402\n", "addr: 127.0.0.1:14502\n",
		"rootdirectory: /var/lib/registry/mirrors/ghcr.io\n", "ttl: 168h\n", "version: 0.1\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the config lacks %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"username", "password", "exec", "tls", "0.0.0.0"} {
		if strings.Contains(got, bad) {
			t.Errorf("the config holds %q:\n%s", bad, got)
		}
	}
	if !strings.Contains(string(Config("docker.io", 1)), "remoteurl: https://registry-1.docker.io\n") {
		t.Error("Docker Hub's mirror does not fetch from registry-1.docker.io")
	}
}

// The build cache's config has no proxy, so that it takes a push, and its data is the mount's root.
func TestInstanceConfigOfTheCacheHasNoProxy(t *testing.T) {
	t.Parallel()
	got := string(CacheConfig())
	for _, want := range []string{"rootdirectory: /var/lib/registry/cache\n", "addr: 127.0.0.1:14400\n", "addr: 127.0.0.1:14500\n", "enabled: false\n", "version: 0.1\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the config lacks %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"proxy", "remoteurl", "username", "password", "tls", "0.0.0.0", "secret"} {
		if strings.Contains(got, bad) {
			t.Errorf("the config holds %q:\n%s", bad, got)
		}
	}
}

// The build cache runs before the mirrors, whatever the list holds, and a list of none leaves it.
func TestInstancesStartTheCache(t *testing.T) {
	t.Parallel()
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	rs, err := Instances(m, u, values.Registry{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := resourcetest.Settle(t, rs), []string{"create directory " + ConfigDir + ", owner 0:0, mode 755", "create " + ConfigFile(CacheName), "create directory " + cacheDropInDir + ", owner 0:0, mode 755", "create " + cacheDropInDir + "/data.conf", "reload systemd's unit files", "enable " + Service(CacheName), "start " + Service(CacheName), "create " + values.MirrorsFile}; !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestInstancesStartEachMirrorAndWriteTheFile(t *testing.T) {
	t.Parallel()
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	rs, err := Instances(m, u, twoMirrors)
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	want := []string{
		"create directory " + ConfigDir + ", owner 0:0, mode 755", "create " + ConfigFile("cache"),
		"create directory " + cacheDropInDir + ", owner 0:0, mode 755", "create " + cacheDropInDir + "/data.conf", "reload systemd's unit files", "enable ws-registry@cache.service", "start ws-registry@cache.service",
		"create " + ConfigFile("docker.io"), "enable ws-registry@docker.io.service", "start ws-registry@docker.io.service",
		"create " + ConfigFile("ghcr.io"), "enable ws-registry@ghcr.io.service", "start ws-registry@ghcr.io.service", "create " + values.MirrorsFile,
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
	var f values.Mirrors
	named, _ := twoMirrors.File(values.Mirrors{})
	if err := toml.Unmarshal(m.Files[values.MirrorsFile], &f); err != nil || !slices.Equal(f.Mirror, named.Mirror) {
		t.Errorf("the file holds %+v, %v; want %+v", f, err, named)
	}
	rs, err = Instances(m, u, twoMirrors)
	if err != nil {
		t.Fatal(err)
	}
	if got := resourcetest.Settle(t, rs); len(got) != 0 {
		t.Errorf("a second run plans %q, want nothing", got)
	}
}

// The file that names the mirrors holds no credential, and its first line names ws as its writer.
func TestInstancesWriteTheMirrorsFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	rs, err := Instances(m, &effecttest.Units{}, twoMirrors)
	if err != nil {
		t.Fatal(err)
	}
	resourcetest.Settle(t, rs)
	text := string(m.Files[values.MirrorsFile])
	if !strings.HasPrefix(text, "# Written by github.com/zadykian/ws") || !strings.Contains(text, `address = 'http://127.0.0.1:14402'`) {
		t.Errorf("the file is:\n%s", text)
	}
}

// A config that changed restarts its running mirror, and only that one.
func TestInstancesRestartAChangedOne(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[ConfigFile("docker.io")] = Config("docker.io", 1)
	m.Files[ConfigFile("ghcr.io")] = []byte("# an old config\n")
	m.Files[values.MirrorsFile] = nil
	m.Dirs[ConfigDir] = 0o755
	u := &effecttest.Units{States: map[string]effect.UnitState{
		Service("docker.io"): {Enabled: true, Active: true}, Service("ghcr.io"): {Enabled: true, Active: true},
	}}
	rs, err := Instances(m, u, twoMirrors)
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	if !slices.Contains(got, "restart ws-registry@ghcr.io.service") || slices.Contains(got, "restart ws-registry@docker.io.service") {
		t.Errorf("changes %q, want a restart of ghcr.io's mirror alone", got)
	}
}

// A mirror that the list lacks stops, and its config and data go. The build cache stays as it
// stands, as its name is no mirror's.
func TestInstancesStopAGoneOne(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, f := range []string{ConfigFile("quay.io"), MirrorsMount + "/quay.io/x"} {
		m.Files[f] = []byte("x")
	}
	m.Files[ConfigFile(CacheName)] = CacheConfig()
	m.Files[cacheDropInDir+"/data.conf"] = cacheDropIn
	m.Files[values.MirrorsFile] = nil
	m.Dirs[MirrorsMount+"/quay.io"], m.Dirs[ConfigDir], m.Dirs[cacheDropInDir] = 0o700, 0o755, 0o755
	m.Dirs[unitsDir+"/multi-user.target.wants"] = 0o755
	m.Links[unitsDir+"/multi-user.target.wants/ws-registry@quay.io.service"] = unitsDir + "/ws-registry@.service"
	m.Links[unitsDir+"/multi-user.target.wants/ws-registry@cache.service"] = unitsDir + "/ws-registry@.service"
	u := &effecttest.Units{States: map[string]effect.UnitState{Service("quay.io"): {Enabled: true, Active: true}, Service(CacheName): {Enabled: true, Active: true}}}
	rs, err := Instances(m, u, values.Registry{})
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	want := []string{
		"disable ws-registry@quay.io.service", "stop ws-registry@quay.io.service", "remove " + ConfigFile("quay.io"),
		"remove " + MirrorsMount + "/quay.io",
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("changes %q lack %q", got, w)
		}
	}
	for _, c := range got {
		if strings.Contains(c, CacheName) {
			t.Errorf("a change touches the build cache: %q", c)
		}
	}
	if _, ok := m.Files[ConfigFile(CacheName)]; !ok {
		t.Error("cache.yml went")
	}
}

// The cache's drop-in is part of its instance: a changed drop-in reloads systemd and restarts the
// running cache once, and no other registry.
func TestInstancesRestartTheCacheOnAChangedDropIn(t *testing.T) {
	t.Parallel()
	m, u := threeRunning(t)
	m.Files[cacheDropInDir+"/data.conf"] = []byte("old\n")
	u.States[Service(CacheName)] = effect.UnitState{Enabled: true, Active: true}
	u.Calls = nil
	rs, err := Instances(m, u, values.Registry{Mirrors: []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}, Mirror: "4GiB"})
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	want := []string{"write " + cacheDropInDir + "/data.conf", "reload systemd's unit files", "note the owed restart of " + Service(CacheName), "restart " + Service(CacheName)}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

// threeRunning is a host that ran the three mirrors, each as its unit runs it.
func threeRunning(t *testing.T) (*effecttest.Machine, *effecttest.Units) {
	three := values.Registry{Mirrors: []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}, Mirror: "4GiB"}
	m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{}}
	rs, err := Instances(m, u, three)
	if err != nil {
		t.Fatal(err)
	}
	resourcetest.Settle(t, rs)
	for _, up := range three.Mirrors {
		u.States[Service(up)] = effect.UnitState{Enabled: true, Active: true}
		m.Dirs[MirrorsMount+"/"+up] = 0o700
	}
	m.Dirs[unitsDir+"/multi-user.target.wants"] = 0o755
	for _, up := range three.Mirrors {
		m.Links[unitsDir+"/multi-user.target.wants/"+Service(up)] = unitsDir + "/ws-registry@.service"
	}
	return m, u
}

// A mirror that stays keeps its port where another goes from before it, and its unit never restarts.
// So no guest finds another registry at a port that its hosts.toml names.
func TestInstancesKeepThePortOfAMirrorThatStays(t *testing.T) {
	t.Parallel()
	m, u := threeRunning(t)
	rs, err := Instances(m, u, values.Registry{Mirrors: []string{"docker.io", "mcr.microsoft.com"}, Mirror: "4GiB"})
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	var f values.Mirrors
	if err := toml.Unmarshal(m.Files[values.MirrorsFile], &f); err != nil || len(f.Mirror) != 2 || f.Mirror[1].Upstream != "mcr.microsoft.com" || f.Mirror[1].Address != "http://127.0.0.1:14403" {
		t.Errorf("the file holds %+v, %v; want mcr.microsoft.com at 3", f, err)
	}
	if !strings.Contains(string(m.Files[ConfigFile("mcr.microsoft.com")]), "addr: 127.0.0.1:14403\n") {
		t.Errorf("mcr.microsoft.com's config moved:\n%s", m.Files[ConfigFile("mcr.microsoft.com")])
	}
	for _, c := range got {
		if strings.Contains(c, "restart") {
			t.Errorf("a mirror restarts: %q", got)
		}
	}
}

// A mirror that goes stops before a new one starts, as the new one takes its port where no other is
// free. Its data goes before its config, which is what the next run finds it by.
func TestInstancesStopAGoneOneBeforeAStart(t *testing.T) {
	t.Parallel()
	m, u := threeRunning(t)
	rs, err := Instances(m, u, values.Registry{Mirrors: []string{"docker.io", "quay.io", "mcr.microsoft.com"}, Mirror: "4GiB"})
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	order := []string{"stop ws-registry@ghcr.io.service", "remove " + MirrorsMount + "/ghcr.io", "remove " + ConfigFile("ghcr.io"), "start ws-registry@quay.io.service"}
	last := -1
	for _, c := range order {
		at := slices.Index(got, c)
		if at <= last {
			t.Fatalf("changes %q lack %q, or hold it before an earlier one", got, c)
		}
		last = at
	}
	if !strings.Contains(string(m.Files[ConfigFile("quay.io")]), "addr: 127.0.0.1:14404\n") {
		t.Errorf("quay.io's config:\n%s", m.Files[ConfigFile("quay.io")])
	}
}

// Data that stays after a failed removal is still a gone mirror's, though its config has gone.
func TestInstancesFindAGoneOneByItsData(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs[MirrorsMount], m.Dirs[MirrorsMount+"/quay.io"], m.Dirs[MirrorsMount+"/lost+found"] = 0o755, 0o700, 0o700
	rs, err := Instances(m, &effecttest.Units{}, values.Registry{})
	if err != nil {
		t.Fatal(err)
	}
	got := resourcetest.Settle(t, rs)
	if !slices.Contains(got, "remove "+MirrorsMount+"/quay.io") || slices.Contains(got, "remove "+MirrorsMount+"/lost+found") {
		t.Errorf("changes %q, want the data of quay.io alone removed", got)
	}
}

// A file of the last run that is no TOML fails the run and names itself, as no port could be kept.
func TestInstancesRefuseAFileOfTheLastRunThatIsNoTOML(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[values.MirrorsFile] = []byte("not toml")
	if _, err := Instances(m, &effecttest.Units{}, twoMirrors); err == nil || !strings.Contains(err.Error(), values.MirrorsFile) {
		t.Errorf("Instances = %v, want it to name %s", err, values.MirrorsFile)
	}
}
