# git

The `git` role sets git up for root on every guest, with the Mac's settings. Each commit is signed
by the host's key and credits the maintainer, and a push refuses a commit that breaks either rule.
git reaches GitHub, and the servers of `WS_GIT_TOKENS`, through the host's git proxy, so no guest
holds a token.

## Use

### Your own settings

`~/.gitconfig` stays yours. ws adds one include at its top, of `/etc/ws/gitconfig`, so that your
own settings win:

```ini
[include]
	path = /etc/ws/gitconfig
```

1. Set your own settings below the include, as `user.signingkey` to sign with another key.
2. Run `ws ubuntu guest git check` to see each setting that shadows ws's. `mise bootstrap` shows
   none of these notes, as mise prints no line of a unit that passes.

### Clones

1. List the repositories to clone once in the machine's `values.yml`, none by default, each a
   `repo` with no token and a `dest`, absolute or under `/root`:

   ```yaml
   WS_GIT_CLONES:
     - repo: https://github.com/zadykian/ws.git
       dest: src/ws
   ```

2. Run `ws ubuntu guest setup`. `ws ubuntu guest git clones --check` names each missing `dest`.

A run never pulls, resets or removes a clone, and leaves alone a `dest` that exists, clone or not.
A clone that fails, as from a server out of the guest's reach, fails its unit, and the next run
tries again.

## Limits

### The include

- A run keeps a `~/.gitconfig` that lacks the include beside the new one, as `~/.gitconfig.*~`.
- An include below the file's own settings, or a second one, fails the unit, which leaves the file
  untouched. Move the include to the top, once.
- A link at `~/.gitconfig`, or on the way to it, is refused.

### Signing

- The guest's signing key is its host's. No file in the guest holds the private key, so a shell, a
  unit and claude sign alike, whatever agent their environment names.
- The role does not register the key with GitHub
  ([The signing key](../devtools/README.md#the-signing-key)). To revoke it, follow
  [A guest's signing key](../../runbook.md#a-guests-signing-key).
- A commit's author is the App's bot, `ws-author[bot]`, and its committer the maintainer. The
  reviewer guest's author is the reviewer App's bot, `ws-review[bot]`, as its git proxy acts as
  that App ([The reviewer's token](../gitproxy/README.md#the-reviewers-token)).
- The committer is the maintainer, as a GitHub App holds no signing key. GitHub signs a bot's
  commit only where its REST API makes one with no custom author or committer, which would
  replace `git push` and change the SHAs. A commit signed here verifies only by a key on a user
  account whose verified email is the committer's.
- GitHub's own Claude app cannot serve as the author: its token leaves only by an Actions OIDC
  exchange inside a workflow run.
- `git verify-commit` trusts the host's key alone. It fails on a commit that another key signed,
  an older machine's say, though GitHub verifies it by the account's keys.
- A guest holds no ssh key for GitHub
  ([A guest's key for GitHub](../../runbook.md#a-guests-key-for-github)).

### The co-author trailer

Each commit that `git commit` or a merge makes on ws carries one
`Co-authored-by: zadykian <me@zadykian.dev>` trailer, as GitHub credits a contribution by its
author or that line, never by the committer. A hook of git's config adds it, beside any of the
repository's own.

- `git rebase`, `git cherry-pick`, `git revert` and `git am` run no `commit-msg` hook. A revert's
  and an am's commit then lacks the trailer: run `git commit --amend --no-edit`.
- A squash joins its commits' messages, so it can hold two trailers.
- `--no-verify` skips the hook.
- The hook cannot see an explicit `--cleanup`, `commit.cleanup`, or a `core.commentChar` that
  `git -c` sets.
- A commit that claude makes holds claude's own trailers too, above the maintainer's
  ([Attribution](../claude/README.md#attribution)).

### The push check

A push from ws refuses a commit that no remote-tracking ref holds where it breaks a rule. The commit
lacks a good signature, its signer is not its committer, or it lacks the trailer though its author
is not the maintainer. The refusal names each commit and rule.

- A commit that another remote's tracking refs hold passes. A fork's commit, fetched and merged,
  goes out under a signed merge.
- A commit that the Mac made and ws carries unchanged passes once a fetch from a named remote
  tracks it. Else rebase it by `git rebase --force-rebase`, which signs it as ws.
- A tag's own signature goes unchecked: the check reads the commit that the tag peels to.
- The check stops a mistake, not a person. `git push --no-verify`, a push through GitHub's API, a
  config that turns the hook off and a repository's `gpg.ssh.allowedSignersFile` skip it.
  GitHub's ruleset refuses an unsigned push whatever the machine runs
  ([By hand](../../../README.md#by-hand)).

### Git credentials

git holds no token and no credential program. `/etc/ws/gitconfig` leads each form of GitHub's and
gist's URLs, the ssh ones too, to the host's [git proxy](../gitproxy/README.md#the-git-proxy),
which adds the token. A remote keeps its URL, and `git remote -v` shows it as set.

- `url.insteadOf` matches a URL's start as written, case and all. A remote of
  `https://GitHub.com/` goes to GitHub with no token, so a private clone or a push fails.
- An ssh form that no line leads away, as `ssh://git@github.com:22/` or an alias, needs a key for
  GitHub that a guest lacks.
- Another server's token reaches every guest's git proxy
  ([Git's other servers](../gitproxy/README.md#gits-other-servers)). The guard refuses a server's
  URL that is not `https://`, or that git's config could not hold whole.
- A tokens' file by hand at `/etc/ws/git-tokens.toml` stops the run: move its value into the
  secrets first.

## See also

- `ws ubuntu guest git --help`: the commands that the role's units and hooks run.
- [The Mac's git](../../../macos/roles/git/README.md): the same settings on the Mac.
- [gitproxy](../gitproxy/README.md): the host's side of git's calls.
