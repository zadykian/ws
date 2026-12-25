package otelcol_test

import (
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// exporterPin is ws's header over the record that leaves node_exporter's scripts out.
const exporterPin = `# Written by github.com/zadykian/ws, whose next run replaces any change made here.
Package: prometheus-node-exporter-collectors
Pin: release *
Pin-Priority: -1
`

// node_exporter's package recommends its scripts, whose own recommendations end at openipmi. That
// unit fails at each boot of a machine with no BMC. The pin is in place before mise's packages, so
// that the first install takes none of them.
func TestThePinKeepsNodeExportersScriptsOffTheHostBeforeTheInstall(t *testing.T) {
	t.Parallel()
	var host struct {
		Bootstrap struct {
			Files map[string]struct{ Phase, Source, Owner, Group, Mode string }
		}
	}
	if err := toml.Unmarshal(specText(t, "mise.host.toml"), &host); err != nil {
		t.Fatal(err)
	}
	const path = "/etc/apt/preferences.d/ws-node-exporter"
	f, ok := host.Bootstrap.Files[path]
	if !ok {
		t.Fatalf("the host writes no %s", path)
	}
	if f.Phase != "pre-packages" {
		t.Errorf("phase %q, want pre-packages", f.Phase)
	}
	if f.Owner != "root" || f.Group != "root" || f.Mode != "0644" {
		t.Errorf("owner %s:%s mode %s, want root:root 0644", f.Owner, f.Group, f.Mode)
	}
	if got := string(specText(t, f.Source)); got != exporterPin {
		t.Errorf("%s holds\n%s\nwant\n%s", f.Source, got, exporterPin)
	}
}

// The pin costs no metric while node_exporter reads no textfile, the one form in which the scripts
// give theirs.
func TestNodeExporterReadsNoTextfile(t *testing.T) {
	t.Parallel()
	if args := string(specText(t, "files/prometheus-node-exporter")); !strings.Contains(args, "--collector.disable-defaults ") || strings.Contains(args, "textfile") {
		t.Errorf("node_exporter's arguments are\n%s\nwant --collector.disable-defaults and no textfile", args)
	}
}
