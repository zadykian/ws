package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	gitproxydaemon "github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
	"github.com/zadykian/ws/ubuntu/values"
)

// newGitProxyCmd returns ws ubuntu host gitproxy: the gitproxy role's commands. listeners gives
// the sockets that systemd passes, by activation's in a real run.
func newGitProxyCmd(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("gitproxy", "the gitproxy role's commands: the guests' way to GitHub, with the host's tokens",
		gitProxyServers(p), gitProxyServe(p, listeners))
}

func gitProxyServers(p enginecli.Env) *cobra.Command {
	return procedure("servers", "name git's other servers for the guests, with no token",
		"In the run of the secrets task, it writes "+values.GitServersFile+" from "+git.TokensVar+", with no "+
			"token. An empty "+git.TokensVar+" removes the file, and another run keeps it.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			tokens, held := p.TaskEnv(secretsTask)(git.TokensVar)
			return gitproxy.Servers(p.Machine, tokens, held)
		})
}

func gitProxyServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "forward the guests' calls to GitHub, with the host's tokens, on systemd's sockets, whose paths name the guests",
		Long: "On gh's socket, a call to GitHub gets the App's token in place of the guest's Authorization, or the " +
			"reviewer App's for the guest of " + gitproxy.Reviewer + ". On git's loopback, " +
			"/github.com/ and /gist.github.com/ lead to GitHub, and /KEY/ to the server of " + gitproxy.GitTokens + " that KEY names. Each call goes " +
			"over TLS, never to a private address outside " + gitproxy.Allow + ", and its journal line holds no " +
			"header, body or query.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			stderr := c.ErrOrStderr()
			log := func(line string) { _, _ = fmt.Fprintln(stderr, line) }
			host, err := gitProxyHostOf(p, log)
			if err != nil {
				return err
			}
			ls, err := listeners()
			if err != nil {
				return err
			}
			all, err := host.serve(ls)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return gitProxyRun(ctx, all, gitProxyIdle, gitProxyGrace, log)
		},
	}
}

// gitProxyHost is what the host gives every guest's handlers.
type gitProxyHost struct {
	// shared holds git's servers, the client and the log. It names no guest and holds no App.
	shared gitproxydaemon.Config
	// author and review are the two Apps, each nil where the store lacks its key.
	author, review *gitproxydaemon.App
	// reviewer names the guest that takes review alone, or is empty.
	reviewer string
}

// gitProxyHostOf reads the service's credentials and variables. A missing credential leaves its
// part empty, and one that does not parse fails its own calls alone: log takes its name and its
// fault, and no value.
func gitProxyHostOf(p enginecli.Env, log func(string)) (gitProxyHost, error) {
	h := gitProxyHost{shared: gitproxydaemon.Config{Log: log}, reviewer: p.Getenv(gitproxy.Reviewer)}
	if h.reviewer != "" && !values.IsGuestName(h.reviewer) {
		return h, fmt.Errorf("%s is %q, which is not of the form of a guest's name: %s", gitproxy.Reviewer, h.reviewer, values.GuestNameForm)
	}
	read := func(name string) ([]byte, error) {
		dir := p.Getenv("CREDENTIALS_DIRECTORY")
		if dir == "" {
			return nil, nil
		}
		b, err := p.Machine.ReadFile(path.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return b, err
	}
	app := func(credential, clientID string) (*gitproxydaemon.App, error) {
		key, err := read(credential)
		if err != nil || len(bytes.TrimSpace(key)) == 0 {
			return nil, err
		}
		a, err := gitproxydaemon.ParseApp(clientID, key)
		if err != nil {
			fault := fmt.Errorf("the credential %s: %w", credential, err)
			log(fault.Error() + ", so each call that takes its token gets 502")
			return gitproxydaemon.RefusedApp(fault), nil
		}
		return a, nil
	}
	var err error
	if h.author, err = app(gitproxy.GitHubAppKey, gitproxydaemon.AppClientID); err != nil {
		return h, err
	}
	if h.review, err = app(gitproxy.ReviewAppKey, gitproxydaemon.ReviewAppClientID); err != nil {
		return h, err
	}
	if text, err := read(gitproxy.GitTokens); err != nil {
		return h, err
	} else if len(text) > 0 {
		if h.shared.Servers, err = gitproxydaemon.ParseServers(text); err != nil {
			log(fmt.Sprintf("the credential %s: %v, so each call to git's other servers gets 404", gitproxy.GitTokens, err))
		}
	}
	var allow []netip.Prefix
	for f := range strings.FieldsSeq(p.Getenv(gitproxy.Allow)) {
		pr, err := netip.ParsePrefix(f)
		if err != nil {
			return h, fmt.Errorf("%s holds %q, which is no range", gitproxy.Allow, f)
		}
		allow = append(allow, pr.Masked())
	}
	h.shared.Transport = gitproxydaemon.Transport(gitproxydaemon.NewDialer(allow), nil)
	return h, nil
}

// config is the git proxy of guest. The reviewer's holds the reviewer App alone, with or without
// its key, so that it never acts as the author.
func (h gitProxyHost) config(guest string) gitproxydaemon.Config {
	c := h.shared
	c.Guest, c.App = guest, h.author
	if guest == h.reviewer {
		c.App = h.review
	}
	return c
}

// serve gives each socket the handler of the guest and the kind that its path names.
func (h gitProxyHost) serve(ls []net.Listener) ([]served, error) {
	if len(ls) == 0 {
		return nil, errors.New("systemd passed no socket: run it from its socket unit")
	}
	var all []served
	for _, l := range ls {
		guest, git, err := gitProxyCaller(l)
		if err != nil {
			return nil, err
		}
		answer := gitproxydaemon.New
		if git {
			answer = gitproxydaemon.NewGit
		}
		all = append(all, served{l, answer(h.config(guest))})
	}
	return all, nil
}

// gitProxyCaller reads the guest from the path of its socket, and whether the socket is git's or
// gh's. The path is the one proof of the caller, as each guest reaches its own directory alone, so
// a path of another form is refused.
func gitProxyCaller(l net.Listener) (guest string, git bool, err error) {
	if l == nil {
		return "", false, errors.New("systemd passed a file that is no listening socket")
	}
	at := l.Addr().String()
	rest, below := strings.CutPrefix(at, handles.GuestsDir+"/")
	guest, file, _ := strings.Cut(rest, "/")
	git = file == handles.GitProxyGit.HostFile
	if !below || !values.IsGuestName(guest) || !git && file != handles.GitProxyGH.HostFile {
		return "", false, fmt.Errorf("the socket %q is not %s/GUEST/%s or %s", at, handles.GuestsDir, handles.GitProxyGH.HostFile, handles.GitProxyGit.HostFile)
	}
	return guest, git, nil
}

// served is a socket and the handler that answers on it.
type served struct {
	l net.Listener
	h http.Handler
}

// gitProxyIdle is how long a guest's keep-alive connection may idle before the server closes it.
// With ReadHeaderTimeout alone, Go's server keeps an idle one for ever.
const gitProxyIdle = 90 * time.Second

// gitProxyGrace is how long the calls under way have to end once the service stops.
const gitProxyGrace = 10 * time.Second

// gitProxyRun serves each socket until ctx ends or one fails, then lets the calls under way end for
// grace. A connection that idles for idle closes. A call that outlasts grace is cut, with a line to
// log and no error, as the unit would count as failed after a planned restart.
func gitProxyRun(ctx context.Context, all []served, idle, grace time.Duration, log func(string)) error {
	done := make(chan error, len(all))
	srvs := make([]*http.Server, len(all))
	for i, a := range all {
		srvs[i] = &http.Server{Handler: a.h, ReadHeaderTimeout: 30 * time.Second, IdleTimeout: idle}
		go func() { done <- srvs[i].Serve(a.l) }()
	}
	var first error
	select {
	case first = <-done:
		if errors.Is(first, http.ErrServerClosed) {
			first = nil
		}
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	// All at once, as a server takes new calls until its own Shutdown. A new call then waits for the
	// next start on its socket, which systemd holds open.
	stopped := make(chan error, len(srvs))
	for _, srv := range srvs {
		go func() { stopped <- srv.Shutdown(end) }()
	}
	cut := false
	for range srvs {
		err := <-stopped
		if errors.Is(err, context.DeadlineExceeded) {
			cut = true
			continue
		}
		first = cmp.Or(first, err)
	}
	if cut {
		log(fmt.Sprintf("the stop cuts the calls still under way after %s", grace))
	}
	return first
}
