package host

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The calls and probes of the secrets key's cases. A value that they seed is made up and masked in
// Actions. It never enters an argument, a file of the host's, an error or a test's output. It
// reaches each command on its standard input, and a probe compares it in Go.

//nolint:gosec // paths, no credential
const (
	// secretsCreds holds the host's sealed credentials.
	secretsCreds = "/etc/credstore.encrypted"
	// secretsPub is the secrets key's recipient.
	secretsPub = "/var/lib/ws/secrets-key/secrets-key.pub"
	// secretsBound bounds a setup or a plan of these cases. The first took a minute in main's run
	// 50017451154.
	secretsBound = 10 * time.Minute
)

// secretsPlain is the host's setup on the tree in place.
var secretsPlain = []string{ws, "ubuntu", "host", "setup", "--in-place"}

// secretsSetup gives the arguments of the setup that runs the secrets task.
func secretsSetup(args ...string) []string {
	return slices.Concat(secretsPlain, []string{"--secrets"}, args)
}

// secretsWork holds what the cases made: the stand-in repository's clone, which seed is, and the
// values that no output may hold.
type secretsWork struct {
	dir, seed, fnox, host string
	// start is when the values were made, as no copy of one is older.
	start time.Time
	// values are those that no file of the host may hold either.
	values []string
	// endpoint and bot are values that the host's files hold, and chat is no secret.
	endpoint, bot, chat string
	// out is the output of every run of the task, which the last case reads.
	out strings.Builder
	// seeded holds the values that the credentials must open to.
	seeded secretsSeeded
}

// all gives every value that no output may hold.
func (w *secretsWork) all() []string {
	return append(slices.Clone(w.values), w.endpoint, w.bot)
}

// fx runs fnox on the clone, its value on in, and its output dropped, as one may hold the value.
func (w *secretsWork) fx(ctx context.Context, in string, args ...string) error {
	r := e2e.Cmd{Args: slices.Concat([]string{"env", "-C", w.seed, "FNOX_CONFIG_DIR=" + filepath.Join(w.dir, "fnox"),
		"FNOX_DAEMON=off", w.fnox}, args), Stdin: strings.NewReader(in)}.Run(ctx)
	return secretsHidden(r)
}

// git runs git on the clone with no config but the commit's own.
func (w *secretsWork) git(ctx context.Context, args ...string) error {
	return e2e.Run(ctx, slices.Concat([]string{"env", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "git",
		"-C", w.seed, "-c", "user.name=ci", "-c", "user.email=ci@ws.invalid", "-c", "commit.gpgsign=false"}, args)...).Exits(0)
}

// publish commits each change of the clone and pushes it to the stand-in repository.
func (w *secretsWork) publish(ctx context.Context, message string) error {
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", message}, {"push", "-q", "origin", "main"}} {
		if err := w.git(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

// checked runs a command under the warnings check, its output shown as it runs and kept in out.
func (w *secretsWork) checked(ctx context.Context, args ...string) error {
	r := e2e.Cmd{Args: args, Bound: secretsBound, Show: os.Stdout}.Run(ctx)
	w.out.WriteString(r.Stdout)
	return r.Clean(0)
}

// task is a case whose run of the secrets task, with args, exits 0 and warns of nothing.
func (w *secretsWork) task(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return w.checked(ctx, secretsSetup(args...)...) }
}

// refusedRun runs the setup with the secrets task outside the warnings check, keeps its output in
// out, and holds where it fails and says text.
func (w *secretsWork) refusedRun(ctx context.Context, what, text string, env ...string) error {
	r := e2e.Cmd{Args: slices.Concat([]string{"env"}, env, secretsSetup()), Bound: secretsBound}.Run(ctx)
	w.out.WriteString(r.Stdout + r.Stderr)
	if err := r.Refused(); err != nil {
		return fmt.Errorf("%s: the run ran: %w", what, err)
	}
	if !strings.Contains(r.Stdout+r.Stderr, text) {
		return fmt.Errorf("%s: the run never says %q", what, text)
	}
	return nil
}

// secretsHidden holds where the command of r exited 0. Its error leaves out stdout, which may hold a value.
func secretsHidden(r e2e.Result) error {
	r.Stdout = ""
	return r.Exits(0)
}

// secretsOpens is a probe that holds where the credential name opens to want.
func secretsOpens(name, want string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, "systemd-creds", "decrypt", "--name="+name, "--newline=no", filepath.Join(secretsCreds, name), "-")
		if err := secretsHidden(r); err != nil {
			return err
		}
		if r.Stdout != want {
			return fmt.Errorf("the credential %s opens to other than its value", name)
		}
		return nil
	}
}

// secretsNone gives an error where text holds one of the values, which it names by none.
func secretsNone(what, text string, values []string) error {
	if secretsHolds(text, values) {
		return fmt.Errorf("%s holds a value", what)
	}
	return nil
}

// secretsHolds holds where text holds one of the values.
func secretsHolds(text string, values []string) bool {
	return slices.ContainsFunc(values, func(v string) bool { return strings.Contains(text, v) })
}

// secretsSums gives the SHA-256 of the secrets key, the fleet key and each credential, by path.
func secretsSums() (map[string]string, error) {
	creds, err := filepath.Glob(secretsCreds + "/ws-*")
	if err != nil || len(creds) == 0 {
		return nil, errors.Join(err, errors.New("no credential matches "+secretsCreds+"/ws-*"))
	}
	sums := map[string]string{}
	for _, file := range slices.Concat([]string{"/var/lib/ws/secrets-key/secrets-key.cred",
		"/var/lib/ws/secrets-key/fleet.cred", secretsPub}, creds) {
		if sums[file], err = secretsSum(file); err != nil {
			return nil, err
		}
	}
	return sums, nil
}

// secretsSum gives the SHA-256 of the file.
func secretsSum(file string) (string, error) {
	data, err := os.ReadFile(file) //nolint:gosec // a file of the secrets key's
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), err
}

// secretsKept is a probe that holds where the sums are those of before.
func secretsKept(before map[string]string) func(context.Context) error {
	return func(context.Context) error {
		now, err := secretsSums()
		if err != nil {
			return err
		}
		var changed []string
		files := slices.Concat(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(now)))
		slices.Sort(files)
		for _, file := range slices.Compact(files) {
			if before[file] != now[file] {
				changed = append(changed, file)
			}
		}
		if len(changed) > 0 {
			return fmt.Errorf("changed: %s", strings.Join(changed, ", "))
		}
		return nil
	}
}

// secretsHex gives n random bytes in hex, as openssl rand -hex does.
func secretsHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// secretsBelow gives a random number from 0 to n less 1, as shuf does.
func secretsBelow(n int64) int64 {
	v, _ := rand.Int(rand.Reader, big.NewInt(n))
	return v.Int64()
}

// secretsKey gives a made-up RSA key of 2048 bits as GitHub issues an App's: PKCS#1 in PEM, less
// its last newline. body gives its lines but the PEM's fences, each masked.
func secretsKey() (key string, body []string, err error) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", nil, err
	}
	key = strings.TrimSuffix(string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(k)})), "\n")
	for line := range strings.SplitSeq(key, "\n") {
		if !strings.Contains(line, "-----") {
			e2e.Mask(line)
			body = append(body, line)
		}
	}
	return key, body, nil
}

// secretsFlip adds one to the byte at 64 of the file, in place.
func secretsFlip(file string) error {
	f, err := os.OpenFile(file, os.O_RDWR, 0) //nolint:gosec // a credential that the case changes
	if err != nil {
		return err
	}
	b := make([]byte, 1)
	if _, err = f.ReadAt(b, 64); err == nil {
		b[0]++
		_, err = f.WriteAt(b, 64)
	}
	return errors.Join(err, f.Close())
}

// secretsLastLine is a probe that holds where the file's last line is want, compared and never printed.
func secretsLastLine(file, want string) func(context.Context) error {
	return func(context.Context) error {
		data, err := os.ReadFile(file) //nolint:gosec // a file that the case names
		if err != nil {
			return err
		}
		if !strings.HasSuffix("\n"+string(data), "\n"+want+"\n") {
			return fmt.Errorf("the last line of %s is not the one seeded", file)
		}
		return nil
	}
}

// secretsGone is a probe that holds where the path is gone.
func secretsGone(path string) func(context.Context) error {
	return func(context.Context) error {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s stands: %w", path, err)
		}
		return nil
	}
}

// secretsStats is a probe that holds where stat prints want, its lines sorted and each once, for the
// files of the pattern.
func secretsStats(format, pattern, want string) func(context.Context) error {
	return func(ctx context.Context) error {
		files, err := filepath.Glob(pattern)
		if err != nil {
			return err
		}
		r := e2e.Run(ctx, slices.Concat([]string{"stat", "-c", format}, files)...)
		if err := r.Exits(0); err != nil {
			return err
		}
		lines := strings.Split(r.Text(), "\n")
		slices.Sort(lines)
		return e2e.Equal(strings.Join(slices.Compact(lines), "\n"), want)
	}
}
