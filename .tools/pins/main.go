// Command pins bumps each pin of ws's tree that it can read to its newest release, with its SHA-256
// sums. It writes the body of the pull request of the moves to .cache/pins/body.md. It runs at the
// tree's root, by make pins. GITHUB_TOKEN, where set, goes to GitHub's API alone.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/zadykian/ws/internal/setup"
)

// tree is the tree that a run bumps, and what it found so far.
type tree struct {
	root string
	gh   *github
	// mise is the release of mise that runs the sides' bumps, and miseBin a binary in its place.
	mise    setup.MiseRelease
	miseBin string
	// images is the base URL of Ubuntu's cloud images by version.
	images string
	// proxy is the base URL of Go's module proxy.
	proxy string
	r     report
}

func main() {
	t := &tree{root: ".", gh: newGitHub("https://api.github.com", os.Getenv("GITHUB_TOKEN")), mise: setup.PinnedMise,
		images: "https://cloud-images.ubuntu.com/releases", proxy: "https://proxy.golang.org"}
	if err := t.run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pins:", err)
		os.Exit(1)
	}
}

// run bumps each kind of pin in turn, then writes the body and prints a line a move. A gate that
// follows a tool of mise's comes after mise's tools, which move that tool. A failure
// stops it, with the files that the kinds before wrote left as they are.
func (t *tree) run(ctx context.Context, out io.Writer) error {
	for _, bump := range []func(context.Context) error{t.gates, t.units, t.modules, t.miseTools, t.followers, t.miseRelease, t.image, t.signoz} {
		if err := bump(ctx); err != nil {
			return err
		}
	}
	dir := filepath.Join(t.root, ".cache", "pins")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "body.md"), []byte(t.r.body()), 0o600); err != nil {
		return err
	}
	for _, m := range t.r.moves {
		if _, err := fmt.Fprintf(out, "%s %s -> %s\n", m.id, m.old, m.new); err != nil {
			return err
		}
	}
	return nil
}
