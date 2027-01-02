# git on the Mac

The `git` role gives the Mac the git settings of ws's guests, by the plain file
[`files/gitconfig`](files/gitconfig). A test of the guests' role holds the settings that both
sides share equal. The author and the signing key are each side's own
([Signing](../../../ubuntu/roles/git/README.md#signing)). Here commits are the maintainer's, signed
by a YubiKey's key, and gh is GitHub's credential command, so that a push takes gh's login.

## Use

- Keep your own settings in `~/.gitconfig`. It includes ws's at its top, so that yours win where
  both set one, such as `user.email`.
- `make pins` moves gh on in [`mise.macos.toml`](mise.macos.toml)
  ([The pins](../../../.tools/README.md#the-pins)), or you do
  ([A pin by hand](../../../.tools/README.md#a-pin-by-hand)). Then the lock must hold the new
  release's URL and SHA-256, as gh's release lists them.

### The signing key

git signs with the key of the YubiKey that is plugged in, any one of `WS_KEYS`'s cards
([The cards' keys](../ssh/README.md#the-cards-keys)). No `user.signingKey` names it, as git would then
fail by another card. git asks `/etc/ws/card-signing-key`, which prints the first card's key that
gpg's agent lists. It signs through `/etc/ws/agent-ssh-keygen`, so that a terminal, an editor and
other apps sign alike, whatever `SSH_AUTH_SOCK` names. Both start a dead agent.

A commit may ask for the PIN and wait for a touch, which the YubiKey's light alone shows. With no card
plugged in it fails, and git's warning names the cards. A `user.signingKey` of your own in
`~/.gitconfig` wins over the cards.

`git verify-commit` trusts each card's key, by its line in `/etc/ws/allowed_signers`. A card that
leaves `WS_KEYS` keeps its line, so that its commits verify still. To stop trusting a lost card, take
it out of `WS_KEYS`, then delete its line there through sudo, and its key at
<https://github.com/settings/keys> ([A lost YubiKey](../../lost-yubikey.md)).

GitHub verifies a commit by the signing keys of the committer's account, where setup adds the key
([The keys on GitHub](#the-keys-on-github)). Until then, GitHub shows the Mac's commits as
unverified, and a ruleset that requires signed commits refuses their push.

### gh

mise installs gh from GitHub's release, checked by the lock's SHA-256, for the tree alone. A unit
copies it into `/usr/local/bin`, where every shell finds it.

### The keys on GitHub

Two units ask GitHub through gh, after ssh's files and before Tailscale's unit:

1. `state/gh-login` logs gh in, in the browser, where it holds no login, as
   [the runbook](../../runbook.md#github) says. Where the login lacks one of ws's scopes, it runs
   `gh auth refresh`, which keeps the others. ws asks for `workflow`, as a push that changes a
   workflow needs it, and for `admin:ssh_signing_key`, by which setup adds a card's key, and
   `ws macos servers enroll` and `ws macos servers remove` delete a guest's.
2. `state/gh-sign-key` adds each card's key as a signing key, titled by the card's name in
   `WS_KEYS`. It needs no card plugged in.

A key that the account holds under any title is in sync, as GitHub takes a key once. The unit deletes
no key: GitHub verifies a commit at its push, and a retired card's may not be pushed yet.

The units are off on a virtual machine, which holds no login and no browser, as Tailscale's is.

## Limits

- Where the include sits below the file's own settings, or comes twice, the unit stops and leaves
  `~/.gitconfig` alone: keep one, at the top. Where `~/.gitconfig` is a link that lacks the include,
  put it at the top of the file the link points to.
- git reads `~/.config/git/config` before `~/.gitconfig`, so ws's settings win over that file's.
- gh's login waits on a person at a terminal: with none, its unit fails and says to run setup in
  one. Each check asks GitHub, so `--plan` fails where GitHub gives gh no answer in 30 s.
- The private key never leaves the card, so with every card lost the Mac signs no commit until a new
  card's key is in `WS_KEYS`. A guest signs by its own key
  ([Signing](../../../ubuntu/roles/git/README.md#signing)).

## See also

- [ssh on the Mac](../ssh/README.md): the cards' keys, and the login by them.
- [devtools](../devtools/README.md#gpgs-agent): gpg's agent.
