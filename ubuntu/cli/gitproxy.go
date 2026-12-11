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
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/roles/gitproxy"
	gitproxydaemon "github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
	"github.com/zadykian/ws/ubuntu/values"
)

// The credentials that the git proxy's drop-ins load by name. WS_GIT_PROXY_ALLOW names the private
// ranges that it dials all the same: the VPN's floors.
const (
	githubAppKeyCredential = gitproxy.GitHubAppKey
	reviewAppKeyCredential = gitproxy.ReviewAppKey
	gitTokensCredential    = gitproxy.GitTokens
	gitProxyAllowVar       = gitproxy.Allow
)

// newGitProxyCmd returns ws ubuntu host gitproxy: the gitproxy role's commands. listeners gives
// the sockets that systemd passes, by activation's in a real run.
func newGitProxyCmd(p enginecli.Env, u effect.Units, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("gitproxy", "the gitproxy role's commands: the guests' way to GitHub, with the host's tokens",
		gitProxyGuests(p, u), gitProxyCredentials(p, u), gitProxyServers(p), gitProxyServe(p, listeners))
}

// hostGuests loads the host's values and gives its guests' names.
func hostGuests(p enginecli.Env) (values.Host, []string, error) {
	v, err := values.LoadHost(p.Machine, hostVars)
	if err != nil {
		return v, nil, err
	}
	var guests []string
	for _, g := range v.Incus.Guests {
		guests = append(guests, g.Name)
	}
	return v, guests, nil
}

func gitProxyCredentials(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("credentials", "load the credentials in each guest's git proxy",
		"Each guest's git proxy loads "+gitproxy.GitHubAppKey+", and the guest of WS_IKEWARD_VIA_HOST's loads "+
			gitproxy.GitTokens+" too and reaches WS_IKEWARD_FLOORS. The guest of WS_REVIEW's loads "+gitproxy.ReviewAppKey+
			" and mints by it alone; a guest whose own values do not read fails the command. It restarts a "+
			"running git proxy that started before its credential, its unit or ws's binary last changed.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, guests, err := hostGuests(p)
			if err != nil {
				return nil, err
			}
			// A reviewer whose file does not read would lose its drop-in and mint as the author.
			for _, g := range v.Incus.Guests {
				if _, err := g.Own(); err != nil {
					return nil, err
				}
			}
			private, _ := v.Incus.ViaHostGuest()
			review, _ := v.Incus.ReviewGuest()
			return gitproxy.Credentials(p.Machine, u, guests, private.Name, review.Name, v.Ikeward.FloorPrefixes())
		})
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

func gitProxyGuests(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("guests", "start each guest's git proxy's socket",
		"It enables and starts "+gitproxy.Socket("GUEST")+" for each guest of WS_INCUS_GUESTS, in the guest's directory "+
			"of sockets. It stops and disables the socket and the git proxy of a guest that the list lacks.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			_, guests, err := hostGuests(p)
			if err != nil {
				return nil, err
			}
			return gitproxy.Guests(p.Machine, u, guests)
		})
}

func gitProxyServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve GUEST",
		Short: "forward GUEST's calls to GitHub, with the host's tokens, on the two sockets that systemd passes",
		Long: "On gh's socket, a call to GitHub gets the App's token in place of the guest's Authorization, the " +
			"reviewer App's where " + gitproxy.AppVar + " is " + gitproxy.ReviewApp + ". On git's loopback, " +
			"/github.com/ and /gist.github.com/ lead to GitHub, and /KEY/ to the server of " + gitTokensCredential + " that KEY names. Each call goes " +
			"over TLS, never to a private address outside " + gitProxyAllowVar + ", and its journal line holds no " +
			"header, body or query.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, allow, err := gitProxyConfig(p, args[0])
			if err != nil {
				return err
			}
			ls, err := listeners()
			if err != nil {
				return err
			}
			if len(ls) != 2 || ls[0] == nil || ls[1] == nil {
				return fmt.Errorf("systemd passed %d sockets, want two: run it from its socket unit", len(ls))
			}
			stderr := c.ErrOrStderr()
			cfg.Log = func(line string) { _, _ = fmt.Fprintln(stderr, line) }
			cfg.Transport = gitproxydaemon.Transport(gitproxydaemon.NewDialer(allow), nil)
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return gitProxyRun(ctx, []served{{ls[0], gitproxydaemon.New(cfg)}, {ls[1], gitproxydaemon.NewGit(cfg)}}, gitProxyIdle)
		},
	}
}

// gitProxyConfig reads the guest's tokens from the service's credentials, and the ranges it may
// dial from gitProxyAllowVar. A missing credential leaves its part empty. No error holds a value.
// The reviewer's git proxy opens the reviewer App's key alone, so that it never acts as the author.
func gitProxyConfig(p enginecli.Env, guest string) (gitproxydaemon.Config, []netip.Prefix, error) {
	cfg := gitproxydaemon.Config{Guest: guest}
	if !gitproxy.GuestName.MatchString(guest) {
		return cfg, nil, fmt.Errorf("the guest %q is not of the form %s", guest, gitproxy.GuestName)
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
	credential, clientID, err := gitProxyApp(p.Getenv(gitproxy.AppVar))
	if err != nil {
		return cfg, nil, err
	}
	key, err := read(credential)
	if err != nil {
		return cfg, nil, err
	}
	if len(bytes.TrimSpace(key)) > 0 {
		if cfg.App, err = gitproxydaemon.ParseApp(clientID, key); err != nil {
			return cfg, nil, fmt.Errorf("the credential %s: %w", credential, err)
		}
	}
	if text, err := read(gitTokensCredential); err != nil {
		return cfg, nil, err
	} else if len(text) > 0 {
		if cfg.Servers, err = gitproxydaemon.ParseServers(text); err != nil {
			return cfg, nil, fmt.Errorf("the credential %s: %w", gitTokensCredential, err)
		}
	}
	var allow []netip.Prefix
	for f := range strings.FieldsSeq(p.Getenv(gitProxyAllowVar)) {
		pr, err := netip.ParsePrefix(f)
		if err != nil {
			return cfg, nil, fmt.Errorf("%s holds %q, which is no range", gitProxyAllowVar, f)
		}
		allow = append(allow, pr.Masked())
	}
	return cfg, allow, nil
}

// gitProxyApp gives the key's credential and the client ID of the App that the switch app names.
// An empty switch names the author's App, and gitproxy.ReviewApp the reviewer's.
func gitProxyApp(app string) (credential, clientID string, err error) {
	switch app {
	case "":
		return githubAppKeyCredential, gitproxydaemon.AppClientID, nil
	case gitproxy.ReviewApp:
		return reviewAppKeyCredential, gitproxydaemon.ReviewAppClientID, nil
	}
	return "", "", fmt.Errorf("%s is %q: set %s, or leave it unset", gitproxy.AppVar, app, gitproxy.ReviewApp)
}

// served is a socket and the handler that answers on it.
type served struct {
	l net.Listener
	h http.Handler
}

// gitProxyIdle is how long a guest's keep-alive connection may idle before the server closes it.
// With ReadHeaderTimeout alone, Go's server keeps an idle one for ever.
const gitProxyIdle = 90 * time.Second

// gitProxyRun serves each socket until ctx ends or one fails, then lets the calls under way end for
// ten seconds. A connection that idles for idle closes.
func gitProxyRun(ctx context.Context, all []served, idle time.Duration) error {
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
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	for _, srv := range srvs {
		first = cmp.Or(first, srv.Shutdown(end))
	}
	return first
}
