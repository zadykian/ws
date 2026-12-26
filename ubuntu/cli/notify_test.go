package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// The made-up token of the notifier's tests.
const botToken = "123456:made-up_TOKEN"

// botAPI is a fake Bot API on loopback, and the texts that it took. It answers with a body, as
// Telegram does: another test's server, as it closes, can break a call whose answer has none.
func botAPI(t *testing.T, status int) (*httptest.Server, *[]string) {
	var texts []string
	answer := `{"ok":true,"result":{}}`
	if status != http.StatusOK {
		answer = fmt.Sprintf(`{"ok":false,"error_code":%d,"description":%q}`, status, http.StatusText(status))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		data, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/bot"+botToken+"/sendMessage" || json.Unmarshal(data, &body) != nil {
			t.Errorf("the API took %s %q", r.URL.Path, data)
		}
		texts = append(texts, body.Text)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv, &texts
}

// notifyHost is an Ubuntu host named box whose bot's file names api, or none where api is empty.
func notifyHost(api string) *effecttest.Machine {
	m := doctorHost("true", effecttest.Result{})
	m.Files["/proc/sys/kernel/hostname"] = []byte("box\n")
	if api != "" {
		m.Files[notify.EnvFile] = []byte("WS_TELEGRAM_TOKEN=" + botToken + "\nWS_TELEGRAM_CHAT=-100\nWS_NOTIFY_API=" + api + "\n")
	}
	return m
}

func runNotify(m *effecttest.Machine, stdin string, args ...string) (int, string, string) {
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	return runWs(p, stdin, append([]string{"ubuntu", "host", "notify"}, args...)...)
}

func TestNotifySendPostsStandardInput(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	status, _, stderr := runNotify(notifyHost(srv.URL), "the disk is full\n", "send")
	if status != 0 || len(*texts) != 1 || (*texts)[0] != "box: the disk is full" {
		t.Errorf("status = %d, stderr %q, sent %q", status, stderr, *texts)
	}
}

func TestNotifyTestSendsOneMessage(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	status, _, stderr := runNotify(notifyHost(srv.URL), "", "test")
	if status != 0 || len(*texts) != 1 || (*texts)[0] != "box: a test of ws's notifier" {
		t.Errorf("status = %d, stderr %q, sent %q", status, stderr, *texts)
	}
}

// A host with no file has no bot, and a send that the API refuses fails, with no token in either
// error.
func TestNotifySendFails(t *testing.T) {
	t.Parallel()
	refused, _ := botAPI(t, http.StatusUnauthorized)
	for _, c := range []struct {
		name, api, stdin, want string
	}{
		{"no file", "", "text", "no bot: " + notify.EnvFile + " is missing"},
		{"a refusal", refused.URL, "text", "the bot's API answered 401"},
		{"no text", refused.URL, "\n", "nothing to send"},
	} {
		status, _, stderr := runNotify(notifyHost(c.api), c.stdin, "send")
		if status != 1 || !strings.Contains(stderr, c.want) || strings.Contains(stderr, botToken) {
			t.Errorf("%s: status = %d, stderr %q; want 1 and %q", c.name, status, stderr, c.want)
		}
	}
}

func TestNotifyRefusesAnyoneButRoot(t *testing.T) {
	t.Parallel()
	p := fakeProcess()
	p.Machine, p.Euid = notifyHost("http://127.0.0.1:9"), 1000
	status, _, stderr := runWs(p, "", "ubuntu", "host", "notify", "test")
	if status != 1 || !strings.Contains(stderr, "run it as root") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

// A failed unit sends its name and systemd's result. A name of another form fails before any
// command, as does a timer, which no drop-in covers.
func TestNotifyUnitSendsTheResult(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	for unit, result := range map[string]string{
		"ws-fans.service":          "exit-code",
		"ws-registry@main.service": "signal",
		`var-lib-ws\x2dpool.mount`: "",
		"-.mount":                  "exit-code",
		"otelcol-docker.socket":    "resources",
	} {
		m := notifyHost(srv.URL)
		m.Results["systemctl show -P Result -- "+unit] = effecttest.Result{Out: []byte(result + "\n")}
		*texts = nil
		status, _, stderr := runNotify(m, "", "unit", "--", unit)
		want := "box: " + unit + " failed (" + result + ")"
		if result == "" {
			want = "box: " + unit + " failed (result unknown)"
		}
		if status != 0 || len(*texts) != 1 || (*texts)[0] != want {
			t.Errorf("%s: status = %d, stderr %q, sent %q; want %q", unit, status, stderr, *texts, want)
		}
	}
	for _, unit := range []string{"a;b.service", "x.timer", "a b.service", "x.service\n"} {
		m := notifyHost(srv.URL)
		*texts = nil
		status, _, stderr := runNotify(m, "", "unit", unit)
		if status != 1 || !strings.Contains(stderr, "is no service, socket or mount") || len(*texts) != 0 || len(m.Calls) != 0 {
			t.Errorf("%q: status = %d, stderr %q, calls %q, sent %q", unit, status, stderr, m.Calls, *texts)
		}
	}
}

// doctorSays makes m's doctor answer report with status code.
func doctorSays(m *effecttest.Machine, report string, code int) {
	r := effecttest.Result{Out: []byte(report)}
	if code != 0 {
		r.Err = effecttest.ExitError(code)
	}
	m.Results[doctorCmd+" --json"] = r
}

const (
	healthy = `{"errors":[],"checks":[{"name":"failed","status":"pass","hint":"h"}]}`
	failing = `{"errors":[],"checks":[{"name":"failed","status":"fail","hint":"systemctl list-units --state=failed lists them"}]}`
)

// The doctor's timer sends a change of verdict alone. A new host that passes sends nothing, and a
// fail sends once. A hint's change sends nothing, and the pass after it sends once.
func TestNotifyDoctorSendsAChangeOfVerdict(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	m := notifyHost(srv.URL)
	for _, c := range []struct {
		name, report string
		code         int
		sent         []string
	}{
		{"a new host that passes", healthy, 0, nil},
		{"a fail", failing, 1, []string{"box: the doctor fails:\n- failed: systemctl list-units --state=failed lists them"}},
		{"the same fail", failing, 1, nil},
		{"a new hint alone", strings.Replace(failing, "lists them", "lists", 1), 1, nil},
		{"the pass again", healthy, 0, []string{"box: the doctor passes again"}},
	} {
		doctorSays(m, c.report, c.code)
		*texts = nil
		status, stdout, stderr := runNotify(m, "", "doctor")
		if status != 0 || stdout != c.report || !slices.Equal(*texts, c.sent) {
			t.Errorf("%s: status = %d, stdout %q, stderr %q, sent %q; want 0, the report and %q", c.name, status, stdout, stderr, *texts, c.sent)
		}
	}
}

// A failed send keeps the old verdict, so the next run sends again, and the unit stays clean. A
// host with no bot sends nothing and keeps no verdict. A run with no report sends it, and exits 1.
func TestNotifyDoctorFailures(t *testing.T) {
	t.Parallel()
	down, _ := botAPI(t, http.StatusInternalServerError)
	m := notifyHost(down.URL)
	m.Files[notify.StateFile] = []byte("failed\n")
	doctorSays(m, healthy, 0)
	before := len(m.Calls)
	status, _, stderr := runNotify(m, "", "doctor")
	if kept := string(m.Files[notify.StateFile]); status != 0 || kept != "failed\n" || !strings.Contains(stderr, "the verdict goes unsent") || strings.Contains(stderr, botToken) {
		t.Errorf("a failed send: status = %d, kept %q, stderr %q", status, kept, stderr)
	}
	for _, call := range m.Calls[before:] {
		if strings.Contains(call, notify.StateFile) && call != "read "+notify.StateFile {
			t.Errorf("a failed send changed the verdict kept: %s", call)
		}
	}
	up, texts := botAPI(t, http.StatusOK)
	m.Files[notify.EnvFile] = []byte(strings.Replace(string(m.Files[notify.EnvFile]), down.URL, up.URL, 1))
	status, _, stderr = runNotify(m, "", "doctor")
	if kept := string(m.Files[notify.StateFile]); status != 0 || kept != "" || !slices.Equal(*texts, []string{"box: the doctor passes again"}) {
		t.Errorf("the run after a failed send: status = %d, kept %q, stderr %q, sent %q", status, kept, stderr, *texts)
	}
	m = notifyHost("")
	doctorSays(m, failing, 1)
	status, _, stderr = runNotify(m, "", "doctor")
	if _, kept := m.Files[notify.StateFile]; status != 0 || kept || !strings.Contains(stderr, "no bot") {
		t.Errorf("no bot: status = %d, kept %v, stderr %q", status, kept, stderr)
	}
	m = notifyHost(up.URL)
	*texts = nil
	doctorSays(m, "", 1)
	status, _, stderr = runNotify(m, "", "doctor")
	if status != 1 || !slices.Equal(*texts, []string{"box: the doctor fails:\n- no report"}) || !strings.Contains(stderr, "the doctor fails: no report") {
		t.Errorf("no report: status = %d, stderr %q, sent %q", status, stderr, *texts)
	}
}
