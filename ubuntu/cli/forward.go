package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os/signal"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	forwarder "github.com/zadykian/ws/ubuntu/roles/forward/daemon"
)

// The credentials that the forwarder's drop-ins load by name. WS_FORWARD_ALLOW names the private
// ranges that it dials all the same: the VPN's floors.
const (
	githubTokenCredential = "ws-github-token" //nolint:gosec // G101: a credential's name, no value
	gitTokensCredential   = "ws-git-tokens"   //nolint:gosec // G101: a credential's name, no value
	forwardAllowVar       = "WS_FORWARD_ALLOW"
)

// newForwardCmd returns ws ubuntu host forward: the forward role's commands. listeners gives the
// sockets that systemd passes, by activation's in a real run.
func newForwardCmd(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return enginecli.Group("forward", "the forward role's commands: the guests' way to GitHub, with the host's tokens",
		forwardServe(p, listeners))
}

// forwardServe returns ws ubuntu host forward serve, the service ws-forward@GUEST.
func forwardServe(p enginecli.Env, listeners func() ([]net.Listener, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve GUEST",
		Short: "forward GUEST's calls to GitHub, with the host's tokens, on the socket that systemd passes",
		Long: "It serves the one socket that systemd passes, until SIGTERM. A call to api.github.com, github.com, " +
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
			if len(ls) != 1 || ls[0] == nil {
				return fmt.Errorf("systemd passed %d sockets, want one: run it from its socket unit", len(ls))
			}
			stderr := c.ErrOrStderr()
			cfg.Log = func(line string) { _, _ = fmt.Fprintln(stderr, line) }
			cfg.Transport = forwarder.Transport(forwarder.NewDialer(allow), nil)
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return forwardRun(ctx, ls[0], forwarder.New(cfg))
		},
	}
}

// forwarderGuest is the form of a guest's name, which a path of the credentials takes.
var forwarderGuest = regexp.MustCompile(`^[a-z]([a-z0-9-]*[a-z0-9])?$`)

// forwardConfig reads the guest's tokens from the service's credentials, and the ranges it may dial
// from forwardAllowVar. A missing credential leaves its part empty. No error holds a value.
func forwardConfig(p enginecli.Env, guest string) (forwarder.Config, []netip.Prefix, error) {
	cfg := forwarder.Config{Guest: guest}
	if !forwarderGuest.MatchString(guest) {
		return cfg, nil, fmt.Errorf("the guest %q is not of the form %s", guest, forwarderGuest)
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

// forwardRun serves h on l until ctx ends, then lets the calls under way end for ten seconds.
func forwardRun(ctx context.Context, l net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(end); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
