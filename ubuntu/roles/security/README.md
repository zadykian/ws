# security

The `security` role sets up an sshd drop-in that lets everyone log in by key only, and fail2ban for
SSH. A host sets up ufw too, and a guest holds no filter, as below. The role holds
mise config and a spec of ws's units ([The frame](../frame/README.md)):

| File | What it holds |
| --- | --- |
| [`mise.guest.toml`](mise.guest.toml) | The packages, fail2ban's jail and its reload, and its service. |
| [`mise.host.toml`](mise.host.toml) | The same, with ufw's package and service, and its firewall. |
| [`units.toml.tmpl`](units.toml.tmpl) | The units: the lockout guard and sshd's drop-in. |
| [`files/`](files) | The files and the template that mise and the units write. |

## SSH

ws turns SSH's passwords off: everyone logs in by key, and root by key alone, as on a cloud VM.
fail2ban bans an address for an hour after 5 failed logins in 10 minutes, by its ban action of
nftables, which the package `nftables` gives. sshd's own penalties slow one that keeps failing. Both
hold on every network, with no peer or network exempt. Root logs in by the keys that
[the runbook](../../runbook.md) imports from the GitHub account into `/root/.ssh/authorized_keys`;
ws writes none and copies none from another account's file ([A new
machine](../../../README.md#a-new-machine)). The drop-in names `.ssh/authorized_keys` as the one
file of keys, so sshd reads no `authorized_keys2`. It turns `AuthorizedKeysCommand`,
`AuthorizedPrincipalsCommand` and `TrustedUserCAKeys` off too, which a cloud image may set, so that
the file is sshd's one source of keys. A value that sshd's command line gives by `-o`, or a later
`Match` block, still wins over the drop-in, and the guard reads neither. It limits no user, so the
installer's user keeps its keys. Over SSH, keep the session that ran ws open until a
new one logs in. The guard `guard/security-keys` stops the run before passwords go off in two
cases, and a host's in a third, below. One is that root has no key to log in with. A key behind a
forced command is none, as cloud-init writes for root. The other is a file of keys that sshd passes
over. A container too, as it may run sshd. It stops it on every machine where `/root` is not
root's home in `getent passwd`. sshd's drop-in lands only after `sshd -G` accepts it, and sshd
reloads after a change, once, in its unit.

A host keeps its guests' secrets, so the Mac's key alone logs in as its root. The iPad and any
other device log into a guest. `WS_SECURITY_MAC_KEY_FINGERPRINT`, a host's value, is the Mac key's
SHA-256 fingerprint, as `ssh-keygen -l` prints it, and ws still copies no key. On a host the guard
fails in a third case: the value is empty, or a key that lets a login in has another fingerprint. A
line that holds no key it can read fails it too, as sshd may take a type that the guard does not
know. A key behind a forced command is none here too. The installer's first boot keeps the line of
that fingerprint alone, and [the server's runbook](../../runbook.md) does so by hand. Where the
Mac's key changes, its line and the value change together, by hand. A host keeps sshd, as the Mac's
commands reach it by SSH. The guard reads root's file alone, so on a host set up by hand the
installer's user, which holds sudo, drops each other key too.

## No filter

ufw and a table of ws's own sit on the machine they guard, where the agent runs as root and gets
past them. So a guest holds none, and no other role sets one up:

- A guest is a system container, isolated by its host, which filters what it sends and what
  reaches it. A cloud VM is a host, and filters as any host does, below.
- Docker's published ports go on `127.0.0.1` ([docker](../docker/README.md#published-ports)): reach
  one through an SSH tunnel. A port published on another address, as in `-p 0.0.0.0:8080:80`, is open
  to every network the machine is on, wherever nothing filters it.
- The Mac's firewall stays, the one guard where a server reaches the Mac over the tailnet
  ([The Mac's firewall](../../../macos/roles/firewall/README.md)).

`TestGuestHoldsNoFilter` fails where a guest's file names ufw, a firewall or the old table. It
fails where the spec of a role with a guest's file names one too, but in a unit that the host
alone runs.

## The host's firewall

A host sets up ufw in `mise.host.toml`: incoming denied, outgoing allowed, and the rule `ssh` for
TCP 22. mise merges rules by name. So `TestFirewallLetsSSHIn` holds that rule whole, and
`TestFirewallSSHRuleIsSecuritysAlone` holds that no other file names it or port 22. A role that
needs a fixed port opens it by a rule of its own in its `mise.host.toml`, named for the role, as
[tailscale](../tailscale/README.md#the-port) does. A rule that is a value, or names more than a
port, stays a unit, as docker's `state/docker-dns` does.

ufw stays on at every host, a cloud VM too, and no flag turns it off: a flag would not be kept
between runs. Its incoming default shuts a guest's way into the host. Its rules do a cloud VM no
harm. TCP 22 comes in from any address, so the Mac's login and a provider's console over SSH keep
their way. Outgoing is allowed, so cloud-init, the provider's agent and its metadata answer as
before. Tailscale's UDP port, 41641, comes in from any address, and no rule names
a LAN's range or the cable's interface ([tailscale](../tailscale/README.md#the-port)). ufw's `before.rules` pass DHCP's
answers, ICMP, IPv6's neighbour discovery and UDP 5353 to mDNS's groups, which
[avahi](../base/README.md#the-hosts-name) answers: ws adds no rule and edits neither file. SigNoz
publishes on `127.0.0.1` alone, so Docker's way past ufw opens no port. The provider's firewall
lets in the same ports ([the runbook](../../runbook.md#the-steps-by-hand)).

## Links under the home

ws runs as root, and a link in a home could send its reads, `chown`, `chmod` and backups to any
file. The code states that reason for a home that another user owns, as the installer's user
does. root owns `/root`, and the roles' files there take the same guard: the code gives no other
reason. ws reaches a file under a home through the account alone: as a home file
(`Account.File`, `Account.Dir`), a removal (`Account.Absent`) or the guarded read
(`User.ReadHome`). The file kind's units take that way for each file whose owner is the account.
Each refuses a link at the file, or at a directory between the home and it, and names the
link and its target. The check looks as the unit plans, and a home file or a removal looks again as
it applies. A read of a home file opens each directory below the home, and the file, following no
link. It reads a regular file of 1 MiB at most, with its owner and mode from that open. `rm` and
`git` stay outside the bound.
