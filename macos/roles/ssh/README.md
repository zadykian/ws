# ssh on the Mac

The `ssh` role gives the Mac three names for each server NAME: `host.NAME`, the host, through the
tailnet where it answers; `NAME`, its guest `main`; and `GUEST.NAME` for each guest. A guest goes
through the host. ssh logs in by a YubiKey's key, through gpg's agent. A bootstrap checks the hosts'
text as ssh reads it before any unit runs, and a refusal there stops the whole bootstrap and
changes nothing.

## Use

### The cards' keys

ssh offers a server the keys of `WS_KEYS` that a card holds, through
[gpg's agent](../devtools/README.md#gpgs-agent). Any one of the cards serves, and setup needs none
plugged in. It writes each key as `~/.ssh/NAME.pub`, by which ssh picks it in the agent.

`WS_KEYS` is the servers' list of login keys ([SSH](../../../ubuntu/roles/security/README.md#ssh)),
and the Mac reads it from the environment alone, as one line of YAML:

```sh
WS_KEYS='[{name: yubikey-5c, key: ssh-ed25519 AAAA..., card: true}]' ws macos setup
```

With none set, a run takes ws's own list, [loginkeys](../../../internal/loginkeys/loginkeys.go). So
set it for each command that runs the bootstrap or reads the cards, or for none. `setup`, `ws update`
and `servers add`, `enroll` and `remove` run the bootstrap. `setup --plan`, `doctor`, `servers check`
and `ssh card` read the cards. A list with no `card: true` is refused.

The first login after the card is plugged in asks for the PIN
([The PIN's prompt](../devtools/README.md#the-pins-prompt)), and a login may wait for a touch. The
YubiKey's light alone says that it waits. ssh starts a dead agent itself, by a `Match` of ws's file.

### ssh's hosts

1. Run `ws macos setup` again after Tailscale's login: the first run writes each host's public
   address alone, and a run after the login its tailnet address
   ([The node](../tailscale/README.md#the-node)). A new host joins the tailnet at its enroll, which
   ends by the same bootstrap.
2. Log in to `host.NAME` once `ws macos servers enroll NAME` has recorded the host's key,
   or once you trust it by hand ([A host's key](../../runbook.md#a-hosts-key)). ssh refuses the
   host before that.
3. Where macOS asks whether Rex, Zed or another app may find devices on the local network, allow
   it. Only a login by hand at `NAME.local` and a direct way need it.
4. Run `ssh-keygen -R GUEST.NAME` where a new guest reuses a name on a server that stays.
   `ws macos servers remove NAME` drops the lines of `host.NAME` and of its guests, `GUEST.NAME`.
   It leaves a hashed line of a guest other than `main` and `review`.
5. Run `ws macos servers check` with a card plugged in, and touch the card where it says so. It then
   logs in by ssh with `BatchMode` to each `host.NAME` by each path, and to `NAME`. It names each
   path and login that fails with ssh's last line. Where no card signs, it tries no login. Where
   known_hosts lacks a host's key, it prints one line and tries no login of that server's: run
   enroll as the line says. A login to a `main` whose key ssh does not know yet fails: log in once
   by `ssh NAME`, which asks to trust it.

ssh tries a host's tailnet address, then its `WS_PUBLIC_ADDRESS` at `WS_PUBLIC_SSH_PORT`. These
are a home router's, which forwards the port to the host with NAT loopback, or a cloud VM's
([The router](../../../ubuntu/bare-metal.md#the-router)). A home host and a cloud VM read alike. The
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

### One login to a machine

The first session to a machine logs in, and each later one rides its connection with no touch: a
terminal, `scp`, Rex and Zed alike. The connection ends 30 minutes after its last session. Its
socket sits in `~/.ssh/ws`, which setup keeps yours alone. A host's tailnet path and its public one
each take a login, as a connection belongs to one address and port. A guest has a connection of its
own, through its host's, whose 30 minutes start when the guest's connection ends.

A session that starts while another one logs in to the same machine waits for that login, then rides
its connection. Where that login fails, it logs in itself at once, and where it takes over 60 s, as
one whose touch nobody gives, it does so then. ssh's file runs `ws macos ssh await` for this before
each session. The ssh that logs in stands in a `.login` file of `~/.ssh/ws`, which holds nobody once
that ssh has ended. Without ws, each session logs in.

- `ssh -O exit NAME` ends a connection with every session on it, NAME as you log in: `host.NAME`,
  `NAME` or `GUEST.NAME`. A host's takes its guests' along.
- For `host.NAME`, it ends the connection of the path that ssh takes now, or says `No such file or
  directory` where that path has none. To end one of the other path, run
  `ssh -O exit -o HostName=ADDRESS -o Port=PORT host.NAME`, with that path's address and port in
  `/etc/ws/ssh_config`.
- `ws macos servers remove NAME` ends the server's connections, as one left open would answer for a
  new server of that name. It misses a host's on the path that ssh does not take now, as the public
  one once the tailnet answers again. With it stays that of a guest that known_hosts holds hashed
  alone, other than `main` and `review`. Each of those ends by itself, 30 minutes after its last
  session.
- To prove a host's key or path, run `ssh -o ControlPath=none host.NAME`, which logs in anew.
- A forward such as `-L` stays open as long as the connection, past the end of its command. Give a
  tunnel `-o ControlPath=none`, and Ctrl-C closes it.

ws gives github.com no such block: git goes there over HTTPS, and the account holds no login key of
the Mac's.

### The doctor's checks

`ws macos doctor` runs two checks of this role's. `agent` fails where gpg's agent lists no card's key
of `WS_KEYS`, as with none plugged in. It lists them alone, as a sign may ask for a touch.

`servers` runs `ws macos servers check`, within 100 s. A card signs once first, within 60 s, as the
logins run at once with 15 s each, too short for a PIN and a touch. Set the card's touch to `cached`,
which holds one for 15 s, or each login waits for a touch of its own.

The check logs in by each path, as ssh takes the first that answers and would hide a router's lost
forward. It rides no live connection, which would answer for a refused key or a lost forward. So a
check that runs past 15 s asks for another touch.

A host's tailnet path fails where the app lists no node of it, as every host's does while Tailscale
is down. A new server gets the one line of its host's key until its enroll.

## Limits

- ws's Include goes first in `~/.ssh/config`, as ssh keeps the first value it reads for each key.
  Where the line sits below other settings, or `~/.ssh/config` is a link that lacks it, the unit
  stops: put the line at the top of the file.
- The bootstrap stops where a `Host` or `Match` of `~/.ssh/config`'s own names a server, as its
  `IdentityFile` would add a key to ws's: remove it.
- ssh offers ws the cards' keys alone, as a key made for another use would go to GitHub unasked.
  With none of the cards plugged in, `ssh host.NAME` prints `Load key "PATH": error in libcrypto`,
  PATH a card's `.pub`, then `Permission denied (publickey)`: plug one in.
- A card's name in `WS_KEYS` names its file: setup replaces a `~/.ssh/NAME.pub` of your own. The
  `.pub` of a card that left the list stays, and ssh reads it no more.
- ws's file carries the patterns of every `IgnoreUnknown` in `~/.ssh/config`, as ssh keeps the first
  it reads. Run the bootstrap again after a change to those. ws reads no file that
  `~/.ssh/config` includes.
- Setup takes the write bits of other users off `~/.ssh`, as one who writes there could put another
  config in place of yours.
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
- A connection ends after 180 s without word from the server. It takes all its sessions along, and
  none comes back.
- After a path drops, a new session may wait those 180 s on the dead connection. `ssh -O exit NAME`,
  by the name that waits, ends the wait. The next session logs in, by the path that answers. For a
  guest, run `ssh -O exit host.NAME` too: with either one left dead, `ssh NAME` waits again.
- A guest's failed login hides its host's cause, as ssh drops the jump's errors where connections are
  shared. It says `Connection closed by UNKNOWN port 65535`, and `ssh host.NAME true` shows the cause.
- An `scp` or `sftp` that starts first logs in for itself alone, as it makes no connection to ride.
  Log in by `ssh NAME` before several at once.
- Zed neither waits for another login to a guest nor holds one back, as it logs in over a socket of
  its own. It rides a connection only where one lives as it connects, so run `ssh NAME` first.
- A session waits for no other login where its name is typed in capitals, or its `-o HostName=` is an
  address that ssh rewrites, as `2001:DB8::1`: ssh changes both only after its config.
- While a connection lives, any process of yours opens a root shell there with no touch. That lasts
  30 minutes after the last session, and on a host up to an hour after the last one in a guest. An
  `ssh -G`, `ssh -O check` or `ws macos servers check` starts a live connection's 30 minutes anew.

### A YubiKey

The YubiKey's OpenPGP authentication key logs in. A key in the Mac's Secure Enclave would leave with
the Mac, and a new key reaches a server by a login alone. With the last card lost, the iPad's key
and the server's console are the way in ([A lost YubiKey](../../lost-yubikey.md)). The key stays off
PIV, which holds the secrets' age identity.
Against a second try:

- ykman has no command that signs. So with PIV, ssh would need libykcs11 behind an agent of ws's own,
  as the stock agent's `-P` list refuses Homebrew's.
- `ykman piv ... generate` always asks the PIN. A PIN that any process can read would weaken the
  age slot that shares it.
- A FIDO2 key fails: GitHub's verifier requires the user-presence flag, and Apple's ssh has no
  FIDO2.

## See also

- [git on the Mac](../git/README.md): the signing key.
- [Tailscale on the Mac](../tailscale/README.md): the hosts' nodes.
- [The firewall](../firewall/README.md): no server opens a connection to the Mac.
