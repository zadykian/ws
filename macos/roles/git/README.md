# git on the Mac

The `git` role gives the Mac the git settings that ws's guests take, from `internal/gitcfg`, as the
`git` role does on ws ([Signing](../../../ubuntu/roles/git/README.md#signing)). Commits are the
maintainer's, signed by a YubiKey's key, and gh is GitHub's credential command, so that a push takes
gh's login.

## Use

- Keep your own settings in `~/.gitconfig`. It includes ws's at its top, so that yours win where
  both set one, such as `user.email`.
- `make pins` moves gh on, with the lock ([The pins](../../../.tools/README.md#the-pins)). By hand,
  change its pin in [`mise.macos.toml`](mise.macos.toml) and lock it again with `MISE_LOCKED=0`.
  The lock must hold the new release's URL and SHA-256, as gh's release lists them.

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
<https://github.com/settings/keys>.

GitHub verifies a commit by the signing keys of the committer's account, where setup adds the key
([The keys on GitHub](#the-keys-on-github)). Until then, GitHub shows the Mac's commits as
unverified, and the ruleset on `main` refuses them.

### gh

mise installs gh from GitHub's release, checked by the lock's SHA-256, for the tree alone. A unit
copies it into `/usr/local/bin`, where every shell finds it.

### The keys on GitHub

Three units ask GitHub through gh, after seward's keys and before Tailscale's unit:

1. `state/gh-login` logs gh in, in the browser, where it holds no login, as
   [the runbook](../../runbook.md#github) says. Where the login lacks one of ws's scopes, it runs
   `gh auth refresh`, which keeps the others. ws asks for `workflow`, as a push that changes a
   workflow needs it, and for `admin:public_key` and `admin:ssh_signing_key`, by which setup
   replaces a key and `ws macos servers remove` deletes a guest's.
2. `state/gh-auth-key` adds `ws-auth.pub` as an authentication key, which root on a server takes
   at its first boot.
3. `state/gh-sign-key` adds `ws-sign.pub` as a signing key.

A key's title is the Mac's local name, from `scutil --get LocalHostName`, the key's name, and the
first 8 hex digits of the Mac's hardware UUID, from `ioreg`, as `studio ws-auth 1A2B3C4D`. The UUID
tells apart two Macs of one name, as macOS derives the name from the model. A key that the account
holds under any title is in sync, as GitHub takes a key once. After `ws macos ssh remove` and a new
key, the unit adds the new key, then deletes each other key of its title and kind, and a run after
a failed delete deletes it. It deletes no key of another title or kind, and `servers remove` never
takes a title that holds a space.

The units are off on a virtual machine, which holds no login and no browser, as Tailscale's is.

## Limits

- Where the include sits below the file's own settings, or comes twice, the unit stops and leaves
  `~/.gitconfig` alone: keep one, at the top. Where `~/.gitconfig` is a link that lacks the include,
  put it at the top of the file the link points to.
- git reads `~/.config/git/config` before `~/.gitconfig`, so ws's settings win over that file's.
- gh's login waits on a person at a terminal: with none, its unit fails and says to run setup in
  one. Each check asks GitHub, so `--plan` fails where GitHub gives gh no answer in 30 s.
- A Mac renamed since its keys went up leaves an old key's title. Where its key changes too, delete
  the old key at <https://github.com/settings/keys>.
- The private key never leaves the card, so with every card lost no commit can be signed until a new
  card's key is in `WS_KEYS`.

## See also

- [ssh on the Mac](../ssh/README.md): the cards' keys, and the login by them.
- [devtools](../devtools/README.md#gpgs-agent): gpg's agent.
