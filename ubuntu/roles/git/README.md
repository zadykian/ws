# git

The `git` role sets git up from `mise bootstrap`. Its `mise.guest.toml` installs git, from
[the PPA that base sets up](../base/README.md#git), and openssh-client, and names the nine units of its `units.toml.tmpl`:

- `file/git-config`: `/etc/ws/gitconfig`, root's and 644, from `files/ws.gitconfig.tmpl`. Each
  run replaces any change made to it. It holds the hooks of [The co-author trailer](#the-co-author-trailer) and
  [The push check](#the-push-check).
- `file/git-keygen`: `/etc/ws/agent-ssh-keygen`, root's and 755, git's `gpg.ssh.program`
  ([Signing](#signing)).
- `guard/git-check`: `ws ubuntu guest git check`, after the signers' file, so that a refused
  server or clone stops no signing, and before the include, the routes and the clones. It refuses a
  clone or a servers file the role would act on, and names what shadows ws's settings.
- `file/git-include`: the include at the top of `~/.gitconfig`.
- `file/git-key-gone` and `file/git-signers`: a guest's own signing key of old removed, and the file
  that trusts the host's key ([Signing](#signing)).
- `file/git-tokens-gone`: the tokens' file of a guest's own secrets task of old removed
  ([Git credentials](#git-credentials)).
- `state/git-tokens` and `state/git-clones`: `ws ubuntu guest git tokens` and `clones`, each with
  `--check` as its check ([Git credentials](#git-credentials), [Clones](#clones)).

The guard's notes, the warnings below, show in `ws ubuntu guest git check` and in
`ws unit read guard/git-check`. `mise bootstrap` and its plan do not show them, as mise prints
no line of a unit that passes: read the guard there after a run.

`~/.gitconfig` stays the user's, with one include of ws's at its top, so that the file's own
settings win:

```ini
[include]
	path = /etc/ws/gitconfig
```

A run adds the include once, and makes the file where none exists. It keeps a `~/.gitconfig` that
lacks the include beside the new one, as `~/.gitconfig.*~`: the name ends in the run's time. The
plan shows ws's lines alone, as the file may hold a credential, an `http.extraHeader` say. A
link at `~/.gitconfig` or on the way is refused. `ws ubuntu guest git included` reads the file on
its standard input and answers by its exit status. It exits 0 where the include sits at the top
once, and 1 where the file lacks it. An include below the file's own settings, which it then
overrides, or a second one, exits 2. The unit then fails and leaves the file untouched: the include
must go to the top, once.
Where the include is missing and the file sets identity or signing of its own, such as
`user.email` or `user.signingkey`, the guard names them: they win over `/etc/ws/gitconfig`'s. So
it names those of git's XDG file, `~/.config/git/config`, which lose to them. The Mac writes the
same file at the same path.

`/etc/ws/gitconfig` takes its settings from `internal/gitcfg`, which the Mac writes too, so
that both sides prune. It sets `fetch.prune`, so a fetch drops the remote-tracking branches that
the remote deleted, a landed pull request's say. A `false` in `~/.gitconfig` keeps them.

## Signing

`/etc/ws/gitconfig` signs each commit with the guest's key, which its host holds, in its TPM or
sealed ([sshagent](../sshagent/README.md#the-keys)). No file in the guest holds the private key. The
`.pub` is the host's, which each setup pushes to `/root/.ssh/ws-sign.pub`, a constant
([The link to the agent](../incus/handles.md#the-link-to-the-agent)). `file/git-key-gone` removes
`/root/.ssh/ws-sign`, a guest's own key of old, which no unit makes now.

`gpg.ssh.program` is `/etc/ws/agent-ssh-keygen`, which runs `ssh-keygen` with `SSH_AUTH_SOCK` at the
guest's socket of the host's agent, `/var/lib/ws/handles/ssh-agent.sock`. So a shell, a unit and claude
sign alike, whatever agent their environment names. An agent forwarded from the Mac, which holds
no key of the guest's, is passed by. Not `/etc/environment` or `IdentityAgent`: a unit starts
from a cleared environment, and `ssh-keygen -Y sign` reads no ssh_config. `ws ubuntu ssh list`
shows the key with the store `host` ([The SSH keys](../../runbook.md#the-ssh-keys)).

The role does not register the key with GitHub:
[The signing key](../devtools/README.md#the-signing-key). To revoke it, follow
[A guest's signing key](../../runbook.md#a-guests-signing-key). `ws ubuntu ssh remove ws-sign` in a
guest deletes the `.pub` alone, which the next setup pushes again.
A guest holds no ssh key for GitHub either:
[A guest's key for GitHub](../../runbook.md#a-guests-key-for-github) removes one made by hand.

Each commit there has the App's bot as author, `zadykian[bot]`, from `gitcfg.Bot()` and `[author]`,
which the Mac's config lacks. Its committer is `zadykian <bot@zadykian.dev>`, from `gitcfg.WS()`, an
address that servers alone use. `git verify-commit` trusts the key for `bot@zadykian.dev` through `/etc/ws/allowed_signers`,
root's and 644, the Mac's path too. Its unit reads the `.pub` through the account, which refuses a
link on the way. Each run replaces a change made to it. A `values.yml`
that names `shell_git_allowed_signers` is refused. So `git verify-commit` fails here
on a commit another key signed, an older machine's say, though GitHub verifies it by the account's
keys.

A signing setting in `~/.gitconfig`, such as `user.signingkey`, `commit.gpgsign` or `tag.gpgsign`,
wins over the role's. The guard names any it finds while the include is missing, and not once it
is in.
To sign with another key, set it there.

The host pushes the `.pub` before the guest's setup, and its plan, read it. A host that lacks the
`.pub` fails the guest's setup, naming `state/ssh-agent-keys`.

## The co-author trailer

A commit that `git commit` or a merge makes on ws, by claude, lazygit, Zed or the shell, carries
one `Co-authored-by: zadykian <me@zadykian.dev>` trailer: the maintainer, whom the App's bot
commits for. GitHub counts a contribution by the author's email or a `Co-authored-by` line, never by
the committer. A squash is the one exception: it joins the messages of its commits, and each keeps
its trailer, so the result can hold two. The push check passes it.
The name and the email are the Mac's identity, `gitcfg.Mac()`. A hook of git's config adds it,
`[hook "ws-co-author"]` on `commit-msg`, which runs
`/usr/local/bin/ws ubuntu guest git commit-msg` with the message's file as its argument. ws runs
`git interpret-trailers --in-place --no-divider --if-exists addIfDifferent` on the file.
`addIfDifferent` adds the line once, so that `--amend`, a message that holds it already and a
second run add none. `--no-divider` keeps a line of three dashes in the body from moving the trailer
above it, out of the last paragraph that the push check reads.
An empty message gets none. Git runs `commit-msg` before its check of an empty message, so a
trailer alone would commit it. Where no editor opens, as with `-m`, `-F`, `--amend --no-edit` and a
merge, git gives the hook `GIT_EDITOR=:`. Its cleanup is then `whitespace`, which keeps comment
lines, so `-m "#42 fix the fan curve"` is a message. ws tells an empty one by its whitespace
alone. With an editor, ws cuts the scissors section, git's comment string, a space, 24 dashes, `>8`
and 24 dashes, whatever `core.commentChar` is, and then the comments, by
`git stripspace --strip-comments`. It cannot see an explicit `--cleanup` or `commit.cleanup`, nor a
`core.commentChar` that `git -c` sets: ws passes none of git's own variables to its commands.
A commit that claude makes holds claude's own trailers too, above the maintainer's
([Attribution](../claude/README.md#attribution)).

The hook runs before a repository's own `commit-msg`, `.githooks` of ws included, and a failing
one, such as a `ws` missing at its path, refuses the commit. A commit that skips hooks, with
`--no-verify`, has none. `git rebase`, `git cherry-pick`, `git revert` and `git am` run no
`commit-msg`, so a commit that any of them writes keeps its message. A rebase's or a cherry-pick's
commit keeps its author too. A revert's and an am's is the machine's own, with no trailer, so the
push check refuses it until `git commit --amend --no-edit` runs the hook on it. A `reword` of
`git rebase -i`, and a `git commit` or a `--continue` after a conflict, run it. Hooks in git's
config came in git 2.54, which [the PPA](../base/README.md#git) gives. The test of the hook, where
the test's binary stands for ws, skips on an older git. `host`'s check of a signed commit, in its
guest, holds the one trailer on the set-up machine
([The `host` job](../../../.github/workflows/host.md)).

## The push check

A push from ws sends no commit that breaks a rule of ws. `[hook "ws-push"]` in `/etc/ws/gitconfig`,
on `pre-push`, runs `/usr/local/bin/ws ubuntu guest git pre-push`, which gets the remote and its URL
as arguments, and the pushed refs on its standard input, as git gives them. For each ref it lists
the commits that no remote-tracking ref holds and the remote's commit at the ref does not, as
`git log LOCAL --not --remotes REMOTE-SHA` does. It refuses a commit by each rule it breaks. A tracking
ref of any remote holds a commit, whichever remote the push goes to. REMOTE-SHA is the fourth field
of git's line. It stands in for the tracking refs that a bare clone lacks. All zeros, or a commit
that the repository lacks, leave out nothing:

- `signature`: `%G?` is not `G`. A good one is one that `/etc/ws/allowed_signers` trusts.
- `signer`: the signer, `%GS`, is not the committer's email, `%ce`.
- `trailer`: it holds no `Co-authored-by: zadykian <me@zadykian.dev>`, unless its author is
  `me@zadykian.dev`. The comparison ignores case, as the hook's `interpret-trailers` does. Such a
  commit is the Mac's, which ws rebased: the rebase signs it as ws and runs no `commit-msg` hook
  ([The co-author trailer](#the-co-author-trailer)).
  `git revert` and `git am` run no `commit-msg` hook either, so their commits lack it. A refusal
  that lists a missing trailer says so: `git commit --amend --no-edit` runs the hook on the last
  commit.

A refusal names each commit by its first 12 characters and lists ten rules at most, one line for
each rule that a commit breaks, and counts the rest. It prints no key. The push stops, and the
hook's exit status is 1. These cases are decided:

- A deleted ref sends no commit, so it passes.
- A new branch is checked by the commits that no remote-tracking ref holds.
- A tag is checked by its commit, which an annotated tag peels to. The tag object's own signature
  is not checked. A tag of a tree or a blob sends no commit.
- A merge commit is checked as any commit. The commits it merges in that no remote-tracking ref
  holds are checked too.
- A commit that the Mac made and ws carries unchanged keeps the Mac's signature. ws cannot check
  it, so the check refuses it where no remote-tracking ref holds it, as after a fetch by URL. A
  fetch from a named remote gives it a tracking ref, and the check lets it pass.
  `git rebase --force-rebase` on ws signs it again.
- A commit that another remote's tracking refs hold passes in a push to this one. A commit of a
  fork, fetched and merged, goes out unchecked under a merge that is signed and credited.
- A commit whose email or a Co-authored-by trailer holds a control character, US, which the check
  reads its fields by, is refused by its name. Replaced objects (`git replace`) stay unread, as the
  push sends the originals.
- A repository with no remote-tracking ref, as a bare clone, checks what the push adds to the
  remote's commit at the ref. A ref that is new to the remote there, or a remote commit that the
  repository lacks, leaves out nothing, so the whole history of the pushed ref is checked.
- An empty range, where every commit is held already, passes. A branch made at a pushed commit
  does.
- A line of the refs of fewer than four fields, or a hook that fails, such as a `ws` missing at
  its path, refuses the push. The line is read from its right, as a local ref may hold spaces:
  the source of `HEAD@{2 hours ago}:refs/heads/x` is one.

The check stops a mistake and not a person. These skip it:

- `git push --no-verify`, and a push through GitHub's API;
- a repository's `hook.ws-push.enabled = false`, and any config that disables or replaces the hook:
  `git -c`, `GIT_CONFIG_COUNT`, or a `hook.ws-push` line in `~/.gitconfig` below the include;
- a repository's `gpg.ssh.allowedSignersFile`, which changes who `G` trusts.

GitHub's own ruleset on every branch, which the maintainer sets by hand
([By hand](../../../README.md#by-hand)), refuses an unsigned push
whatever the machine runs. GitHub enforces the signature alone, and not the trailer.

The hook runs beside a repository's own `pre-push`, and before it.
Hooks in git's config came in git 2.54, which [the PPA](../base/README.md#git) gives. The test of
the check runs on any git with SSH signing, with keys, a config and a bare repository of its own
in a temporary directory. The test of the hook's wiring skips on an older git.

## Git credentials

A guest's git holds no token and no credential program. It reaches GitHub by the host's
[git proxy](../gitproxy/README.md#the-git-proxy), which adds the token, on the loopback port
`127.0.0.1:14380` of the guest's device `git-proxy-git`
([The links to the git proxy](../incus/handles.md#the-links-to-the-git-proxy)).
`/etc/ws/gitconfig` leads each form of GitHub's and gist's URLs there by `url.insteadOf`:

```ini
[url "http://127.0.0.1:14380/github.com/"]
	insteadOf = https://github.com/
	insteadOf = git@github.com:
	insteadOf = ssh://git@github.com/
```

So the two ssh forms go there too. A guest's key for GitHub serves only a form that no line leads
away, as `ssh://git@github.com:22/` or an ssh alias. The git proxy's call to GitHub is HTTPS. A
remote keeps its URL, and `git remote -v` shows it as set.

`url.insteadOf` matches a URL's start as written, case and all. So a remote names `github.com` and
`gist.github.com` in lowercase, as GitHub's own clone URLs do. One of `https://GitHub.com/` goes
straight to GitHub with no token, and a clone of a private repository or a push fails.

git's tokens for servers besides GitHub are the host's secret input `WS_GIT_TOKENS`, which the
git proxy of the guest of `WS_PRIVATE_NETWORK` alone adds
([Git's other servers](../gitproxy/README.md#gits-other-servers)). The host pushes that guest
`/etc/ws/git-proxy/git-servers.toml`, which names each server's URL and key, never a token.
`state/git-tokens` writes `/etc/ws/tokens.gitconfig`, root's and 644, which `/etc/ws/gitconfig`
includes. It leads each URL to the git proxy's route of its key:

```ini
[url "http://127.0.0.1:14380/git.example.com/"]
	insteadOf = https://git.example.com/
```

It follows the servers file whole, and goes without it. The guard refuses the file where a key is
unknown, or a URL holds a space, a quote, a backslash, a `#` or a `;`, or is not `https://`. Where
two URLs match, git takes the longer.

`file/git-tokens-gone` removes `/etc/ws/git-tokens.toml`, which a guest's own secrets task wrote
before the host kept the tokens. A file there by hand stops the run, so that its value moves into
the secrets first.

## Clones

`WS_GIT_CLONES` lists repositories to clone once, as the machine's `values.yml` sets it,
and is empty by default. Each entry takes:

- `repo`: the repository's URL or path, with no token, which the git proxy adds
  ([Git credentials](#git-credentials));
- `dest`: the clone's path, absolute or relative to `/root`.

Each repository is cloned as root, after the routes are written, where its `dest` is missing.
A run never pulls, resets or removes a clone, and leaves alone a `dest` that exists, clone or not.
A private server behind the host's VPN, of the `ikeward` role, is in the reach of the guest of
`WS_PRIVATE_NETWORK` alone ([The guests](../ikeward/README.md#the-guests)). Its git reaches a
server of `WS_GIT_TOKENS` through its host's git proxy, which adds the token
([Git credentials](#git-credentials)). A clone that fails, as from such a server in another
guest, fails its unit, and the next run tries again.

`ws ubuntu guest git clones --check` names each missing `dest` without reaching the server. A URL
of `http://` or `https://` that holds a user name or token fails the guard, as the clone's config
would keep it. So does a
`dest` with `*`, `?` or `[`, as the check for a missing `dest` could take it as a pattern.
