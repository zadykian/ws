package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// caddyAt is where the host asks Caddy, as CI joins no tailnet, by the same names of its zone
	// (ubuntu/roles/caddy/README.md#the-sites).
	caddyAt = "127.0.0.1"
	// caddyPort is Caddy's own port, where the table sends a device's 443 and ports from 1024 up.
	caddyPort = "444"
	// bridgeAt is the host's address on the guests' bridge.
	bridgeAt = "10.99.16.1"
	// stagingRoots are the roots of Let's Encrypt's staging, which signs Caddy's certificate here.
	stagingRoots = "/opt/ws/.github/le-staging-roots.pem"
	// readyz is SigNoz's API path that the UI's port serves, which SigNoz's route passes to.
	readyz = "api/v2/readyz"
	// certBound bounds the wait for staging's certificate. Caddy asks for it as the second setup
	// starts it, and the record takes a minute or two to reach the zone's nameservers.
	certBound = 300 * time.Second
	// tidyBound bounds the removal of what the Caddy cases made.
	tidyBound = 5 * time.Minute
)

// caddy is what the Caddy cases learn of the host: its zone.
type caddy struct {
	zone string
}

// caddyCases checks Caddy after the slot's cases. A device of the tailnet asks Caddy at the host's
// tailnet address; the host asks it on loopback. Last, a device of the job's own opens a guest's
// ports across a link. Each later plan must find no change of the cases', so they tidy up at the end.
func caddyCases(t *testing.T) {
	host, err := os.ReadFile("/etc/hostname")
	e2e.Fatal(t, err)
	c := caddy{zone: strings.TrimRight(string(host), "\n") + ".zadykian.work"}
	e2e.Cleanup(t, tidyBound, tidy)
	e2e.Check(t, "caddy is ws's build, with its DNS modules, beside the package's", built)
	e2e.Check(t, "the second setup started Caddy, which the boot starts too", func(ctx context.Context) error {
		if err := e2e.Run(ctx, "systemctl", "is-active", "--quiet", "caddy.service").Exits(0); err != nil {
			return err
		}
		return e2e.Run(ctx, "systemctl", "is-enabled", "--quiet", "caddy.service").Exits(0)
	})
	e2e.Check(t, "Caddy gets the certificate of the host's zone from Let's Encrypt's staging", c.certificate)
	e2e.Check(t, "Caddy's journal, environment and files hold no DNS token", tokenKeptOut)
	e2e.Check(t, "Caddy writes no public record, as the runner holds no tailnet address", noRecord)
	e2e.Must(t, "main serves a page on its port 8080", serving)
	e2e.Check(t, "Caddy passes main.HOST.DOMAIN:8080 to main's port 8080, under staging's root",
		c.answers("200", "main:8080", "", 30*time.Second))
	e2e.Check(t, "a port of main's where nothing listens gives 502", c.gives("502", "main:8081", ""))
	e2e.Check(t, "a name of no guest gives 502", c.gives("502", "noguest:8080", ""))
	e2e.Check(t, "a guest's name with no port gives 404", c.gives("404", "main", ""))
	e2e.Check(t, "Caddy passes signoz.HOST.DOMAIN to SigNoz's UI, under staging's root",
		c.answers("200", "signoz", readyz, 60*time.Second))
	e2e.Check(t, "Caddy refuses another site's page a request to SigNoz's UI", c.foreignRefused)
	e2e.Check(t, "Caddy listens on TCP 444 of every address alone", listensAlone)
	e2e.Check(t, "Caddy's admin API answers on its socket, and no user but Caddy's and root", adminKept)
	e2e.Check(t, "ufw lets HTTPS in from the tailnet alone", httpsRule)
	e2e.Check(t, "main does not reach Caddy", mainRefused)
	e2e.Check(t, "main does not reach SigNoz's UI by its name", c.mainNoUI)
	e2e.Check(t, "the table of the tailnet's 443 and ports from 1024 up is in force, and its unit enabled", tableLoaded)
	e2e.Must(t, "a device's link to the host stands", plug)
	e2e.Check(t, "a device opens Caddy's own port, but not 443 or main's port, without the table of ports",
		func(ctx context.Context) error {
			if err := e2e.Poll(ctx, 10*time.Second, e2e.Step, c.device("502", caddyPort)); err != nil {
				return err
			}
			if err := c.device("000", "443")(ctx); err != nil {
				return err
			}
			return c.device("000", "8080")(ctx)
		})
	e2e.Must(t, "the table of ports loads for the device's link", loadPorts)
	e2e.Check(t, "a device opens main.HOST.DOMAIN:8080 as main's page", c.device("200", "8080"))
	e2e.Check(t, "a device opens Caddy at 443, as a name with no port", c.device("404", "443"))
	e2e.Check(t, "a port below 1024 stays the host's, and the last one is Caddy's", func(ctx context.Context) error {
		for _, edge := range [][2]string{{"000", "1023"}, {"502", "1024"}, {"502", "65535"}} {
			if err := c.device(edge[0], edge[1])(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	e2e.Must(t, "a port that a container of the host publishes takes no request of a device's", c.published)
}

// tidy takes away what the Caddy cases made, each even where another fails.
func tidy(ctx context.Context) {
	for _, args := range [][]string{
		inMain("systemctl", "stop", "ci-http.service"),
		{"docker", "rm", "--force", "ws-ci-published"},
		{"nft", "destroy", "table", "ip", "ws_caddy_ci"},
		append([]string{"ufw", "delete"}, linkRule...),
		{"ip", "link", "delete", devLink},
		{"ip", "netns", "delete", "ws-dev"},
	} {
		_ = loud(ctx, e2e.Bound, args...)
	}
}

// built holds where /usr/bin/caddy is ws's build, with its DNS modules, and the package's own stands
// beside it by dpkg's diversion.
func built(ctx context.Context) error {
	modules, err := text(ctx, "caddy", "list-modules")
	if err != nil {
		return err
	}
	for _, module := range []string{"dns.providers.cloudflare", "dynamic_dns"} {
		if !slices.Contains(strings.Split(modules, "\n"), module) {
			return fmt.Errorf("caddy list-modules lists no %s", module)
		}
	}
	if err := prints(ctx, "/usr/bin/caddy.deb", "dpkg-divert", "--truename", "/usr/bin/caddy"); err != nil {
		return err
	}
	if info, err := os.Stat("/usr/bin/caddy.deb"); err != nil || info.Mode()&0o111 == 0 {
		return errors.Join(errors.New("/usr/bin/caddy.deb is no program"), err)
	}
	return nil
}

// url gives the address of name, with its port where it has one, in the host's zone.
func (c caddy) url(nameport, path string) string {
	name, port, _ := strings.Cut(nameport, ":")
	if port != "" {
		port = ":" + port
	}
	return "https://" + name + "." + c.zone + port + "/" + path
}

// status gives the HTTP status of name's path, under staging's roots alone. It asks Caddy's own port
// for each, as the table of ports takes no packet of the host's. An error of TLS or of the
// connection gives 000.
func (c caddy) status(ctx context.Context, nameport, path string) (string, error) {
	return said(ctx, "curl", "--silent", "--output", "/dev/null", "--write-out", "%{http_code}", "--max-time", "10",
		"--connect-to", "::"+caddyAt+":"+caddyPort, "--cacert", stagingRoots, c.url(nameport, path))
}

// is is a case that holds where name's path answers code.
func (c caddy) is(code, nameport, path string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := c.status(ctx, nameport, path)
		if err != nil {
			return err
		}
		if got != code {
			return fmt.Errorf("%s gave %s, not %s", c.url(nameport, path), got, code)
		}
		return nil
	}
}

// gives is a case that holds where name's path answers code. Where it does not, its error holds the
// journal's end.
func (c caddy) gives(code, nameport, path string) func(context.Context) error {
	return func(ctx context.Context) error {
		err := c.is(code, nameport, path)(ctx)
		if err == nil || errors.Is(err, e2e.ErrBound) {
			return err
		}
		journal, _ := said(ctx, "journalctl", "--unit", "caddy.service", "--no-pager", "--lines", "20")
		return fmt.Errorf("%w; caddy's journal:\n%s", err, journal)
	}
}

// answers is a case that waits up to bound for name's path to answer code, then asks once more.
func (c caddy) answers(code, nameport, path string, bound time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		waited := e2e.Poll(ctx, bound, e2e.Step, c.is(code, nameport, path))
		if waited == nil {
			return nil
		}
		if err := c.gives(code, nameport, path)(ctx); err != nil {
			return errors.Join(waited, err)
		}
		return nil
	}
}

// certificate holds where Caddy serves staging's certificate of the zone. Two runs at once each
// write a record of their own.
func (c caddy) certificate(ctx context.Context) error {
	check := []string{ws, "ubuntu", "host", "caddy", "certificate"}
	if err := e2e.Poll(ctx, certBound, e2e.Step, ran(check...)); err != nil {
		_ = loud(ctx, e2e.Bound, check...)
		_ = loud(ctx, e2e.Bound, "journalctl", "--unit", "caddy.service", "--no-pager", "--lines", "60")
		return err
	}
	served := e2e.Run(ctx, "openssl", "s_client", "-connect", caddyAt+":"+caddyPort, "-servername", "www."+c.zone)
	issuer := e2e.Cmd{Args: []string{"openssl", "x509", "-noout", "-issuer"}, Stdin: strings.NewReader(served.Stdout)}.Run(ctx)
	fmt.Println(issuer.Text())
	if !strings.Contains(issuer.Stdout, "(STAGING)") {
		return fmt.Errorf("the certificate's issuer is %q, want one of (STAGING)", issuer.Text())
	}
	return nil
}

// serving starts a page server on main's port 8080, on every address, and waits for it.
func serving(ctx context.Context) error {
	if err := e2e.Run(ctx, inMain("systemd-run", "--unit=ci-http", "--working-directory=/tmp",
		"python3", "-m", "http.server", "8080")...).Exits(0); err != nil {
		return err
	}
	return e2e.Poll(ctx, 30*time.Second, e2e.Step, ran(inMain("curl", "--silent", "--output", "/dev/null",
		"--max-time", "2", "http://127.0.0.1:8080/")...))
}

// asked gives the status of SigNoz's readyz to a request as a browser sends it. Its Sec-Fetch
// headers say that a page of site asked in mode for dest.
func (c caddy) asked(ctx context.Context, site, mode, dest string) (string, error) {
	name := "signoz." + c.zone
	return said(ctx, "curl", "--silent", "--output", "/dev/null", "--write-out", "%{http_code}", "--max-time", "10",
		"--header", "Sec-Fetch-Site: "+site, "--header", "Sec-Fetch-Mode: "+mode, "--header", "Sec-Fetch-Dest: "+dest,
		"--connect-to", "::"+caddyAt+":"+caddyPort, "--cacert", stagingRoots, "https://"+name+"/"+readyz)
}

// foreignRefused holds where Caddy refuses another site's fetch of SigNoz's API, and passes a link's
// page load and the UI's own fetch.
func (c caddy) foreignRefused(ctx context.Context) error {
	for _, ask := range [][4]string{
		{"same-site", "cors", "empty", "403"},
		{"cross-site", "no-cors", "empty", "403"},
		{"cross-site", "navigate", "document", "200"},
		{"same-origin", "cors", "empty", "200"},
	} {
		got, err := c.asked(ctx, ask[0], ask[1], ask[2])
		if err != nil {
			return err
		}
		if err := e2e.Equal(got, ask[3]); err != nil {
			return fmt.Errorf("a fetch of %s, %s, for %s: %w", ask[0], ask[1], ask[2], err)
		}
	}
	return nil
}
