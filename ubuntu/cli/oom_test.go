package cli

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// The score of each daemon that ws writes on a host: docker's own, under the guests' 0.
const hostScore = "OOMScoreAdjust=-500"

// specKey is a line of a spec's table that names the file it writes, or a guest's side alone.
var specKey = regexp.MustCompile(`^(path|source|template) = "([^"]+)"$|side = "guest"`)

// hostFiles returns the text of each file that the host's roles' specs write, by its path, as its
// source or its template stands in the role. The specs are templates, so a regexp reads their
// tables. A table of a guest's alone is left out. A path that two units write holds both texts.
func hostFiles(t *testing.T) map[string][]string {
	t.Helper()
	roles := enginecli.SideRoles(os.DirFS(rolesDir), "mise.host.toml")
	specs, err := fs.Glob(roles, "*/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]string{}
	for _, spec := range specs {
		text, err := fs.ReadFile(roles, spec)
		if err != nil {
			t.Fatal(err)
		}
		var at, from string
		guest := false
		flush := func() {
			if at != "" && from != "" && !guest {
				body, err := fs.ReadFile(roles, path.Join(path.Dir(spec), from))
				if err != nil {
					t.Fatalf("%s: %v", spec, err)
				}
				files[at] = append(files[at], string(body))
			}
			at, from, guest = "", "", false
		}
		for line := range strings.Lines(string(text)) {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") {
				flush()
				continue
			}
			switch m := specKey.FindStringSubmatch(line); {
			case m == nil:
			case m[1] == "path":
				at = m[2]
			case m[1] != "":
				// A source that the side names, as the shell's side file, is the host's here.
				from = strings.ReplaceAll(m[2], "{{ side }}", "host")
			default:
				guest = true
			}
		}
		flush()
	}
	return files
}

// A guest's processes stay at the score 0, so the OOM killer takes one before a daemon of the
// host's. A oneshot takes none, as it ends.
func TestEveryHostDaemonTakesAnOOMScore(t *testing.T) {
	t.Parallel()
	files := hostFiles(t)
	daemons := 0
	for at, texts := range files {
		if !strings.HasSuffix(at, ".service") {
			continue
		}
		for _, text := range texts {
			if slices.Contains(strings.Split(text, "\n"), "Type=oneshot") {
				continue
			}
			daemons++
			if !slices.Contains(strings.Split(text, "\n"), hostScore) {
				t.Errorf("%s: a daemon of the host's holds no line %s", at, hostScore)
			}
		}
	}
	if len(files["/etc/systemd/system/ws-forks.service"]) == 0 || daemons < 10 {
		t.Errorf("the specs gave %d daemons and ws-forks.service %d times, want ws's 10 and it once",
			daemons, len(files["/etc/systemd/system/ws-forks.service"]))
	}
}

// A package's unit holds no score, so a drop-in gives one to each daemon that ws runs from a
// package. A proxy of ws's that outlived its daemon would serve nothing, and the VPNs carry the
// host's own links.
func TestEachPackagedDaemonTakesAnOOMScore(t *testing.T) {
	t.Parallel()
	files := hostFiles(t)
	for _, unit := range []string{"otelcol-contrib.service", "apt-cacher-ng.service", "tailscaled.service",
		"strongswan.service"} {
		scored := false
		for at, texts := range files {
			if path.Dir(at) != "/etc/systemd/system/"+unit+".d" {
				continue
			}
			for _, text := range texts {
				scored = scored || slices.Contains(strings.Split(text, "\n"), hostScore)
			}
		}
		if !scored {
			t.Errorf("no drop-in of %s holds %s", unit, hostScore)
		}
	}
}

// A container starts at the score 0 whatever dockerd's, so each of SigNoz's services that runs on
// takes the daemons' score from the casting. A one-shot takes none, as it ends.
func TestEverySignozServiceTakesAnOOMScore(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(path.Join(rolesDir, "signoz/deployment/compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var compose struct {
		Services map[string]struct {
			Restart string `yaml:"restart"`
			Score   int    `yaml:"oom_score_adj"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(text, &compose); err != nil {
		t.Fatal(err)
	}
	running := 0
	for name, s := range compose.Services {
		if s.Restart != "unless-stopped" {
			continue
		}
		running++
		if s.Score != -500 {
			t.Errorf("%s: oom_score_adj %d, want -500", name, s.Score)
		}
	}
	if running < 5 {
		t.Errorf("compose.yaml gave %d services that run on, want SigNoz's 5", running)
	}
}

// What incus exec starts in a guest may inherit incus's score, so its drop-ins set none.
func TestIncusTakesNoOOMScore(t *testing.T) {
	t.Parallel()
	found := 0
	for at, texts := range hostFiles(t) {
		if !strings.HasPrefix(at, "/etc/systemd/system/incus.service.d/") {
			continue
		}
		for _, text := range texts {
			found++
			if strings.Contains(text, "OOMScoreAdjust") {
				t.Errorf("%s sets incus's OOM score", at)
			}
		}
	}
	if found == 0 {
		t.Error("the specs gave no drop-in of incus.service, want nvidia's")
	}
}

// The package starts tailscaled and acng before ws's units, so the drop-in's first write restarts
// each, which alone puts the score in force.
func TestEachRunningDaemonRestartsAtItsDropIn(t *testing.T) {
	t.Parallel()
	for unit, service := range map[string]string{
		"file/tailscaled-oom": "tailscaled.service",
		"file/aptcache-oom":   "apt-cacher-ng.service",
	} {
		dropIn := "/etc/systemd/system/" + service + ".d/ws.conf"
		m := effecttest.NewMachine()
		u := &effecttest.Units{States: map[string]effect.UnitState{service: {Active: true, Enabled: true}}}
		units := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: sideValues(t)["host"], Side: "host", Self: selfPath})
		applyUnit(t, units, unit)
		if got := string(m.Files[dropIn]); !strings.HasSuffix(got, "[Service]\n"+hostScore+"\n") {
			t.Errorf("%s =\n%s\nwant it to end in [Service] and %s", dropIn, got, hostScore)
		}
		if !slices.Contains(u.Calls, "restart "+service) {
			t.Errorf("%s: calls %q, want %s restarted", unit, u.Calls, service)
		}
	}
}
