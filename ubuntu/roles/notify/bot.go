package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
)

const (
	// APIVar is EnvFile's line of the API's base, from the value of that name.
	APIVar = "WS_NOTIFY_API"
	// maxRunes keeps a message under Telegram's cap, 4096, with room for the host's name.
	maxRunes = 4000
	// hostFile is the running kernel's host name, as hostname prints it.
	hostFile = "/proc/sys/kernel/hostname"
)

// timeout bounds a send, as the notifier of a failed unit must not hang on a bot that hangs. A test
// shortens it.
var timeout = 10 * time.Second

// Bot is the host's Telegram bot, which sends to one chat. Token stays out of each error it returns.
type Bot struct {
	API, Token, Chat string
	// Host is the host's name, which starts each message.
	Host string
	// Client sends the requests. Nil takes one with a timeout of 10 s.
	Client *http.Client
}

// Load reads the bot from EnvFile, and reports false where the file is missing: the host has no
// token. A file that lacks a line fails, naming the file and the line alone.
func Load(m effect.Machine, host string) (Bot, bool, error) {
	if _, err := m.ReadRootFile(EnvFile); errors.Is(err, fs.ErrNotExist) {
		return Bot{}, false, nil
	} else if err != nil {
		return Bot{}, false, err
	}
	b := Bot{Host: host}
	for _, v := range []struct {
		name string
		to   *string
	}{{TokenVar, &b.Token}, {ChatVar, &b.Chat}, {APIVar, &b.API}} {
		value, err := kind.EnvVar(m, EnvFile, v.name)
		if err != nil {
			return Bot{}, false, err
		}
		if value == "" {
			return Bot{}, false, fmt.Errorf("%s sets no %s: run the host's setup with its secrets", EnvFile, v.name)
		}
		*v.to = value
	}
	return b, true, nil
}

// HostName returns the host's name, or "a host" where the kernel gives none, so that a message
// still goes.
func HostName(m effect.Machine) string {
	text, err := m.ReadFile(hostFile)
	if name := strings.TrimSpace(string(text)); err == nil && name != "" {
		return name
	}
	return "a host"
}

// Send posts text to the chat, the host's name first, cut to maxRunes. The token sits in the URL's
// path, which a *url.Error prints, so an error keeps the URL's cause alone.
func (b Bot) Send(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]string{"chat_id": b.Chat, "text": cut(b.Host+": "+text, maxRunes)})
	if err != nil {
		return err
	}
	base := strings.TrimSuffix(b.API, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+b.Token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return b.hide(fmt.Errorf("%s %q is no URL's base", APIVar, base))
	}
	req.Header.Set("Content-Type", "application/json")
	client := b.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return b.hide(fmt.Errorf("cannot reach %s of %s: %s", req.URL.Host, APIVar, err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode/100 == 2 {
		return nil
	}
	var reply struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal(answer, &reply)
	return b.hide(fmt.Errorf("the bot's API answered %d: %s", resp.StatusCode, reply.Description))
}

// hide puts <token> in place of the token in err's text, and keeps no wrapped error that could
// print it.
func (b Bot) hide(err error) error {
	if b.Token == "" {
		return errors.New(err.Error())
	}
	return errors.New(strings.ReplaceAll(err.Error(), b.Token, "<token>"))
}

// cut ends a text of over most characters with an ellipsis, at a rune's edge.
func cut(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}
	return string(runes[:most-1]) + "…"
}
