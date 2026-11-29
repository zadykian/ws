package git

import (
	"embed"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/etcws"
	"github.com/zadykian/ws/ubuntu/values"
)

// gitFiles is the template of the tokens' include.
//
//go:embed files/tokens.gitconfig.tmpl
var gitFiles embed.FS

// tokensPath holds the credential programs of TokensFile's URLs. Root owns it, with the account's
// group, as it names the servers.
const tokensPath = etcws.Dir + "/tokens.gitconfig"

// Credential is one server's token, a table of TokensFile.
type Credential struct {
	URL, Token, Username string
	ProactiveAuth        bool
}

// section is one URL's credential program in /etc/ws/tokens.gitconfig.
type section struct {
	URL, Key  string
	Proactive bool
}

// sections returns the sections of tokens.gitconfig, in the order of creds, which is the URLs'.
func sections(creds []Credential) []section {
	var all []section
	for _, c := range creds {
		all = append(all, section{URL: c.URL, Key: values.GitServerKey(c.URL), Proactive: c.ProactiveAuth})
	}
	return all
}

// tokensConfig renders /etc/ws/tokens.gitconfig: the programs, which name the URLs' keys and never
// a token.
func tokensConfig(s []section) ([]byte, error) {
	return resource.Render(gitFiles, "files/tokens.gitconfig.tmpl", struct{ Sections []section }{s})
}
