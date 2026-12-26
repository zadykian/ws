package metal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// firstBootLine is the wait of ws macos servers enroll, whose text is macos/cli/serversenrollboot.go's.
// The installer's host disables cloud-init before ws's setup runs, so cloud-init's own wait ends early.
const firstBootLine = `command -v cloud-init >/dev/null || exit 127
run=/run/cloud-init record=/var/lib/cloud/data/status.json
while [ -e "$run/status.json" ] && [ ! -e "$run/result.json" ]; do
    case $(systemctl show -P ActiveState cloud-init-main.service) in inactive | failed) break ;; esac
    sleep 1
done
if [ -e "$run/status.json" ]; then echo this; else echo earlier; fi
if [ -e "$record" ]; then cat "$record"; fi`

// enrollWait runs firstBootLine by root's own login shell, as enroll does.
func (m *machine) enrollWait(ctx context.Context, bound time.Duration) e2e.Result {
	return e2e.Cmd{Args: append(m.ssh[:len(m.ssh):len(m.ssh)], firstBootLine), Bound: m.left(bound)}.Run(ctx)
}

// firstBoot waits for the first boot's end, whose last commands are ws's update and setup, and prints
// their output. A login that drops is kept in m.dropped, and another goes on with the wait.
func (m *machine) firstBoot(ctx context.Context) error {
	var state error
	err := m.wait(ctx, setupBound, 15*time.Second, func(ctx context.Context) error {
		r := m.enrollWait(ctx, setupBound)
		if err := r.Exits(0); err != nil {
			m.dropped = errors.Join(m.dropped, err)
			return err
		}
		state = bootPassed(r.Stdout, "this")
		return nil
	})
	if out := m.on(ctx, e2e.Bound, "cat /var/log/cloud-init-output.log"); out.Code == 0 {
		fmt.Println(out.Text())
	}
	return errors.Join(err, state)
}

// secondEnroll passes where enroll's wait, after a reboot, still reads the first boot as one that
// passed, and has no warning of it to print.
func (m *machine) secondEnroll(ctx context.Context) error {
	r := m.enrollWait(ctx, e2e.Bound)
	if err := r.Exits(0); err != nil {
		return err
	}
	_, record, _ := strings.Cut(r.Stdout, "\n")
	return errors.Join(bootPassed(r.Stdout, "earlier"), bootWarned(record))
}

// bootStage is a stage of cloud-init's in its record. Finished is nil where the stage never ended.
type bootStage struct {
	Finished *float64            `json:"finished"`
	Errors   []string            `json:"errors"`
	Warned   map[string][]string `json:"recoverable_errors"`
}

// stages reads the stages of cloud-init's record, in their order.
func stages(record string) ([]bootStage, error) {
	var read struct {
		V1 struct {
			Local   bootStage `json:"init-local"`
			Network bootStage `json:"init"`
			Config  bootStage `json:"modules-config"`
			Final   bootStage `json:"modules-final"`
		} `json:"v1"`
	}
	if err := json.Unmarshal([]byte(record), &read); err != nil {
		return nil, fmt.Errorf("cloud-init's record: %w", err)
	}
	return []bootStage{read.V1.Local, read.V1.Network, read.V1.Config, read.V1.Final}, nil
}

// bootPassed reads firstBootLine's output: the boot that cloud-init last ran in, this or an earlier
// one, and its record. It fails where a stage failed or the last one, ws's setup, never ended.
func bootPassed(text, want string) error {
	boot, record, _ := strings.Cut(text, "\n")
	err := e2e.Equal(boot, want)
	all, readErr := stages(record)
	if readErr != nil {
		return errors.Join(err, readErr)
	}
	for _, stage := range all {
		if len(stage.Errors) > 0 {
			err = errors.Join(err, fmt.Errorf("cloud-init failed: %q", stage.Errors))
		}
	}
	if all[len(all)-1].Finished == nil {
		err = errors.Join(err, errors.New("cloud-init's last stage never ended"))
	}
	return err
}

// bootWarned fails where the record holds a warning, which enroll would print.
func bootWarned(record string) error {
	all, err := stages(record)
	for _, stage := range all {
		if len(stage.Warned) > 0 {
			err = errors.Join(err, fmt.Errorf("cloud-init warned: %q", stage.Warned))
		}
	}
	return err
}

// TestBootPassed wants a first boot that passed told from one that failed, one cut in ws's setup and
// one of another boot, and its warnings read apart.
func TestBootPassed(t *testing.T) {
	t.Parallel()
	record := func(final string) string {
		return `{"v1": {"datasource": "DataSourceNone", "stage": null, "init-local": {"finished": 3.9, "errors": []},
"init": {"finished": 7.5, "errors": []}, "modules-config": {"finished": 9.9, "errors": []}, "modules-final": ` + final + `}}`
	}
	passed := record(`{"finished": 751.8, "errors": [], "recoverable_errors": {}}`)
	for _, c := range []struct{ name, text, want, warned string }{
		{"passed", "this\n" + passed, "", ""},
		{"failed", "this\n" + record(`{"finished": 751.8, "errors": ["scripts_user"]}`), `cloud-init failed: ["scripts_user"]`, ""},
		{"cut", "this\n" + record(`{"finished": null, "errors": []}`), "cloud-init's last stage never ended", ""},
		{"warned", "this\n" + record(`{"finished": 1.5, "errors": [], "recoverable_errors": {"WARNING": ["a key"]}}`), "",
			`cloud-init warned: map["WARNING":["a key"]]`},
		{"of an earlier boot", "earlier\n" + passed, e2e.Equal("earlier", "this").Error(), ""},
		{"with no record", "this\n", "cloud-init's record: unexpected end of JSON input", "cloud-init's record: unexpected end of JSON input"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, text, _ := strings.Cut(c.text, "\n")
			for _, read := range []struct {
				err  error
				want string
			}{{bootPassed(c.text, "this"), c.want}, {bootWarned(text), c.warned}} {
				got := ""
				if read.err != nil {
					got = read.err.Error()
				}
				if got != read.want {
					t.Errorf("got %q, want %q", got, read.want)
				}
			}
		})
	}
}
