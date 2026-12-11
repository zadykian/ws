package daemon

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// testKey is the App's key in the tests, made once at run time. No key file is in the tree.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// testKeyPEM is testKey as GitHub issues a key: PKCS#1.
func testKeyPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(testKey())})
}

// testApp parses testKey's PEM as the App ws-author's, with a clock of its own.
func testApp(now func() time.Time) *App {
	a, err := ParseApp(AppClientID, testKeyPEM())
	if err != nil {
		panic(err)
	}
	a.now = now
	return a
}

// fakeApp is GitHub's side of an App, which the test's upstream serves on api.github.com. It
// accepts a JWT of testKey's signature alone, and answers the mint with testToken.
type fakeApp struct {
	mu            sync.Mutex
	installations []int64
	expires       time.Time
	failMint      int  // the status that the next mint gets, once, instead of its answer
	redirect      bool // the lookup answers a redirect to another host of GitHub's
	lookups       int
	mints         int
	claims        struct {
		Iss      string `json:"iss"`
		Iat, Exp int64
	}
}

// serve answers a call of the App's two paths, and reports whether the call was one.
func (f *fakeApp) serve(w http.ResponseWriter, r *http.Request) bool {
	if r.Host != "api.github.com" || !strings.HasPrefix(r.URL.Path, "/app/installations") {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.verified(r) || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
		http.Error(w, `{"message":"made-up-body"}`, http.StatusUnauthorized)
		return true
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/app/installations":
		f.lookups++
		if f.redirect {
			http.Redirect(w, r, "https://codeload.github.com/o/r", http.StatusFound)
			return true
		}
		var list []map[string]int64
		for _, id := range f.installations {
			list = append(list, map[string]int64{"id": id})
		}
		_ = json.NewEncoder(w).Encode(list)
	case r.Method == http.MethodPost && len(f.installations) > 0 &&
		r.URL.Path == fmt.Sprintf("/app/installations/%d/access_tokens", f.installations[0]):
		if f.failMint != 0 {
			w.WriteHeader(f.failMint)
			f.failMint = 0
			return true
		}
		f.mints++
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": testToken, "expires_at": f.expires})
	default:
		http.NotFound(w, r)
	}
	return true
}

// verified reports whether the call's JWT is RS256 signed by testKey, and keeps its claims.
func (f *fakeApp) verified(r *http.Request) bool {
	jwt, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	parts := strings.Split(jwt, ".")
	if !ok || len(parts) != 3 {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(&testKey().PublicKey, crypto.SHA256, sum[:], sig) != nil {
		return false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	return err == nil && json.Unmarshal(body, &f.claims) == nil
}
