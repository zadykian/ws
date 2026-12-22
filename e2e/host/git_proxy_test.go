package host

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// gitProxySock is main's socket of gh's git proxy, and gitProxyGitSock git's.
	gitProxySock    = "/run/ws/guests/main/git-proxy-gh.sock"
	gitProxyGitSock = "/run/ws/guests/main/git-proxy-git.sock"
	// gitProxyUnit is main's git proxy.
	gitProxyUnit = "ws-git-proxy@main"
	// gitProxyReadme is a public file of GitHub's, which no token reads.
	gitProxyReadme = "http://raw.githubusercontent.com/zadykian/ws/main/README.md"
	// gitProxyServers is git's servers file.
	gitProxyServers = "/etc/ws/git-proxy/git-servers.toml"
)

// gitProxyDenied are the ranges that the git proxy's service denies. systemd drops a range that a
// wider one of the list holds, so ::/96 stands for ::1. The NAT64 and 6to4 forms of the IPv4 ranges
// are denied too.
var gitProxyDenied = []string{"127.0.0.0/8", "::/96", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16",
	"fc00::/7", "fe80::/10", "64:ff9b::/104", "64:ff9b::7f00:0/104", "64:ff9b:1::7f00:0/104", "2002::/16"}

// gitProxy holds the cases of main's git proxy, by the key that the secrets task sealed. CI holds no
// real key: GitHub refuses the made-up key's JWT, so the cases with GitHub read public files alone.
func (w *secretsWork) gitProxy(t *testing.T) {
	t.Helper()
	// No GitHub: the socket, its gate, the sandbox and a server's route.
	e2e.Check(t, "main's git proxy's socket is on", ran("systemctl", "is-active", "--quiet", gitProxyUnit+".socket"))
	e2e.Check(t, "the sockets are root's and 0666", printing("666 root\n666 root", "stat", "-c", "%a %U", gitProxySock,
		gitProxyGitSock))
	e2e.Check(t, "the guest's id connects to its git proxy", exits(0, gitProxyConnects("900001")...))
	e2e.Check(t, "another id cannot reach it", exits(1, gitProxyConnects("900002")...))
	denied, err := text(t.Context(), "systemctl", "show", "-P", "IPAddressDeny", gitProxyUnit+".service")
	e2e.Fatal(t, err)
	for _, cidr := range gitProxyDenied {
		e2e.Check(t, "the service denies "+cidr, func(context.Context) error {
			if !gitProxyWord(denied, cidr) {
				return fmt.Errorf("IPAddressDeny %q holds no %s", denied, cidr)
			}
			return nil
		})
	}
	e2e.Check(t, "the service allows resolved's stub", gitProxyShows([]string{"systemctl", "show", "-P", "IPAddressAllow",
		gitProxyUnit + ".service"}, " ", "127.0.0.53/32"))
	unitText := []string{"systemctl", "cat", gitProxyUnit + ".service"}
	e2e.Check(t, "every git proxy loads the App's key", gitProxyShows(unitText, "\n",
		"LoadCredentialEncrypted=ws-github-app-private-key"))
	e2e.Check(t, "every git proxy loads git's tokens", gitProxyShows(unitText, "\n", "LoadCredentialEncrypted=ws-git-tokens"))
	e2e.Check(t, "main's git proxy allows no floor, as this runner's VPN is off", func(ctx context.Context) error {
		unit, err := text(ctx, unitText...)
		if err != nil {
			return err
		}
		if strings.Contains(unit, "WS_GIT_PROXY_ALLOW") {
			return fmt.Errorf("%s sets WS_GIT_PROXY_ALLOW", gitProxyUnit)
		}
		return nil
	})
	// main's git proxy holds the server of git.ws.invalid, whose name resolves nowhere, so its route
	// gets 502.
	e2e.Check(t, "a server's route on git's socket gets 502 on main", gitProxyStatus(gitProxyGitSock,
		"http://127.0.0.1:14380/git.ws.invalid/r.git/info/refs", "502"))
	e2e.Check(t, "git's servers file names the key, root's and 0644", func(ctx context.Context) error {
		data, err := os.ReadFile(gitProxyServers)
		if err != nil {
			return err
		}
		if !slices.Contains(strings.Split(string(data), "\n"), "key = 'git.ws.invalid'") {
			return fmt.Errorf("no line of %s is key = 'git.ws.invalid'", gitProxyServers)
		}
		return prints(ctx, "644 root", "stat", "-c", "%a %U", gitProxyServers)
	})

	// With GitHub: a host that takes no token reaches it as is. A host that takes one asks the App's
	// installation for it first. GitHub refuses the made-up key's JWT, so the call gets 502.
	e2e.Check(t, "a host that takes no token reaches GitHub", gitProxyStatus(gitProxySock, gitProxyReadme, "200"))
	e2e.Check(t, "a made-up key gets 502 on a host that takes the token", gitProxyStatus(gitProxySock,
		"http://api.github.com/repos/zadykian/ws", "502"))
	e2e.Check(t, "a made-up key gets 502 on git's loopback", gitProxyStatus(gitProxyGitSock,
		"http://127.0.0.1:14380/github.com/zadykian/ws.git/info/refs", "502"))
	// main's curl, gh and git reach the git proxy by the device git-proxy-gh and its port. They hold
	// no token of their own (ubuntu/roles/devtools/README.md#gh).
	e2e.Check(t, "main's curl reaches GitHub by gh's socket", printing("200", inAt("main", "curl", "-s", "-o", "/dev/null",
		"-w", "%{http_code}", "--unix-socket", "/var/lib/ws/handles/git-proxy-gh.sock", gitProxyReadme)...))
	e2e.Check(t, "main's gh reaches the git proxy by the socket", gitProxySays("502", inAt("main", "gh", "api",
		"repos/zadykian/ws")...))
	e2e.Check(t, "main's git reaches the git proxy by the port", gitProxySays("502", inAt("main", "git", "ls-remote",
		"https://github.com/zadykian/ws", "refs/heads/main")...))

	// The journal: a line a call, and no value, compared and never printed.
	r := e2e.Run(t.Context(), "journalctl", "-u", gitProxyUnit+".service", "-o", "cat", "--no-pager")
	e2e.Fatal(t, secretsHidden(r))
	journal := r.Stdout
	holds := func(line string) func(context.Context) error {
		return func(context.Context) error {
			if !strings.Contains(journal, line) {
				return fmt.Errorf("the journal of %s holds no %s", gitProxyUnit, line)
			}
			return nil
		}
	}
	e2e.Check(t, "the journal holds a line a call",
		holds(`guest=main method="GET" host="raw.githubusercontent.com" path="/zadykian/ws/main/README.md" status=200`))
	e2e.Check(t, "the journal names the refused mint",
		holds(`host="api.github.com" path="/repos/zadykian/ws" status=502 error="GET /app/installations: GitHub answered 4`))
	e2e.Check(t, "the journal holds no value", func(context.Context) error {
		return secretsNone("the git proxy's journal", journal, w.values)
	})
}

// gitProxyConnects gives the arguments that connect to gh's socket as the uid and gid id.
func gitProxyConnects(id string) []string {
	return []string{"setpriv", "--reuid=" + id, "--regid=" + id, "--clear-groups", "python3", "-c",
		"import socket, sys; socket.socket(socket.AF_UNIX).connect(sys.argv[1])", gitProxySock}
}

// gitProxyStatus is a probe that holds where a call to url through the socket gets the status. The
// url's host is the Host.
func gitProxyStatus(sock, url, status string) func(context.Context) error {
	return printing(status, "curl", "-s", "-o", "/dev/null", "-w", "%{http_code}", "--unix-socket", sock, url)
}

// gitProxyShows is a probe that holds where the command's output, split at sep, holds the item.
func gitProxyShows(args []string, sep, item string) func(context.Context) error {
	return func(ctx context.Context) error {
		out, err := text(ctx, args...)
		if err != nil {
			return err
		}
		if !slices.Contains(strings.Split(out, sep), item) {
			return fmt.Errorf("%s: no item is %s", strings.Join(args, " "), item)
		}
		return nil
	}
}

// gitProxySays is a probe that holds where the command's output, on stdout or stderr, holds want.
// Its exit code counts for nothing, but it must end within its bound.
func gitProxySays(want string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, args...)
		if err := r.Ended(); err != nil {
			return err
		}
		if !strings.Contains(r.Stdout+r.Stderr, want) {
			return fmt.Errorf("%s: no %s in its output:\n%s%s", strings.Join(args, " "), want, r.Stdout, r.Stderr)
		}
		return nil
	}
}

// gitProxyWord holds where text holds word whole, as grep -w matches. No letter, digit or
// underscore may stand beside the match.
func gitProxyWord(text, word string) bool {
	inWord := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; ; i++ {
		at := strings.Index(text[i:], word)
		if at < 0 {
			return false
		}
		start, end := i+at, i+at+len(word)
		if (start == 0 || !inWord(text[start-1])) && (end == len(text) || !inWord(text[end])) {
			return true
		}
		i = start
	}
}

func TestGitProxyWord(t *testing.T) {
	t.Parallel()
	denied := "::/96 10.0.0.0/8 64:ff9b::7f00:0/104 2002::/16"
	for word, want := range map[string]bool{
		"::/96": true, "10.0.0.0/8": true, "2002::/16": true, "64:ff9b::7f00:0/104": true,
		"0.0.0.0/8": false, "64:ff9b::/104": false, "002::/16": false, "::/9": false,
	} {
		if got := gitProxyWord(denied, word); got != want {
			t.Errorf("gitProxyWord(%q) = %v, want %v", word, got, want)
		}
	}
}
