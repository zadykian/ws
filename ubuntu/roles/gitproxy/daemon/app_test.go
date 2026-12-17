package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// clock is a time that the test moves.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// The App finds its installation once and mints a token once an hour. It mints the next before the
// hour ends. Each JWT holds the client ID and ten minutes at most.
func TestTheAppMintsBeforeTheTokenEnds(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	rt := u.transport("140.82.112.6")
	clk := &clock{time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	u.app.expires = clk.t.Add(time.Hour)
	a := testApp(clk.now)
	for range 2 {
		if got, err := a.Token(context.Background(), rt); err != nil || got != testToken {
			t.Fatalf("Token = %q, %v; want %q", got, err, testToken)
		}
	}
	if u.app.lookups != 1 || u.app.mints != 1 {
		t.Errorf("%d lookups and %d mints, want one each", u.app.lookups, u.app.mints)
	}
	if c := u.app.claims; c.Iss != AppClientID || c.Iat != clk.t.Add(-time.Minute).Unix() || c.Exp-c.Iat > 600 || c.Exp <= clk.t.Unix() {
		t.Errorf("the JWT's claims are %+v, want the client ID, a start a minute back and ten minutes at most", c)
	}
	clk.t = clk.t.Add(54 * time.Minute)
	u.app.expires = clk.t.Add(time.Hour)
	if _, err := a.Token(context.Background(), rt); err != nil || u.app.mints != 1 {
		t.Errorf("at 54 minutes: %v, %d mints, want the first token still", err, u.app.mints)
	}
	clk.t = clk.t.Add(2 * time.Minute)
	if _, err := a.Token(context.Background(), rt); err != nil || u.app.mints != 2 || u.app.lookups != 1 {
		t.Errorf("past 55 minutes: %v, %d mints, %d lookups, want a second mint and no second lookup", err, u.app.mints, u.app.lookups)
	}
}

// The reviewer App's JWT names its own client ID, so that GitHub mints its installation's token.
func TestTheReviewerAppSignsAsItself(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	clk := &clock{time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	u.app.expires = clk.t.Add(time.Hour)
	a, err := ParseApp(ReviewAppClientID, testKeyPEM())
	if err != nil {
		t.Fatal(err)
	}
	a.now = clk.now
	if got, err := a.Token(context.Background(), u.transport("140.82.112.6")); err != nil || got != testToken {
		t.Fatalf("Token = %q, %v; want %q", got, err, testToken)
	}
	if u.app.claims.Iss != ReviewAppClientID {
		t.Errorf("the JWT's issuer is %q, want the reviewer App's client ID", u.app.claims.Iss)
	}
}

// Calls at once wait for one another, so one mint serves them all.
func TestCallsAtOnceMintOnce(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	rt := u.transport("140.82.112.6")
	a := testApp(time.Now)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if got, err := a.Token(context.Background(), rt); err != nil || got != testToken {
				t.Errorf("Token = %q, %v", got, err)
			}
		})
	}
	wg.Wait()
	if u.app.mints != 1 {
		t.Errorf("%d mints, want one", u.app.mints)
	}
}

// A failure gives an error that holds no key, JWT, token or body, and the next call after the wait
// tries again, finding the installation anew.
func TestAFailedMintErrsWithNoSecretAndIsTriedAgain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(*fakeApp)
	}{
		{"no installation", func(f *fakeApp) { f.installations = nil }},
		{"two installations", func(f *fakeApp) { f.installations = []int64{7, 8} }},
		{"a refused mint", func(f *fakeApp) { f.failMint = http.StatusForbidden }},
	}
	for _, c := range cases {
		u := newUpstream(t, ok)
		rt := u.transport("140.82.112.6")
		clk := &clock{time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
		u.app.expires = clk.t.Add(time.Hour)
		c.setup(u.app)
		a := testApp(clk.now)
		_, err := a.Token(context.Background(), rt)
		if err == nil {
			t.Fatalf("%s: no error", c.name)
		}
		for _, secret := range []string{"made-up-body", testToken, string(testKeyPEM()[30:60]), "eyJ"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error %q holds %q", c.name, err, secret)
			}
		}
		before := u.app.lookups
		u.app.installations = []int64{7}
		clk.t = clk.t.Add(retryFirst)
		if got, err := a.Token(context.Background(), rt); err != nil || got != testToken || u.app.lookups != before+1 {
			t.Errorf("%s: then Token = %q, %v after %d lookups, want a token and one more lookup than %d",
				c.name, got, err, u.app.lookups, before)
		}
	}
}

// A renewal that fails leaves the held token to serve until a minute before it ends. Past that, the
// call fails.
func TestAFailedRenewalKeepsTheHeldToken(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	rt := u.transport("140.82.112.6")
	clk := &clock{time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	u.app.expires = clk.t.Add(time.Hour)
	a := testApp(clk.now)
	if _, err := a.Token(context.Background(), rt); err != nil {
		t.Fatal(err)
	}
	for _, left := range []time.Duration{4 * time.Minute, time.Minute + time.Second} {
		clk.t = u.app.expires.Add(-left)
		u.app.failMint = http.StatusServiceUnavailable
		if got, err := a.Token(context.Background(), rt); err != nil || got != testToken || u.app.failMint != 0 {
			t.Errorf("%s before the end, a refused renewal: Token = %q, %v; want the held token", left, got, err)
		}
	}
	clk.t = u.app.expires.Add(-time.Minute)
	u.app.failMint = http.StatusServiceUnavailable
	if got, err := a.Token(context.Background(), rt); err == nil || got != "" || !strings.Contains(err.Error(), "503") {
		t.Errorf("a minute before the end: Token = %q, %v; want the refusal", got, err)
	}
}

// A failed mint holds the next back for retryFirst, doubled at each failure in a row up to
// retryMost, and a mint ends the wait. A call that its guest dropped holds none back.
func TestAFailedMintHoldsTheNextBack(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	rt := u.transport("140.82.112.6")
	clk := &clock{time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	u.app.expires = clk.t.Add(time.Hour)
	a := testApp(clk.now)
	fail := func() {
		u.app.failMint = http.StatusServiceUnavailable
		if _, err := a.Token(context.Background(), rt); err == nil || u.app.failMint != 0 {
			t.Fatalf("a refused mint at %s: %v, want an error", clk.t.Format(time.TimeOnly), err)
		}
	}
	heldBack := func(wait time.Duration) {
		clk.t = clk.t.Add(wait - time.Millisecond)
		lookups := u.app.lookups
		if _, err := a.Token(context.Background(), rt); err == nil || !strings.Contains(err.Error(), "503") || u.app.lookups != lookups {
			t.Errorf("%s after a failure: %v after %d lookups, want the refusal and no call", wait, err, u.app.lookups-lookups)
		}
		clk.t = clk.t.Add(time.Millisecond)
	}
	fail()
	heldBack(retryFirst)
	fail()
	heldBack(2 * retryFirst)
	if got, err := a.Token(context.Background(), rt); err != nil || got != testToken || a.wait != 0 {
		t.Errorf("after the wait: Token = %q, %v, wait %s; want a token and no wait", got, err, a.wait)
	}

	a = testApp(clk.now)
	for range 10 {
		fail()
		clk.t = a.retryAt
	}
	if a.wait != retryMost {
		t.Errorf("after ten failures the wait is %s, want %s", a.wait, retryMost)
	}

	a = testApp(clk.now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Token(ctx, rt); err == nil {
		t.Error("a dropped call: no error")
	}
	if got, err := a.Token(context.Background(), rt); err != nil || got != testToken {
		t.Errorf("after a dropped call: Token = %q, %v; want a mint at once", got, err)
	}
}

// A redirect of GitHub's API is no call to follow: the JWT goes to the API alone.
func TestARedirectOfTheAPIIsNotFollowed(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	u.app.redirect = true
	if _, err := testApp(time.Now).Token(context.Background(), u.transport("140.82.112.6")); err == nil || len(u.calls) != 0 {
		t.Errorf("Token's error = %v after %d calls elsewhere, want an error and none", err, len(u.calls))
	}
}

// A JWT of another key is 401, and its error names the status alone.
func TestAnotherKeyIsRefused(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, ok)
	other := testApp(time.Now)
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other.key = k
	if _, err := other.Token(context.Background(), u.transport("140.82.112.6")); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("Token's error = %v, want GitHub's 401", err)
	}
}

// ParseApp takes a PKCS#1 RSA key's PEM, with whitespace around it, and no other text. Its error
// holds no byte of the input.
func TestParseAppTakesPKCS1Only(t *testing.T) {
	t.Parallel()
	pkcs8, err := x509.MarshalPKCS8PrivateKey(testKey())
	if err != nil {
		t.Fatal(err)
	}
	good := testKeyPEM()
	if _, err := ParseApp(AppClientID, append(append([]byte("\n"), good...), "\n\n"...)); err != nil {
		t.Errorf("a PEM with whitespace around it: %v", err)
	}
	for name, in := range map[string][]byte{
		"empty":    nil,
		"text":     []byte("made-up-secret-text"),
		"pkcs8":    pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}),
		"garbage":  pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("made-up-secret-text")}),
		"one line": bytes.ReplaceAll(good, []byte("\n"), []byte(" ")),
	} {
		_, err := ParseApp(AppClientID, in)
		if err == nil || strings.Contains(err.Error(), "made-up-secret-text") {
			t.Errorf("%s: error %v, want one with no input", name, err)
		}
	}
}
