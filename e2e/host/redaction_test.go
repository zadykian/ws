package host

import (
	"bytes"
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
	now                        time.Time
}

// randomBytes gives n random bytes.
func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// randomHex gives 32 random hex digits, as a UUID less its dashes.
func randomHex() string { return hex.EncodeToString(randomBytes(16)) }

// redaction checks that the host's collector masks a token's shape in its own data and in a guest's
// (ubuntu/roles/otelcol/README.md#the-tokens-shapes). main and the host send tokens' shapes in a
// span and logs, and the host in journal lines too. Each reaches SigNoz as ****.
func redaction(t *testing.T) {
	t.Helper()
	e2e.Script(t, "a token from main or the host reaches SigNoz masked", func(t *testing.T) {
		s := shapes{
			mark:    "ws-redact-" + randomHex()[:8],
			token:   "ghp_" + randomHex() + "abcd",
			user:    "ghu_" + randomHex() + "abcd",
			refresh: "ghr_" + randomHex() + randomHex() + "abcdefghijkl",
			now:     time.Now(),
		}
		e2e.Fatal(t, s.send(t.Context(), "main"))
		e2e.Fatal(t, s.send(t.Context(), "host"))
		e2e.Fatal(t, s.journal(t.Context()))
		e2e.Check(t, "a token in a span, a log and a list from main and the host, and in the host's journal, reaches SigNoz masked",
			func(ctx context.Context) error {
				if err := s.masked(ctx, "main", "guest"); err != nil {
					return err
				}
				if err := s.masked(ctx, "host", "host"); err != nil {
					return err
				}
				if err := s.journalMasked(ctx); err != nil {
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

// post sends the request of the signal to the collector from where: by gRPC from a guest, and by
// HTTP on the host.
func post(ctx context.Context, where string, signal otlpSignal, request []byte) error {
	if where != "host" {
		return exportTaken(ctx, e2e.Cmd{Args: on(where, grpcExport("127.0.0.1:4317", signal)...)}, request)
	}
	return e2e.Cmd{Args: []string{"curl", "--silent", "--show-error", "--fail", "--max-time", "10",
		"-H", "Content-Type: application/x-protobuf", "--data-binary", "@-", "http://127.0.0.1:4318" + signal.path},
		Stdin: bytes.NewReader(request)}.Run(ctx).Exits(0)
}

// send sends each shape from where. The logs name the host as their source, which a guest's must not
// keep, and one holds the token inside a list.
func (s shapes) send(ctx context.Context, where string) error {
	m := s.mark + "-" + where
	logs := otlpRequest(attribute("ws.source", textValue("host")),
		logRecord(m+"-log "+s.token, s.now),
		logRecord(m+"-shapes "+s.user+" "+s.refresh, s.now),
		logRecord(m+"-list", s.now, attribute("ws.list", listValue("token "+s.token))))
	if err := post(ctx, where, otlpLogs, logs); err != nil {
		return err
	}
	traces := otlpRequest(nil, span(m+"-span", randomBytes(16), randomBytes(8), s.now,
		attribute("ws.check", textValue("token "+s.token))))
	return post(ctx, where, otlpTraces, traces)
}

// journal writes two lines with the token to the host's journal, which its collector reads. A guest's
// journal stays in the guest.
func (s shapes) journal(ctx context.Context) error {
	if err := e2e.Run(ctx, "logger", "-p", "user.info", "-t", "ws-redact", s.mark+"-journal "+s.token).Exits(0); err != nil {
		return err
	}
	// journalctl gives a line with a non-printable byte as numbers, which the receiver makes text.
	escaped := s.mark + "-escape \x1b[1m" + s.token + "\x1b[0m\n"
	return e2e.Cmd{Args: []string{"systemd-cat", "-t", "ws-redact", "-p", "info"}, Stdin: strings.NewReader(escaped)}.Run(ctx).Exits(0)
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
		{where + "'s span", "SELECT attributes_string['ws.check'] FROM " + signozSpans + " WHERE name = '" + m + "-span'", "token ****"},
	} {
		if err := stored(ctx, c[0], c[1], c[2]); err != nil {
			return err
		}
	}
	return nil
}

// journalMasked reads the journal's two lines back from ClickHouse, with **** in place of the token.
func (s shapes) journalMasked(ctx context.Context) error {
	if err := stored(ctx, "the journal's line", "SELECT body FROM "+signozLogs+" WHERE body LIKE '"+s.mark+"-journal %'",
		s.mark+"-journal ****"); err != nil {
		return err
	}
	return stored(ctx, "the journal's line with an escape", "SELECT position(body, '****') > 0 FROM "+signozLogs+
		" WHERE startsWith(body, '"+s.mark+"-escape ')", "1")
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
