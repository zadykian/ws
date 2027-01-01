package daemon

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// AppClientID is the client ID of the GitHub App ws-author, the issuer of its JWTs, and
// ReviewAppClientID that of the reviewer App ws-review. Each names its App and is no secret.
const (
	AppClientID       = "Iv23liHASZhbmjysUNK4"
	ReviewAppClientID = "Iv23li2TCIwmubkWLkpu"
)

const (
	apiURL = "https://api.github.com"
	// A JWT starts a minute before this host's clock, for a clock that runs behind.
	// It ends within the ten minutes that GitHub allows.
	jwtBackdate = time.Minute
	jwtLife     = 9 * time.Minute
	// renewBefore is how long before a token ends that the next one is minted.
	renewBefore = 5 * time.Minute
	// After a failed renewal the held token serves until a minute before it ends, for a clock that
	// runs behind GitHub's.
	lastUse = time.Minute
	// A failed mint holds the next back for retryFirst, doubled at each failure in a row up to
	// retryMost. So the guest's calls do not press GitHub's API while it refuses.
	retryFirst = 2 * time.Second
	retryMost  = time.Minute
	// maxAnswer caps what the git proxy reads of GitHub's answer to a mint.
	maxAnswer = 1 << 20
)

// App is the GitHub App's way to a token: its private key signs a JWT, which GitHub trades for the
// installation's token of an hour. It keeps the installation and the token in memory, and mints the
// next token before the hour ends. Its zero value is no App: ParseApp makes one.
//
// failed is the last mint's error, which holds the next mint back until retryAt, wait after it.
type App struct {
	clientID string
	key      *rsa.PrivateKey
	now      func() time.Time

	mu           sync.Mutex
	installation int64
	token        string
	expires      time.Time
	failed       error
	wait         time.Duration
	retryAt      time.Time
	// refused is why the App has no key, where RefusedApp made it.
	refused error
}

// RefusedApp returns an App that mints no token and gives cause at each call for one. An App with a
// bad key so refuses its own calls, and the git proxy serves the rest.
func RefusedApp(cause error) *App { return &App{refused: cause} }

// ParseApp reads the private key of the App clientID from its PEM, PKCS#1 as GitHub issues it. No
// error holds a byte of the PEM.
func ParseApp(clientID string, pemKey []byte) (*App, error) {
	block, _ := pem.Decode(pemKey)
	if block == nil || block.Type != "RSA PRIVATE KEY" {
		return nil, errors.New("the App's key is no PEM block of an RSA PRIVATE KEY")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the App's key is no PKCS#1 RSA private key")
	}
	return &App{clientID: clientID, key: key, now: time.Now}, nil
}

// Token gives the installation's token, minted by rt's calls to GitHub's API and kept until shortly
// before it ends. Calls to it wait for one another, so a token is minted once. A failed mint holds
// the next back, and the held token serves while it lasts.
func (a *App) Token(ctx context.Context, rt http.RoundTripper) (string, error) {
	if a.refused != nil {
		return "", a.refused
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && a.now().Add(renewBefore).Before(a.expires) {
		return a.token, nil
	}
	if a.now().Before(a.retryAt) {
		return a.held(fmt.Errorf("no mint until %s after %w", a.retryAt.UTC().Format(time.TimeOnly), a.failed))
	}
	token, expires, err := a.next(ctx, rt)
	if err != nil {
		// A call that its guest dropped is no failure of GitHub's.
		if ctx.Err() == nil {
			a.wait = min(max(2*a.wait, retryFirst), retryMost)
			a.failed, a.retryAt = err, a.now().Add(a.wait)
		}
		return a.held(err)
	}
	a.token, a.expires = token, expires
	a.failed, a.wait, a.retryAt = nil, 0, time.Time{}
	return token, nil
}

// held gives the held token where it lasts a minute more, and err where it does not.
func (a *App) held(err error) (string, error) {
	if a.token != "" && a.now().Add(lastUse).Before(a.expires) {
		return a.token, nil
	}
	return "", err
}

// next mints the next token, and finds the installation first where none is known.
func (a *App) next(ctx context.Context, rt http.RoundTripper) (string, time.Time, error) {
	jwt, err := a.jwt()
	if err != nil {
		return "", time.Time{}, err
	}
	// A redirect of the API is no call to make: the JWT goes to api.github.com alone.
	c := &http.Client{Transport: rt, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if a.installation == 0 {
		if a.installation, err = installation(ctx, c, jwt); err != nil {
			return "", time.Time{}, err
		}
	}
	token, expires, err := mint(ctx, c, jwt, a.installation)
	if err != nil {
		// The installation may be gone or new: find it again at the next call.
		a.installation = 0
	}
	return token, expires, err
}

// jwt signs the App's JWT, RS256, by the key.
func (a *App) jwt() (string, error) {
	now := a.now()
	claims, err := json.Marshal(map[string]any{
		"iss": a.clientID, "iat": now.Add(-jwtBackdate).Unix(), "exp": now.Add(jwtLife).Unix(),
	})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", errors.New("the App's JWT is not signed")
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// installation gives the ID of the App's one installation: the App installs on its owner's account
// alone.
func installation(ctx context.Context, c *http.Client, jwt string) (int64, error) {
	var list []struct {
		ID int64 `json:"id"`
	}
	if err := ask(ctx, c, jwt, http.MethodGet, "/app/installations", http.StatusOK, &list); err != nil {
		return 0, err
	}
	if len(list) != 1 {
		return 0, fmt.Errorf("the App has %d installations, want one", len(list))
	}
	return list[0].ID, nil
}

// mint asks for the installation's token, which holds the installation's repositories and
// permissions, and when it ends.
func mint(ctx context.Context, c *http.Client, jwt string, id int64) (string, time.Time, error) {
	var out struct {
		Token   string    `json:"token"`
		Expires time.Time `json:"expires_at"`
	}
	path := "/app/installations/" + strconv.FormatInt(id, 10) + "/access_tokens"
	if err := ask(ctx, c, jwt, http.MethodPost, path, http.StatusCreated, &out); err != nil {
		return "", time.Time{}, err
	}
	if out.Token == "" || out.Expires.IsZero() {
		return "", time.Time{}, errors.New("GitHub's answer to the mint holds no token")
	}
	return out.Token, out.Expires, nil
}

// ask calls GitHub's API as the App, and decodes an answer of status want into out. An error holds
// the call's path and the answer's status, never the JWT or a body.
func ask(ctx context.Context, c *http.Client, jwt, method, path string, want int, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, apiURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != want {
		return fmt.Errorf("%s %s: GitHub answered %d, want %d", method, path, resp.StatusCode, want)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(out); err != nil {
		return fmt.Errorf("%s %s: the answer is no JSON of the form", method, path)
	}
	return nil
}
