package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// storedBound bounds the wait for ClickHouse to hold what a side sent.
	storedBound = time.Minute
	// storedStep is how often the wait asks ClickHouse.
	storedStep = 5 * time.Second
	// signozLogs and signozSpans are SigNoz's tables of logs and of spans.
	signozLogs  = "signoz_logs.distributed_logs_v2"
	signozSpans = "signoz_traces.distributed_signoz_index_v3"
)

// shapes are tokens made up at run time, of the shapes alone, so that no file holds one: a
// personal token, a user's and a refresh token. Each side's lines carry its mark.
type shapes struct {
	mark, token, user, refresh string
	now                        int64
}

// randomHex gives 32 random hex digits, as a UUID less its dashes.
func randomHex() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// redaction checks that the collectors, a guest's and the host's own, mask a token's shape
// (ubuntu/roles/otelcol/README.md#the-tokens-shapes). main and the host send tokens' shapes in a
// span, logs and journal lines, and each reaches the host's SigNoz as ****.
func redaction(t *testing.T) {
	t.Helper()
	e2e.Script(t, "a token from main or the host reaches SigNoz masked", func(t *testing.T) {
		s := shapes{
			mark:    "ws-redact-" + randomHex()[:8],
			token:   "ghp_" + randomHex() + "abcd",
			user:    "ghu_" + randomHex() + "abcd",
			refresh: "ghr_" + randomHex() + randomHex() + "abcdefghijkl",
			now:     time.Now().UnixNano(),
		}
		e2e.Fatal(t, s.send(t.Context(), "main"))
		e2e.Fatal(t, s.send(t.Context(), "host"))
		e2e.Check(t, "a token in a span, a log, a list and a journal line reaches SigNoz masked, from main and the host",
			func(ctx context.Context) error {
				if err := s.masked(ctx, "main", "guest"); err != nil {
					return err
				}
				if err := s.masked(ctx, "host", "host"); err != nil {
					return err
				}
				// No token reached SigNoz in a body or an attribute either.
				for _, token := range []string{s.token, s.user, s.refresh} {
					has := "arrayExists(v -> position(v, '" + token + "') > 0, mapValues(attributes_string))"
					if err := stored(ctx, "a token anywhere", "SELECT (SELECT count() FROM "+signozLogs+
						" WHERE position(body, '"+token+"') > 0 OR "+has+") + (SELECT count() FROM "+signozSpans+
						" WHERE "+has+")", "0"); err != nil {
						return err
					}
				}
				return nil
			})
	})
}

// on gives the arguments that run a command on the host, or in the guest where.
func on(where string, args ...string) []string {
	if where == "host" {
		return args
	}
	return append([]string{"incus", "exec", where, "--"}, args...)
}

// post sends body to the collector's OTLP/HTTP receiver of kind, from where.
func post(ctx context.Context, where, kind, body string) error {
	return e2e.Cmd{Args: on(where, "curl", "--silent", "--show-error", "--fail", "--max-time", "10",
		"-H", "Content-Type: application/json", "--data-binary", "@-", "http://127.0.0.1:4318/v1/"+kind),
		Stdin: strings.NewReader(body)}.Run(ctx).Exits(0)
}

// send sends each shape from where. The logs name the host as their source, which a guest's must not
// keep, and one holds the token inside a list.
func (s shapes) send(ctx context.Context, where string) error {
	m := s.mark + "-" + where
	logs := fmt.Sprintf(`{"resourceLogs":[{"resource":{"attributes":[{"key":"ws.source","value":{"stringValue":"host"}}]},
 "scopeLogs":[{"logRecords":[{"timeUnixNano":"%[2]d","body":{"stringValue":"%[1]s-log %[3]s"}},
 {"timeUnixNano":"%[2]d","body":{"stringValue":"%[1]s-shapes %[4]s %[5]s"}},
 {"timeUnixNano":"%[2]d","body":{"stringValue":"%[1]s-list"},"attributes":[{"key":"ws.list",
  "value":{"arrayValue":{"values":[{"stringValue":"token %[3]s"}]}}}]}]}]}]}
`, m, s.now, s.token, s.user, s.refresh)
	if err := post(ctx, where, "logs", logs); err != nil {
		return err
	}
	traces := fmt.Sprintf(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"%s","spanId":"%s",
 "name":"%s-span","kind":1,"startTimeUnixNano":"%d","endTimeUnixNano":"%d",
 "attributes":[{"key":"ws.check","value":{"stringValue":"token %s"}}]}]}]}]}
`, randomHex(), randomHex()[:16], m, s.now, s.now+1000000, s.token)
	if err := post(ctx, where, "traces", traces); err != nil {
		return err
	}
	if err := e2e.Run(ctx, on(where, "logger", "-p", "user.info", "-t", "ws-redact", m+"-journal "+s.token)...).Exits(0); err != nil {
		return err
	}
	// journalctl gives a line with a non-printable byte as numbers, which the receiver makes text.
	escaped := m + "-escape \x1b[1m" + s.token + "\x1b[0m\n"
	return e2e.Cmd{Args: on(where, "systemd-cat", "-t", "ws-redact", "-p", "info"), Stdin: strings.NewReader(escaped)}.Run(ctx).Exits(0)
}

// masked reads what where sent back from ClickHouse, each with **** in place of a token. source is
// the ws.source that its logs hold there.
func (s shapes) masked(ctx context.Context, where, source string) error {
	m := s.mark + "-" + where
	for _, c := range [][3]string{
		{where + "'s log", "SELECT body FROM " + signozLogs + " WHERE body LIKE '" + m + "-log %'", m + "-log ****"},
		{where + "'s user and refresh tokens", "SELECT body FROM " + signozLogs + " WHERE body LIKE '" + m + "-shapes %'", m + "-shapes **** ****"},
		{where + "'s list", "SELECT position(attributes_string['ws.list'], '****') > 0 FROM " + signozLogs + " WHERE body = '" + m + "-list'", "1"},
		{where + "'s source", "SELECT resources_string['ws.source'] FROM " + signozLogs + " WHERE body = '" + m + "-list'", source},
		{where + "'s journal line", "SELECT body FROM " + signozLogs + " WHERE body LIKE '" + m + "-journal %'", m + "-journal ****"},
		{where + "'s line with an escape", "SELECT position(body, '****') > 0 FROM " + signozLogs + " WHERE startsWith(body, '" + m + "-escape ')", "1"},
		{where + "'s span", "SELECT attributes_string['ws.check'] FROM " + signozSpans + " WHERE name = '" + m + "-span'", "token ****"},
	} {
		if err := stored(ctx, c[0], c[1], c[2]); err != nil {
			return err
		}
	}
	return nil
}

// stored waits up to a minute for ClickHouse to answer the query with want, its stderr in the answer.
func stored(ctx context.Context, name, query, want string) error {
	return e2e.Poll(ctx, storedBound, storedStep, func(ctx context.Context) error {
		got := e2e.Cmd{Args: clickhouse(query), Show: io.Discard}.Run(ctx).Text()
		if got != want {
			return fmt.Errorf("%s: SigNoz answered %q, want %q", name, got, want)
		}
		return nil
	})
}
