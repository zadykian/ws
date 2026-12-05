package claudecfg

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// CLI runs claude's plugin commands for a user. They need no claude login.
type CLI struct {
	// Bin is claude's path.
	Bin string
	// Output runs a command as the user and returns its standard output.
	Output func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// plugin runs claude plugin as the user. CLAUDE_CONFIG_DIR is unset, as the caller's would have
// claude keep its settings and plugins there, not in ~/.claude. Set to ~/.claude, it would move
// claude's .claude.json there too.
func (c CLI) plugin(ctx context.Context, args ...string) ([]byte, error) {
	argv := append([]string{"-u", "CLAUDE_CONFIG_DIR", c.Bin, "plugin"}, args...)
	return c.Output(ctx, "env", argv...)
}

// Listed is a marketplace as claude lists it: a GitHub repository's repo, a git URL's url or a
// path.
type Listed struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	URL  string `json:"url"`
	Path string `json:"path"`
	Ref  string `json:"ref"`
}

// Source rebuilds the source that add takes: the repo, URL or path, with its ref apart.
func (l Listed) Source() string {
	s := cmp.Or(l.Repo, l.URL, l.Path)
	if l.Ref != "" {
		s += "#" + l.Ref
	}
	return s
}

// Bare drops what claude drops or adds when it lists a source: a trailing slash, and the .git a
// GitHub URL gains, so that two sources compare without either. The ref is kept.
func Bare(source string) string {
	base, ref, hasRef := strings.Cut(source, "#")
	base = strings.TrimSuffix(strings.TrimRight(base, "/"), ".git")
	if hasRef {
		return base + "#" + ref
	}
	return base
}

// Marketplaces lists the marketplaces claude knows.
func (c CLI) Marketplaces(ctx context.Context) ([]Listed, error) {
	out, err := c.plugin(ctx, "marketplace", "list", "--json")
	if err != nil {
		return nil, err
	}
	var all []Listed
	if len(strings.TrimSpace(string(out))) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(out, &all); err != nil {
		return nil, fmt.Errorf("claude plugin marketplace list: %w", err)
	}
	return all, nil
}

// CheckSource fails where claude lists the marketplace name from another source than source.
func CheckSource(all []Listed, name, source string) error {
	for _, l := range all {
		if l.Name == name && Bare(l.Source()) != Bare(source) {
			return fmt.Errorf("claude lists the marketplace %s from %s, not %s. Give that source, or remove the marketplace first, with claude plugin marketplace remove %s",
				name, l.Source(), source, name)
		}
	}
	return nil
}

// AddMarketplace adds the marketplace from source, and returns the name it bears. --json ends the
// output with a line of JSON, which names the marketplace as it names itself. claude keeps it all
// the same, under its own name.
func (c CLI) AddMarketplace(ctx context.Context, source string) (string, error) {
	out, err := c.plugin(ctx, "marketplace", "add", "--json", source)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var added struct {
		Marketplace string `json:"marketplace"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &added); err != nil {
		return "", fmt.Errorf("claude plugin marketplace add: %w", err)
	}
	return added.Marketplace, nil
}
