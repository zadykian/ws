package cli

import (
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
	"github.com/zadykian/ws/ubuntu/roles/forward"
	forwarder "github.com/zadykian/ws/ubuntu/roles/forward/daemon"
	"github.com/zadykian/ws/ubuntu/roles/git"
	"github.com/zadykian/ws/ubuntu/values"
)

// The credentials that the forwarder's drop-ins load by name. WS_FORWARD_ALLOW names the private
// ranges that it dials all the same: the VPN's floors.
const (
	githubTokenCredential = forward.GitHubToken
	gitTokensCredential   = forward.GitTokens
	forwardAllowVar       = forward.Allow
)

// newForwardCmd returns ws ubuntu host forward: the forward role's commands. listeners gives the
// sockets that systemd passes, by activation's in a real run.
func newForwardCmd(p enginecli.Env, u effect.Units, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("forward", "the forward role's commands: the guests' way to GitHub, with the host's tokens",
		forwardGuests(p, u), forwardCredentials(p, u), forwardServers(p), forwardServe(p, listeners))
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

// forwardCredentials returns ws ubuntu host forward credentials, which state/forward-credentials runs.
func forwardCredentials(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("credentials", "load the credentials in each guest's forwarder",
		"It writes the drop-in by which each forwarder loads "+forward.GitHubToken+", and the one of the guest of "+
			"WS_PRIVATE_NETWORK, which loads "+forward.GitTokens+" and allows WS_IKEWARD_FLOORS. Another guest's "+
			"such drop-in goes. It reloads systemd where one changed, and restarts a running forwarder that "+
			"started before its credential, its drop-in, its unit or ws's binary last changed, or that holds "+
			"a credential gone from the store.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, guests, err := hostGuests(p)
			if err != nil {
				return nil, err
			}
			private, _ := v.Incus.PrivateGuest()
			return forward.Credentials(p.Machine, u, guests, private.Name, v.Ikeward.FloorPrefixes())
		})
}

// forwardServers returns ws ubuntu host forward servers, which state/forward-servers runs.
func forwardServers(p enginecli.Env) *cobra.Command {
	return procedure("servers", "name git's other servers for the guests, with no token",
		"In the run of the secrets task, it writes "+values.GitServersFile+" from "+git.TokensVar+": each server's "+
			"URL, the key of its route on git's loopback, and its username. An empty "+git.TokensVar+" removes it, "+
			"and another run keeps it.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			tokens, held := p.TaskEnv(secretsTask)(git.TokensVar)
			return forward.Servers(p.Machine, tokens, held)
		})
}

// forwardGuests returns ws ubuntu host forward guests, which the unit state/forward-guests runs.
func forwardGuests(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("guests", "start each guest's forwarder's socket",
		"It enables and starts "+forward.Socket("GUEST")+" for each guest of WS_INCUS_GUESTS, in the guest's directory "+
			"of sockets. It stops and disables the socket and the forwarder of a guest that the list lacks.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			_, guests, err := hostGuests(p)
			if err != nil {
				return nil, err
			}
			return forward.Guests(p.Machine, u, guests)
		})
}

// forwardServe returns ws ubuntu host forward serve, the service ws-forward@GUEST.
func forwardServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve GUEST",
		Short: "forward GUEST's calls to GitHub, with the host's tokens, on the two sockets that systemd passes",
		Long: "It serves the two sockets that systemd passes, until SIGTERM: the first takes gh's calls, the second git's " +
			"loopback, whose port any process of the guest may open. On the first, a call to api.github.com, github.com, " +
			"gist.github.com or uploads.github.com gets the token of the credential " + githubTokenCredential + ", from " +
			"$CREDENTIALS_DIRECTORY, and a guest's own Authorization is dropped. codeload.github.com, any host under " +
			"githubusercontent.com and the stores of Actions' results get no token, and another Host gets 403. On " +
			"git's loopback, /github.com/ and /gist.github.com/ lead to GitHub, and /KEY/ to the server of " +
			gitTokensCredential + " that the key names. Each call goes over TLS, never to a loopback or private " +
			"address but one of " + forwardAllowVar + "'s ranges. The journal gets a line a call, with no header, body " +
			"or query.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cfg, allow, err := forwardConfig(p, args[0])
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
			cfg.Transport = forwarder.Transport(forwarder.NewDialer(allow), nil)
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return forwardRun(ctx, []served{{ls[0], forwarder.New(cfg)}, {ls[1], forwarder.NewGit(cfg)}}, forwardIdle)
		},
	}
}

// forwardConfig reads the guest's tokens from the service's credentials, and the ranges it may dial
// from forwardAllowVar. A missing credential leaves its part empty. No error holds a value.
func forwardConfig(p enginecli.Env, guest string) (forwarder.Config, []netip.Prefix, error) {
	cfg := forwarder.Config{Guest: guest}
	if !forward.GuestName.MatchString(guest) {
		return cfg, nil, fmt.Errorf("the guest %q is not of the form %s", guest, forward.GuestName)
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
	token, err := read(githubTokenCredential)
	if err != nil {
		return cfg, nil, err
	}
	cfg.Token = strings.TrimSpace(string(token))
	if text, err := read(gitTokensCredential); err != nil {
		return cfg, nil, err
	} else if len(text) > 0 {
		if cfg.Servers, err = forwarder.ParseServers(text); err != nil {
			return cfg, nil, fmt.Errorf("the credential %s: %w", gitTokensCredential, err)
		}
	}
	var allow []netip.Prefix
	for f := range strings.FieldsSeq(p.Getenv(forwardAllowVar)) {
		pr, err := netip.ParsePrefix(f)
		if err != nil {
			return cfg, nil, fmt.Errorf("%s holds %q, which is no range", forwardAllowVar, f)
		}
		allow = append(allow, pr.Masked())
	}
	return cfg, allow, nil
}

// served is a socket and the handler that answers on it.
type served struct {
	l net.Listener
	h http.Handler
}

// forwardIdle is how long a guest's keep-alive connection may idle before the server closes it.
// With ReadHeaderTimeout alone, Go's server keeps an idle one for ever.
const forwardIdle = 90 * time.Second

// forwardRun serves each socket until ctx ends or one fails, then lets the calls under way end for
// ten seconds. A connection that idles for idle closes.
func forwardRun(ctx context.Context, all []served, idle time.Duration) error {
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
