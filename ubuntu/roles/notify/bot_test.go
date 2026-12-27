package notify_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// sent is one request that the fake API took.
type sent struct {
	Path string
	Body struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}
}

// fakeAPI is a Bot API on loopback that answers each request with status and body, and keeps what
// it took.
func fakeAPI(t *testing.T, status int, body string) (*httptest.Server, *[]sent) {
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var s sent
		s.Path = r.URL.Path
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &s.Body); err != nil {
			t.Errorf("the body %q is no message: %v", data, err)
		}
		got = append(got, s)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func bot(api string) notify.Bot { return notify.Bot{API: api, Token: token, Chat: chat, Host: "box"} }

func TestSendPostsTheTextToTheChat(t *testing.T) {
	t.Parallel()
	srv, got := fakeAPI(t, http.StatusOK, `{"ok":true,"result":{}}`)
	if err := bot(srv.URL+"/").Send(t.Context(), "ws-fans.service failed"); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("the API took %d requests, want 1", len(*got))
	}
	s := (*got)[0]
	if s.Path != "/bot"+token+"/sendMessage" || s.Body.ChatID != chat || s.Body.Text != "box: ws-fans.service failed" {
		t.Errorf("the API took %+v", s)
	}
}

// Each error that a send can meet holds no token: an answer that echoes the path, a closed port, and
// a server slower than the default client's timeout. The last case alone shortens that timeout. The
// closed port is 1, as the port of a server just closed may go to another test's.
func TestASendsErrorHoldsNoToken(t *testing.T) { //nolint:paralleltest // it sets timeout, which other tests read
	echo, _ := fakeAPI(t, http.StatusUnauthorized, `{"ok":false,"error_code":401,"description":"Unauthorized: /bot`+token+`/sendMessage"}`)
	done := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(done) })
	for _, c := range []struct {
		name, api, want string
		timeout         time.Duration
	}{
		{"a 401", echo.URL, "the bot's API answered 401: Unauthorized: /bot<token>/sendMessage", time.Minute},
		{"a closed port", "http://127.0.0.1:1", "cannot reach 127.0.0.1:1 of WS_NOTIFY_API: ", time.Minute},
		{"a timeout", slow.URL, "cannot reach " + strings.TrimPrefix(slow.URL, "http://") + " of WS_NOTIFY_API: ", 50 * time.Millisecond},
	} {
		restore := notify.FixTimeout(c.timeout)
		err := bot(c.api).Send(t.Context(), "text")
		restore()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Send = %v, want %q", c.name, err, c.want)
		}
		if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "made-up")) {
			t.Errorf("%s: the error %q holds the token", c.name, err)
		}
	}
}

func TestSendCutsALongText(t *testing.T) {
	t.Parallel()
	srv, got := fakeAPI(t, http.StatusOK, `{"ok":true}`)
	if err := bot(srv.URL).Send(t.Context(), strings.Repeat("é", 5000)); err != nil {
		t.Fatal(err)
	}
	text := (*got)[0].Body.Text
	if n := utf8.RuneCountInString(text); n != 4000 || !strings.HasSuffix(text, "é…") || !utf8.ValidString(text) {
		t.Errorf("the text sent has %d runes and ends %q, want 4000 ending in an ellipsis", n, text[len(text)-8:])
	}
}

func TestLoadReadsTheFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if _, ok, err := notify.Load(m, "box"); ok || err != nil {
		t.Errorf("Load with no file = %v, %v; want no bot", ok, err)
	}
	m.Files[notify.EnvFile] = []byte("# header\n" + lines(token, chat, "https://api.telegram.org"))
	b, ok, err := notify.Load(m, "box")
	if !ok || err != nil || b.Token != token || b.Chat != chat || b.API != "https://api.telegram.org" || b.Host != "box" {
		t.Errorf("Load = %+v, %v, %v", b, ok, err)
	}
	m.Files[notify.EnvFile] = []byte(lines(token, "", "https://api.telegram.org"))
	if _, _, err := notify.Load(m, "box"); err == nil || !strings.Contains(err.Error(), notify.ChatVar) || strings.Contains(err.Error(), token) {
		t.Errorf("Load with no chat = %v, want the chat named and no token", err)
	}
}

func TestHostNameIsTheKernels(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if got := notify.HostName(m); got != "a host" {
		t.Errorf("HostName with none = %q", got)
	}
	m.Files["/proc/sys/kernel/hostname"] = []byte("box\n")
	if got := notify.HostName(m); got != "box" {
		t.Errorf("HostName = %q, want box", got)
	}
}
