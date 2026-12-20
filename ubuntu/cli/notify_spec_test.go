package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// notifyUnits are the drop-ins' units, in the order that they must run: the links, which reload no
// systemd, before the files that do.
var notifyUnits = []string{"file/notify-mask-notify", "file/notify-mask-doctor", "file/notify-service",
	"file/notify-on-failure-service", "file/notify-on-failure-socket", "file/notify-on-failure-mount"}

// The host's units hide the drop-in from the notifier and the doctor. Then they write the notifier's
// unit and a drop-in for each type, and reload systemd after the links. A second run changes nothing.
func TestNotifyDropInsReachEachUnitButTheirOwn(t *testing.T) {
	t.Parallel()
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	m.Dirs["/etc/systemd/system"] = 0o755
	e := kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath, ToolsFiles: hostSide("").ToolsFiles}
	all, err := kind.Load(e, enginecli.SideRoles(os.DirFS(rolesDir), "mise.host.toml"))
	if err != nil {
		t.Fatal(err)
	}
	units := slices.DeleteFunc(all, func(u kind.Unit) bool { return !slices.Contains(notifyUnits, u.Name) })
	if got := kind.Names(units); !slices.Equal(got, notifyUnits) {
		t.Fatalf("the drop-ins' units run as %q, want %q", got, notifyUnits)
	}
	if _, err := step.Run(t.Context(), kind.Steps(units), e.Out, false); err != nil {
		t.Fatal(err)
	}
	const dir = "/etc/systemd/system/"
	for _, path := range []string{dir + "ws-notify@.service.d/ws-notify.conf", dir + "ws-doctor.service.d/ws-notify.conf"} {
		if m.Links[path] != "/dev/null" {
			t.Errorf("%s links to %q, want /dev/null", path, m.Links[path])
		}
	}
	for _, typ := range []string{"service", "socket", "mount"} {
		if !strings.Contains(string(m.Files[dir+typ+".d/ws-notify.conf"]), "\n[Unit]\nOnFailure=ws-notify@%n.service\n") {
			t.Errorf("the %s drop-in is %q", typ, m.Files[dir+typ+".d/ws-notify.conf"])
		}
	}
	for _, want := range []string{"\nConditionPathExists=/etc/ws/notify.env\n", "\nStartLimitIntervalSec=1h\n", "\nStartLimitBurst=3\n", "\nType=oneshot\n"} {
		if !strings.Contains(string(m.Files[dir+"ws-notify@.service"]), want) {
			t.Errorf("ws-notify@.service lacks %q", want)
		}
	}
	reload := slices.Index(u.Calls, "daemon-reload")
	if reload < 0 {
		t.Errorf("no daemon-reload in %q", u.Calls)
	}
	for _, unit := range units {
		if p, err := unit.Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
			t.Errorf("%s: second plan = %v, %v; want none", unit.Name, p.Changes, err)
		}
	}
}

// The notifier's unit runs ws's own notify unit, with the instance past --.
func TestNotifyServiceRunsNotifyUnit(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(rolesDir + "/notify/files/ws-notify@.service")
	if err != nil {
		t.Fatal(err)
	}
	_, line, _ := strings.Cut(string(text), "\nExecStart="+selfPath+" ")
	line, _, _ = strings.Cut(line, "\n")
	args := strings.Fields(strings.ReplaceAll(line, "%i", "-.mount"))
	p := fakeProcess()
	c, rest, err := enginecli.Root(p, Command(p)).Find(args)
	if err != nil || c.CommandPath() != "ws ubuntu host notify unit" || c.ParseFlags(rest) != nil || !slices.Equal(c.Flags().Args(), []string{"-.mount"}) {
		t.Errorf("ExecStart runs %q, which finds %q with %q left: %v", line, c.CommandPath(), rest, err)
	}
}
