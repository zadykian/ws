package host

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// notifyBot is a fake of Telegram's Bot API on loopback. It keeps each request's path and body in
// memory alone, and logs nothing, as a path holds the token.
type notifyBot struct {
	server *http.Server
	// listen is why the fake listens nowhere.
	listen error
	mu     sync.Mutex
	sent   []notifyMessage
}

// notifyMessage is a request that the fake took: its path, and its text and chat.
type notifyMessage struct {
	path, text, chat string
}

// notifyStart starts the fake. Where it cannot listen, the case that waits for it fails.
func notifyStart() *notifyBot {
	b := &notifyBot{}
	b.server = &http.Server{Handler: b, ReadHeaderTimeout: 10 * time.Second}
	l, err := net.Listen("tcp", notifyAPI)
	if err != nil {
		b.listen = err
		return b
	}
	go func() { _ = b.server.Serve(l) }()
	return b
}

// ServeHTTP keeps a POST and answers as the Bot API does. A body that is no JSON is kept by none.
func (b *notifyBot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	var body struct {
		Text string          `json:"text"`
		Chat json.RawMessage `json:"chat_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	chat := string(body.Chat)
	var named string
	if json.Unmarshal(body.Chat, &named) == nil {
		chat = named
	}
	b.mu.Lock()
	b.sent = append(b.sent, notifyMessage{path: r.URL.Path, text: body.Text, chat: chat})
	b.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
}

// messages gives the requests that the fake took.
func (b *notifyBot) messages() []notifyMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.sent)
}

// count gives how many messages hold a text that match says.
func (b *notifyBot) count(match func(string) bool) int {
	n := 0
	for _, m := range b.messages() {
		if match(m.text) {
			n++
		}
	}
	return n
}

// took is a probe that holds where the fake took n messages of the text. Its error lists the texts
// that the fake took, as a near miss, such as another result, names its cause.
func (b *notifyBot) took(n int, text string) func(context.Context) error {
	return func(context.Context) error {
		got := b.count(func(t string) bool { return t == text })
		if got != n {
			var texts []string
			for _, m := range b.messages() {
				texts = append(texts, strconv.Quote(m.text))
			}
			return fmt.Errorf("got %d messages of %q, want %d; the fake took: %s", got, text, n, strings.Join(texts, ", "))
		}
		return nil
	}
}

// addressed is a probe that holds where each request went to the token's path, for the chat. It
// names neither.
func (b *notifyBot) addressed(token, chat string) func(context.Context) error {
	return func(context.Context) error {
		var paths, chats []string
		for _, m := range b.messages() {
			paths, chats = append(paths, m.path), append(chats, m.chat)
		}
		slices.Sort(paths)
		slices.Sort(chats)
		if !slices.Equal(slices.Compact(paths), []string{"/bot" + token + "/sendMessage"}) {
			return fmt.Errorf("the %d requests went to other paths than the token's alone", len(paths))
		}
		if !slices.Equal(slices.Compact(chats), []string{chat}) {
			return fmt.Errorf("the %d requests went to other chats than the seeded alone", len(chats))
		}
		return nil
	}
}
