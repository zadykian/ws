package devtools

import (
	"context"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// TokenVar is the secret input that gh logs in with, which the secrets task's run sets. Nothing
// else writes it: gh's ~/.config/gh/hosts.yml is the one copy of the token on a machine.
const TokenVar = "WS_GITHUB_TOKEN" //nolint:gosec // G101: a variable's name, no credential

// RunToken returns the token that gh's login takes: the last line of lookup's input, as in the
// secrets task's run. A nil lookup, or one without the input, as in a run or a plan without the
// secrets, gives none, and gh's login stays unchanged.
func RunToken(lookup func(string) (string, bool)) string {
	if lookup == nil {
		return ""
	}
	text, _ := lookup(TokenVar)
	return lastLine(text)
}

// lastLine returns text's last line, as tail -n 1 gives it, without its spaces.
func lastLine(text string) string {
	text = strings.TrimRight(text, "\n")
	return strings.TrimSpace(text[strings.LastIndex(text, "\n")+1:])
}

// GHLogin is gh's login to github.com by Token, the account's. Without a token, gh keeps its login.
type GHLogin struct {
	M     effect.Machine
	U     account.User
	Token string
}

// Plan reads gh's token for github.com, and plans the login where that differs from Token. A gh
// with no login fails the read, which plans the login too.
func (g GHLogin) Plan(ctx context.Context) ([]resource.Change, error) {
	if g.Token == "" {
		return nil, nil
	}
	out, err := g.U.Output(ctx, g.M, "gh", "auth", "token", "-h", "github.com")
	if err == nil && strings.TrimSpace(string(out)) == g.Token {
		return nil, nil
	}
	return []resource.Change{logIn{g}}, nil
}

// logIn passes the token to gh on its input, never in an argument, which a log or ps would show.
// ws has no keyring, so gh keeps it in ~/.config/gh/hosts.yml, mode 0600.
type logIn struct{ g GHLogin }

func (c logIn) String() string { return "log gh in to github.com by " + TokenVar }

func (c logIn) Apply(ctx context.Context) error {
	return c.g.U.PassInput(ctx, c.g.M, []byte(c.g.Token+"\n"), "gh", "auth", "login", "-h", "github.com", "-p", "https",
		"--insecure-storage", "--with-token")
}
