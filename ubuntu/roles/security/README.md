# security

The `security` role lets everyone log in over SSH by key alone, and root by key alone, as on a
cloud VM. fail2ban bans an address that keeps failing. A host sets up ufw too; a guest holds no
filter, as its host filters for it.

## Use

### SSH

1. Before the first run, root's keys are in `/root/.ssh/authorized_keys`: each key of the GitHub
   account, on every side. On a host the installer's answers, or a cloud VM's cloud-config,
   import them ([A new server](../../../README.md#a-new-server)). A guest's first boot fetches
   them ([A guest's instance](../incus/README.md#a-guests-instance)). So the Mac's key, the
   iPad's and the YubiKey's log in alike. ws writes no key, and copies none from another account.
2. Over SSH, keep the session that ran ws open until a new one logs in.

A key added to the account, or dropped from it, reaches no machine that exists: add or delete its
line in root's file there, by hand.

## Limits

- The guard stops the run before passwords go off, on every machine, where root holds no key that
  sshd takes. A key behind a forced command is none, as cloud-init writes for root.
- The account's keys are a host's guard, as a host keeps its guests' secrets. The account holds
  hardware-bound keys alone: seward's from the Mac's Secure Enclave, Rex's from the iPad's, and the
  YubiKey's [backup key](../../../macos/runbook.md#the-backup-key). Keep it so by hand, as no check
  of ws's reads them. The account publishes the ws that runs as root already.
- Root takes the keys once, at the machine's creation, and no run syncs them. A sync would wipe
  CI's key on its runner, and need a stand-in for GitHub.
- `.ssh/authorized_keys` is sshd's one source of keys: no `authorized_keys2`, and no command or CA
  of keys that a cloud image may set. A value of sshd's `-o`, or a later `Match` block, still wins,
  and the guard reads neither.
- fail2ban bans an address for an hour after 5 failed logins in 10 minutes, on every network, with
  no peer exempt. Through a home router's loopback every login of the LAN carries the router's LAN
  address. So one ban shuts the public path for every device of the LAN, the Mac's too. The tailnet
  and the `NAME.local` login stay.
- A host with a VPN gives every guest and fork, and the tailnet's members, the VPN's networks
  ([ikeward](../ikeward/README.md#the-guests)). The tailnet's membership and each service's own
  token guard the VPN's services, as no rule of ws's does.

### No filter

A filter on the machine it guards gives way to the agent, which runs as root. So a guest holds
none:

- A guest is a system container, which its host filters. A cloud VM is a host, and filters as one.
- Docker publishes ports on `127.0.0.1` ([docker](../docker/README.md#published-ports)): reach one
  through an SSH tunnel. A port published on another address is open to every network the machine
  is on.
- The Mac's firewall stays, the one guard where a server reaches the Mac over the tailnet
  ([The Mac's firewall](../../../macos/roles/firewall/README.md)).

### The host's firewall

- A host's ufw denies what comes in and allows what goes out. It lets TCP 22 in from any
  address, so the Mac and a provider's console keep their way. No flag turns it off, as a flag
  would not hold between runs.
- A role that needs a fixed port opens it by a rule of its own in its `mise.host.toml`, named for
  the role, as [tailscale](../tailscale/README.md#the-port) does. A rule that a value sets stays a
  unit, as docker's DNS rule does. mise merges rules by name, so no other role names the rule
  `ssh`.
- ufw's stock rules pass DHCP's answers, ICMP, IPv6's neighbour discovery and mDNS. ws edits
  none of them. [avahi](../base/README.md#the-hosts-name) answers mDNS.
- The installer's answers write ufw's rules into a new host and turn ufw on at boot, so its
  first boot takes SSH alone. Their rule on TCP 22 carries the comment `mise:ssh`, as mise writes
  the rule `ssh`. So the role's first run takes it as its own and adds the rest
  ([The installer's answers](../../../.github/workflows/release.md#the-installers-answers)).
- A cloud VM runs the same commands at its first boot, after sshd is up, then restarts ufw to
  load them. ufw started before them with `ENABLED=no`, and would take itself as on with no rule
  loaded, which fails the role's first rule. A provider's firewall takes the same ports, by hand,
  and covers the window before ([A new server](../../../README.md#a-new-server)).

### Links under the home

ws runs as root, and a link in a home could send its reads, its `chown`, its `chmod` and its
backups to any file. So a unit refuses a link at a file under a home, or at a directory on the way
to it, `/root` included, and names the link and its target. A read of a home file takes a regular
file of 1 MiB at most.

## See also

- [The runbook](../../runbook.md), for the keys and the provider's firewall.
- [tailscale](../tailscale/README.md#the-port) and [docker](../docker/README.md), whose rules sit
  beside ufw's.
