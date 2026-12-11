# git on the Mac

The `git` role gives the Mac the git settings that ws's guests take, from `internal/gitcfg`, as the
`git` role does on ws ([Signing](../../../ubuntu/roles/git/README.md#signing)). Commits are the
maintainer's, signed by seward's key, and gh is GitHub's credential command, so that a push takes
gh's login.

## Use

- Keep your own settings in `~/.gitconfig`. It includes ws's at its top, so that yours win where
  both set one, such as `user.email`.
- To move gh on, change its pin in [`mise.macos.toml`](mise.macos.toml) and lock it again. The lock
  must hold the new release's URL and SHA-256, as gh's release lists them.

### The signing key

git signs with seward's key `ws-sign` through seward's agent, so that a terminal, an editor and
other apps sign alike, whatever `SSH_AUTH_SOCK` names ([The keys](../ssh/README.md#the-keys)).
GitHub verifies a commit by the signing keys of the committer's account. Add the key there once,
by `gh ssh-key add --type signing`, as [the runbook](../../runbook.md#github) says. Until then,
GitHub shows the Mac's commits as unverified, and the ruleset on `main` refuses them.

### gh

mise installs gh from GitHub's release, checked by the lock's SHA-256, for the tree alone. A unit
copies it into `/usr/local/bin`, where every shell finds it.

## Limits

- Where the include sits below the file's own settings, or comes twice, the unit stops and leaves
  `~/.gitconfig` alone: keep one, at the top. Where `~/.gitconfig` is a link that lacks the include,
  put it at the top of the file the link points to.
- git reads `~/.config/git/config` before `~/.gitconfig`, so ws's settings win over that file's.
- On a real Mac the signing key never leaves the Secure Enclave, and signs only while the Mac is
  unlocked. A virtual machine holds the key as a file.

## See also

- [ssh on the Mac](../ssh/README.md): seward's keys and agent.
