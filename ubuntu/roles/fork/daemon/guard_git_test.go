package daemon

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// localFork runs a fork's commands here, with an env of its own, so that the guard meets the real
// output of git, find and stat. Its tree stands for the fork's /.
type localFork struct {
	*effecttest.Machine
	env  []string
	tree string
}

func (l *localFork) Stream(ctx context.Context, spec effect.StreamSpec, _ string, args ...string) (int, error) {
	// The args are exec NAME -- ARGV, and the search's ARGV is bash -c SCRIPT bash / BORN.
	argv := slices.Clone(args[3:])
	if argv[0] == "bash" {
		if len(argv) != 6 || argv[4] != "/" {
			return -1, errors.New("the search takes other arguments than / and the birth")
		}
		argv[4] = l.tree
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the guard's own search and stat, run on the test's tree
	cmd.Env, cmd.Stdout, cmd.Stderr = l.env, spec.Stdout, spec.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// gitTree is the / of a fork of the test. Each method's path is below it.
type gitTree struct {
	t   *testing.T
	dir string
	env []string
}

func (g *gitTree) path(name string) string { return filepath.Join(g.dir, name) }

// run runs the command line of sh in the directory dir.
func (g *gitTree) run(dir, line string) {
	g.t.Helper()
	cmd := exec.Command("sh", "-ec", line) //nolint:gosec // the test's own lines, which make its tree
	cmd.Dir, cmd.Env = g.path(dir), g.env
	if out, err := cmd.CombinedOutput(); err != nil {
		g.t.Fatalf("%s: %q: %v: %s", dir, line, err, out)
	}
}

// newGitTree holds what the parent left: the repository r with a pushed commit, two commits that no
// remote holds, a changed file and a new one. Its remote is a bare repository of another name than
// .git, which the search passes over.
func newGitTree(t *testing.T) *gitTree {
	t.Helper()
	root := t.TempDir()
	g := &gitTree{t: t, dir: filepath.Join(root, "tree")}
	for _, dir := range []string{g.dir, g.path("r/d"), filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	g.env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "TMPDIR=" + filepath.Join(root, "tmp"),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + filepath.Join(root, "gitconfig"), "FILTER_BRANCH_SQUELCH_WARNING=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"}
	config := "[init]\n\tdefaultBranch = main\n[protocol \"file\"]\n\tallow = always\n[gc]\n\tauto = 0\n[advice]\n\tdetachedHead = false\n"
	if err := os.WriteFile(filepath.Join(root, "gitconfig"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	g.run(".", "git init -q --bare origin")
	g.run("r", `git init -q && git remote add origin ../origin
		echo 1 >a && echo 1 >d/x && git add a d/x && git commit -q -m one && git push -q origin main
		git commit -q --allow-empty -m two && git commit -q --allow-empty -m three
		echo 2 >a && echo new >'b c'`)
	return g
}

// bornNow returns a birth after all that the tree holds, and returns in the second after it, so that
// what follows is the fork's.
func bornNow() time.Time {
	at := time.Now().Truncate(time.Second)
	time.Sleep(time.Until(at.Add(time.Second + 50*time.Millisecond)))
	return at
}

// checkTree asks the guard of a fork whose / is the tree.
func checkTree(t *testing.T, g *gitTree, at time.Time) Guard {
	t.Helper()
	svc := service(t, effecttest.NewMachine(), &fakeListen{})
	svc.M = &localFork{Machine: effecttest.NewMachine(), env: g.env, tree: g.dir}
	return svc.check(t.Context(), Node{Name: "a-2", Status: "Running", State: State{Born: at}})
}

// oldDate makes a commit of the time before each birth of the test.
const oldDate = "GIT_AUTHOR_DATE='@1000000000 +0000' GIT_COMMITTER_DATE='@1000000000 +0000' "

// gitCase is a line that the parent ran, one that the fork ran, each in the tree, and what the guard
// finds: the work of the repositories, or a fault.
type gitCase struct {
	parent, fork string
	want         []wire.Repo
	fault        string
}

func runGitCases(t *testing.T, cases map[string]gitCase) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the search needs GNU's find and stat")
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newGitTree(t)
			g.run(".", c.parent)
			at := bornNow()
			g.run(".", c.fork)
			got := checkTree(t, g, at)
			if c.fault != "" {
				if got.Clean || !got.Unchecked || !strings.Contains(got.Fault, c.fault) {
					t.Errorf("check = %+v, want unchecked by %q", got, c.fault)
				}
				return
			}
			want := slices.Clone(c.want)
			for i := range want {
				want[i].Path = g.path(want[i].Path)
			}
			for _, r := range got.Repos {
				slices.Sort(r.Changed)
			}
			if got.Unchecked || got.Clean != (len(want) == 0) || !slices.EqualFunc(got.Repos, want, sameRepo) {
				t.Errorf("check = %+v, want the work %+v", got, want)
			}
		})
	}
}

// A commit is the fork's by the time its object was written, whatever date or reflog it has.
func TestGuardCountsTheForksCommits(t *testing.T) {
	t.Parallel()
	one := []wire.Repo{{Path: "r", Commits: 1}}
	const commit = "git -C r commit -q --allow-empty -m mine"
	runGitCases(t, map[string]gitCase{
		"nothing by the fork":                      {},
		"a commit":                                 {fork: commit, want: one},
		"a pushed commit":                          {fork: commit + " && git -C r push -q origin main"},
		"a parent's commit under a tag alone":      {parent: "git -C r tag t && git -C r reset -q --hard HEAD~1"},
		"a parent's commit with an expired reflog": {parent: "git -C r reflog expire --expire=now --all"},
		"a commit with an old date":                {fork: oldDate + commit, want: one},
		"an old date over a new branch":            {fork: "export " + oldDate + "; git -C r switch -q -c new; " + commit, want: one},
		"a filtered branch":                        {fork: "cd r && git stash -q && git filter-branch --msg-filter 'sed s/^/x/' >/dev/null && git stash drop -q", want: []wire.Repo{{Path: "r", Commits: 3}}},
		"an old date, then a gc":                   {fork: oldDate + commit + " && git -C r gc -q", want: []wire.Repo{{Path: "r", Commits: 3}}},
		"a gc over the parent's commits":           {fork: "git -C r gc -q", want: []wire.Repo{{Path: "r", Commits: 2}}},
		"the parent's commits in an old pack":      {parent: "git -C r gc -q"},
		"a commit beside an old pack":              {parent: "git -C r gc -q", fork: commit, want: one},
		"an amended commit":                        {fork: "git -C r commit -q --amend --allow-empty -m mine", want: one},
		"a reset to the parent's commit":           {fork: commit + " && git -C r reset -q HEAD~1"},
		"a branch on the parent's commit":          {fork: "git -C r branch new HEAD~1"},
		"a stash":                                  {fork: "git -C r stash -q", want: []wire.Repo{{Path: "r", Commits: 2}}},
		"a fetched pack":                           {parent: "git clone -q origin o && git -C o commit -q --allow-empty -m other", fork: "git -C o push -q origin main && git -C r -c fetch.unpackLimit=1 fetch -q"},
		"a repository whose path holds a pattern":  {parent: "mkdir 'br[a]cket x' && git -C 'br[a]cket x' init -q", fork: "git -C 'br[a]cket x' commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "br[a]cket x", Commits: 1}}},
		"a clone":                                  {fork: `git clone -q "file://$PWD/origin" c`},
		"a clone with a tag off every branch":      {parent: "git -C r push -q origin HEAD:refs/tags/t", fork: `git clone -q "file://$PWD/origin" c`, want: []wire.Repo{{Path: "c", Commits: 2}}},
		"a clone that links the parent's objects":  {fork: "git clone -q r c", want: []wire.Repo{{Path: "r", Commits: 2}}},
		"a round's clone":                          {parent: "git -C r push -q origin HEAD:refs/pull/7/head", fork: "git init -q c && git -C c fetch -q ../origin +refs/pull/7/head:refs/remotes/ws/head +refs/heads/main:refs/remotes/ws/base && git -C c checkout -q --detach ws/head"},
		"a repository that went":                   {fork: commit + " && rm -rf r"},
		"a repository under a new name":            {fork: commit + " && mv r r2", want: []wire.Repo{{Path: "r2", Commits: 1}}},
		"a pack whose index is broken":             {fork: commit + " && git -C r gc -q && chmod u+w r/.git/objects/pack/*.idx && truncate -s 100 r/.git/objects/pack/*.idx", fault: "/r/.git: git does not read it"},
		"an index of no pack":                      {fork: commit + " && echo broken >r/.git/objects/pack/pack-1.idx", fault: "/r/.git: "},
		"a bare .git":                              {parent: "git clone -q --bare r b/.git", fork: "cd b && git update-ref refs/heads/x $(git commit-tree -p main -m mine main^{tree})", want: []wire.Repo{{Path: "b", Commits: 1}}},
		"a bare .git that the fork left as it was": {parent: "git clone -q --bare r b/.git"},
		"a commit in a worktree of a bare .git":    {parent: "git clone -q --bare r b/.git && git -C b worktree add -q w main", fork: "git -C b/w commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "b", Commits: 1}}},
		"a commit on a branch that the clone borrows": {parent: "git clone -q --shared r c", fork: `git -C r switch -q -c x && git -C r commit -q --allow-empty -m mine && git -C c fetch -q ../r x:x
			git -C r switch -q main && git -C r branch -q -D x`, want: []wire.Repo{{Path: "c", Commits: 1}}},
		"a commit in a directory of a separate git": {parent: "mkdir s && git -C s init -q --separate-git-dir ../gits", fork: "git -C s commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "s", Commits: 1}}},
	})
}

// A path that git's status names is the fork's where it changed since the birth, in any worktree.
func TestGuardNamesTheForksPaths(t *testing.T) {
	t.Parallel()
	const linked = "echo .claude/worktrees >>r/.git/info/exclude && git -C r worktree add -q .claude/worktrees/w"
	const commit = "git -C r commit -q --allow-empty -m mine"
	const sub = "git -C r submodule --quiet add ../origin sub && git -C r commit -q -m sub sub .gitmodules"
	runGitCases(t, map[string]gitCase{
		"a changed, a new and a deleted path":    {fork: "cd r && echo 3 >a && echo newer >'b c' && rm d/x", want: []wire.Repo{{Path: "r", Changed: []string{"a", "b c", "d/x"}}}},
		"a new file in a linked worktree":        {parent: linked, fork: "echo n >r/.claude/worktrees/w/n", want: []wire.Repo{{Path: "r/.claude/worktrees/w", Changed: []string{"n"}}}},
		"a commit in a linked worktree":          {parent: linked, fork: "git -C r/.claude/worktrees/w commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "r", Commits: 1}}},
		"a commit beside a linked worktree":      {parent: linked, fork: commit, want: []wire.Repo{{Path: "r", Commits: 1}}},
		"a detached commit in a worktree":        {parent: linked + " && git -C r/.claude/worktrees/w checkout -q --detach", fork: "git -C r/.claude/worktrees/w commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "r", Commits: 1}}},
		"a changed file in a submodule":          {parent: sub, fork: "echo 2 >>r/sub/a", want: []wire.Repo{{Path: "r/sub", Changed: []string{"a"}}}},
		"a commit beside a submodule's worktree": {parent: sub + " && git -C r/sub worktree add -q .claude/w", fork: "git -C r/sub commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "r/sub", Commits: 1}}},
		"a commit in a submodule":                {parent: sub, fork: "git -C r/sub commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "r/sub", Commits: 1}}},
		"a commit in a nested clone":             {parent: "git clone -q origin r/n", fork: "git -C r/n commit -q --allow-empty -m mine", want: []wire.Repo{{Path: "r/n", Commits: 1}}},
		"a worktree that the config moves":       {parent: "mkdir e && git init -q m && git -C m config core.worktree ../../e", fork: "echo n >e/n", want: []wire.Repo{{Path: "e", Changed: []string{"n"}}}},
	})
}

// A .git that git cannot read is no repository, until something beside it or below changes. Then the
// fork is unchecked, and so is one with a copy of a worktree that git takes for the worktree itself.
func TestGuardOfAGitThatDoesNotRead(t *testing.T) {
	t.Parallel()
	const empty = "mkdir -p r/e/.git && echo e >r/e/f"
	const lost = "git -C r worktree add -q ../w && mv r/.git/worktrees r/.git/gone"
	const copied = `git -C r submodule --quiet add ../origin sub && git -C r commit -q -m sub sub .gitmodules
		mkdir copy && cp r/sub/a copy/a && echo "gitdir: $PWD/r/.git/modules/sub" >copy/.git`
	const index = "echo broken >r/.git/index"
	const unheld = "git -C r submodule --quiet add ../origin sub && git -C r commit -q -m sub sub .gitmodules && rm -rf r/.git/modules"
	const ref = "echo 1111111111111111111111111111111111111111 >r/.git/refs/heads/gone"
	// The repository lies beside its worktree w, where the fork's commit changes no file.
	const bare = "git clone -q --bare r p.git && git -C p.git worktree add -q ../w main && echo 2 >w/a && git -C w add a"
	const apart = "git init -q --separate-git-dir gits s && echo 1 >s/a && git -C s add a"
	const link = "git init -q s && mv s/.git gits && ln -s ../gits s/.git && echo 1 >s/a && git -C s add a"
	runGitCases(t, map[string]gitCase{
		"an empty .git":                              {parent: empty},
		"an empty .git beside a changed file":        {parent: empty, fork: "echo f >r/e/f", fault: "git does not read"},
		"a worktree of no repository":                {parent: lost},
		"a worktree of no repository, changed":       {parent: lost, fork: "echo f >w/f", fault: "git does not read"},
		"a config that the fork broke":               {fork: "echo '[bad' >r/.git/config", fault: "bad config line"},
		"a parent's broken index":                    {parent: index},
		"a parent's broken index, and a commit":      {parent: index, fork: "git -C r update-ref refs/heads/x $(git -C r commit-tree -p main -m mine main^{tree})", fault: "/r/.git: git does not read it"},
		"a parent's submodule of no repository":      {parent: unheld},
		"a parent's ref to no object":                {parent: ref},
		"a fork's ref to no object":                  {fork: ref, fault: "/r/.git: git does not read it: fatal: bad object refs/heads/gone"},
		"a worktree of a bare repository, left":      {parent: bare + " && echo '[bad' >>p.git/config"},
		"a worktree of a bare repository, committed": {parent: bare, fork: "git -C w commit -q -m mine && echo '[bad' >>p.git/config", fault: "/w/.git: git does not read it"},
		"a separate git directory, committed":        {parent: apart, fork: "git -C s commit -q -m mine && echo '[bad' >>gits/config", fault: "/s/.git: git does not read it"},
		"a git directory behind a link, committed":   {parent: link, fork: "git -C s commit -q -m mine && echo '[bad' >>gits/config", fault: "/s/.git: git does not read it"},
		"a copy of a submodule":                      {parent: copied},
		"a copy of a submodule, changed":             {parent: copied, fork: "echo 2 >copy/a", fault: "/r/sub"},
	})
}

// A find that a directory fails as it goes runs again, three times at most, and the lists of the
// search go with it.
func TestGuardSearchTriesThreeTimes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("the search needs GNU's find and stat")
	}
	find, err := exec.LookPath("find")
	if err != nil {
		t.Fatal(err)
	}
	for failures, clean := range map[string]bool{"2": true, "3": false} {
		g := newGitTree(t)
		bin := filepath.Join(filepath.Dir(g.dir), "bin")
		// The first runs of this find name half a path and fail, as one that a directory cuts.
		flaky := "#!/bin/sh\nn=$(cat " + bin + "/n)\n[ \"$n\" -eq 0 ] && exec " + find + " \"$@\"\necho $((n - 1)) >" + bin + "/n\nprintf /half\nexit 1\n"
		if err := os.Mkdir(bin, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "find"), []byte(flaky), 0o700); err != nil { //nolint:gosec // the test runs it
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "n"), []byte(failures), 0o600); err != nil {
			t.Fatal(err)
		}
		g.env = append(g.env, "PATH="+bin+":"+os.Getenv("PATH"))
		if got := checkTree(t, g, time.Now().Add(time.Hour)); got.Clean != clean || got.Unchecked == clean {
			t.Errorf("%s failed finds: check = %+v, want clean %v", failures, got, clean)
		}
		if left, err := os.ReadDir(filepath.Join(filepath.Dir(g.dir), "tmp")); err != nil || len(left) > 0 {
			t.Errorf("%s failed finds: %d lists are left, %v, want none", failures, len(left), err)
		}
	}
}
