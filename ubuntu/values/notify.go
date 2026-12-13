package values

import (
	"fmt"
	"net/url"
	"strconv"
)

// Notify is the notify role's key: the base of the Telegram bot's API, which the bot's token joins
// in the path of each request.
type Notify struct {
	API string `yaml:"WS_NOTIFY_API"`
}

// defaultNotify is Telegram's own API.
func defaultNotify() Notify { return Notify{API: "https://api.telegram.org"} }

// check refuses a base that would carry the token in the clear, or that a path or a query would
// change. http stays for a listener on loopback, as CI's stand-in for the API is.
func (n Notify) check() error {
	u, err := url.Parse(n.API)
	bad := err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || u.Hostname() == ""
	if !bad && u.Port() != "" {
		port, perr := strconv.Atoi(u.Port())
		bad = perr != nil || port < 1 || port > 65535
	}
	loopback := u != nil && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost")
	if !bad && (u.Scheme == "https" || u.Scheme == "http" && loopback) {
		return nil
	}
	return fmt.Errorf("WS_NOTIFY_API %q is not https://HOST[:PORT], or http:// to 127.0.0.1, ::1 or localhost", n.API)
}
