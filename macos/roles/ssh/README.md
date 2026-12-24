# ssh on the Mac

The `ssh` role gives the Mac three names for each server NAME: `host.NAME`, the host, through the
tailnet where it answers; `NAME`, its guest `main`; and `GUEST.NAME` for each guest. A guest goes
through the host. It logs in by seward's key, from the Secure Enclave, through seward's agent. A
bootstrap checks the hosts' text as ssh reads it before any unit runs, and a refusal there stops
the whole bootstrap and changes nothing.

## Use

### seward

seward is the Mac's ssh agent and keys' tool. `make pins` moves it on, with the lock
([The pins](../../../.tools/README.md#the-pins)). By hand, change its pin in
[`mise.macos.toml`](mise.macos.toml) and lock it again with `MISE_LOCKED=0`. The run copies the new seward into
`/usr/local/bin`, then restarts the agent, as the plist stays the same and mise restarts a service
only where its plist changes. On a first run, mise starts the agent after the copy. The copy leaves
`/usr/local/bin/.seward.restart` until the restart is done, so a run that fails between them fails
the check, and the next run copies and restarts again.

The agent runs as mise's user service, in the user's login session. Setup needs the user logged in
at the console. To read its log, run `log stream --predicate 'subsystem == "seward"'`.

### The keys

Setup makes two keys by seward, `ws-auth` for the logins and `ws-sign` for git. It makes them in
the user's own session, as a key that root's session made fails to sign in the user's. On a real
Mac the keys live in the Secure Enclave, and a Mac with none fails there. A virtual machine holds
them as files. The role `git` puts both on GitHub
([The keys on GitHub](../git/README.md#the-keys-on-github)).

Where a `.pub` is left alone, run `seward remove NAME`, and the next run makes the key again.

### The keys' commands

`ws macos ssh keygen NAME`, `list` and `remove NAME` hand the call to seward, so their output and
exit status are seward's. Each refuses root, as the keys and the agent are the user's.

### ssh's hosts

1. Run `ws macos setup` again after Tailscale's login: the first run writes each host's public
   address alone, and a run after the login its tailnet address
   ([The node](../tailscale/README.md#the-node)). A new host joins the tailnet at its enroll, which
   ends by the same bootstrap.
2. Log in to `host.NAME` once `ws macos servers enroll --server NAME` has recorded the host's key,
   or once you trust it by hand ([A host's key](../../runbook.md#a-hosts-key)). ssh refuses the
   host before that.
3. Where macOS asks whether Rex, Zed or another app may find devices on the local network, allow
   it. Only a login by hand at `NAME.local` and a direct way need it.
4. Run `ssh-keygen -R GUEST.NAME` where a new guest reuses a name on a server that stays.
   `ws macos servers remove NAME` drops the lines of `host.NAME` and of its guests, `GUEST.NAME`.
   It leaves a hashed line of a guest other than `main` and `review`.
5. Run `ws macos servers check`, which logs in by ssh with `BatchMode` to each `host.NAME` by
   each path, and to `NAME`. It names each path and login that fails with ssh's last line. Where
   known_hosts lacks a host's key, it prints one line and tries no login of that server's: run
   enroll as the line says. A login to a `main` whose key ssh does not know yet fails: log in once
   by `ssh NAME`, which asks to trust it.

ssh tries a host's tailnet address, then its `WS_PUBLIC_ADDRESS` at `WS_PUBLIC_SSH_PORT`. These
are a home router's, which forwards the port to the host with NAT loopback, or a cloud VM's
([The router](../../../ubuntu/runbook.md#the-router)). A home host and a cloud VM read alike. The
tailnet goes first, as it works on a network that blocks outbound high ports, through Tailscale's
relays on 443.

`NAME.local` is no path of ssh's. Where the router's rule is lost and the tailnet is down, log in at
home by hand: `ssh -o HostName=NAME.local -p 22 host.NAME`. The `-p 22` passes over the block's
port, the router's, as the host's sshd listens on 22
([The host's name](../../../ubuntu/roles/base/README.md#the-hosts-name)).

A guest goes through its host, so a new guest or a fork needs no step on the Mac. `ssh NAME` fails
where the host runs no `main`. It takes no first guest of the list in its place, as a change of
the list's order would move it.

`host.NAME` matches the guests' `*.NAME` too, and ssh keeps a setting's first value. So the host's
block comes first, with `ProxyJump none` and its own port, or ssh would reach it through itself at
port 22.

ssh takes a host's key from `~/.ssh/known_hosts` alone, under `host.NAME`, as enroll records it. The
block's `StrictHostKeyChecking yes` wins over `accept-new` or `no` in `~/.ssh/config`, which would
let a host in that nobody compared. Its `UserKnownHostsFile` wins over another file there, which
enroll neither reads nor writes. A guest's key is trusted at its first login, and sits under its
name.

### The doctor's checks

`ws macos doctor` runs two checks of this role's. `agent` fails where seward's agent lists not both
keys of `ws-auth.pub` and `ws-sign.pub`. It lists them alone, as a sign may ask for a touch.
`servers` runs `ws macos servers check`, within 40 s for all the logins, each of which has 15 s.
The check logs in by each path, as ssh takes the first that answers and would hide a router's lost
forward. A host's tailnet path fails where the app lists no node of it, as every host's does while
Tailscale is down. A new server gets the one line of its host's key until its enroll.

## Limits

- ws's Include goes first in `~/.ssh/config`, as ssh keeps the first value it reads for each key.
  Where the line sits below other settings, or `~/.ssh/config` is a link that lacks it, the unit
  stops: put the line at the top of the file.
- The bootstrap stops where a `Host` or `Match` of `~/.ssh/config`'s own names a server, as its
  `IdentityFile` would add a key to ws's: remove it.
- ssh offers ws one key alone, `ws-auth`, as a key made for another use would go to GitHub unasked.
  Until the agent runs, `ssh NAME` finds no key.
- ws's file carries the patterns of every `IgnoreUnknown` in `~/.ssh/config`, as ssh keeps the first
  it reads. Run the bootstrap again after a change to those. ws reads no file that
  `~/.ssh/config` includes.
- seward makes no key in a `~/.ssh` that another user may write to, so the unit takes those write
  bits away.
- A name `local` is no server's, as its pattern would take each `NAME.local`. Nor is a top-level
  domain, such as `dev` or `app`, as `*.dev` would send `git.example.dev` through the server. ws
  takes the domains from ICANN's section of the public suffix list, as `golang.org/x/net` holds it.
- A name outside that list passes, such as `lan`, `home`, `corp` or `internal`, though `*.lan`
  takes a LAN's `router.lan` too.
- A later release of ws may bring a list that holds a server's name, which is rare. `ws macos setup`,
  in which `ws update` ends, then stops on the name, and so does each command for a server,
  `servers remove` too.
  - Before such an update, remove the server, then add it under another name. Remove leaves
    the Mac's last server: add the new one first, with another `--port` where it has the same
    `--address`.
  - After it, `ws update --version` with the release before brings back a ws that takes the name.
- No guest is named `host`, as `host.NAME` is the host's.
- A session ends after 120 s without word from the server.

### Apple's own keys

On macOS 27, `sc_auth create-ctk-identity -k p-256-ne` with `/usr/lib/ssh-keychain.dylib` makes
an sk-ecdsa key in the Secure Enclave. Its signature sets the user-presence flag, sshd and GitHub
accept it, and it signs with the screen locked. ws takes seward's plain P-256 keys instead, on
CryptoKit's documented API, which Secretive uses too, rather than undocumented attributes.
Apple's route also brings:

- a presence notice from ssh at each login from a terminal, which Zed's forced askpass answers;
- a certificate of one year, though an ended one still signs;
- a silent agent only where ssh's config names `SecurityKeyProvider`, as Apple's ssh skips a
  security key's `IdentityFile` otherwise.

### A YubiKey

seward's keys serve each day's logins and signatures. The YubiKey's OpenPGP authentication key is the
backup for a host's login, by gpg's agent ([The backup key](../../runbook.md#the-backup-key)). A new
key reaches a host by a login, so without a backup a wiped or dead Mac locks its maintainer out.
The backup fails where the YubiKey is lost with the Mac.

The daily keys stay off the YubiKey, and the backup off PIV, which holds the secrets' age identity:
PIV adds setup, and gives no safety beyond the Secure Enclave's. Against a second try:

- ykman has no command that signs, and git signs only through an agent. So with PIV, ssh and git
  would need libykcs11 behind an agent of ws's own, as the stock agent's `-P` list refuses Homebrew's.
- `ykman piv ... generate` always asks the PIN. A PIN that any process can read would weaken the
  age slot that shares it.
- A FIDO2 key fails: GitHub's verifier requires the user-presence flag, and Apple's ssh has no
  FIDO2.

### No notice of a key's use

ws posts no notification when a key signs, as no way delivers one for sure without much more
code. Stock tools give `ssh-add -c` alone, with an `SSH_ASKPASS` script that exits 0: it names no
app and fails closed. Only a proxy agent that reads `LOCAL_PEERTOKEN` names the calling app.
`launchctl setenv` does not reach Apple's launchd agent, and SIP refuses its `kickstart -k`. So an
askpass needs an agent of ws's own, with `EnvironmentVariables` in its plist.

## See also

- [git on the Mac](../git/README.md): the signing key.
- [Tailscale on the Mac](../tailscale/README.md): the hosts' nodes.
- [The firewall](../firewall/README.md): no server opens a connection to the Mac.
