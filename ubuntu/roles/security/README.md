# security

The `security` role lets everyone log in over SSH by key alone, and root by key alone, as on a
cloud VM. fail2ban bans an address that keeps failing. A host sets up ufw too; a guest holds no
filter, as its host filters for it.

## Use

### SSH

1. Leave `WS_KEYS` unset to let ws's own keys in, the YubiKey's and the iPad's
   ([loginkeys](../../../internal/loginkeys/loginkeys.go)). A release that changes them then reaches
   the host by `ws update`. For keys of your own, write a list in the host's `/etc/ws/values.yml`. It
   takes the place of ws's own whole, so repeat there each key of ws's that must still log in. The
   YubiKey's is the Mac's login:

   ```yaml
   WS_KEYS:
     - name: yubikey-5c-nano
       key: ssh-ed25519 AAAA...
     - name: laptop
       key: ssh-ed25519 AAAA...
   ```

2. Run `ws ubuntu host setup`. It writes root's `/root/.ssh/authorized_keys` whole from the list, on
   the host and in each guest. A key that the list lacks leaves, one added by hand too. The plan and
   the run's end name each key that leaves the host, by its fingerprint. A key that a guest alone holds
   shows in `ws ubuntu guest setup --plan` there, and in the host's run on a line that starts with the
   guest's name.
3. Over SSH, keep the session that ran ws open until a new login passes, which the Mac proves by
   `ssh -o ControlPath=none host.NAME`: another session may ride the first one's login.
4. After a key left, end each session that it opened, and each shared connection of its device, as
   both outlive the key. On the Mac, run
   [`ssh -O exit`](../../../macos/roles/ssh/README.md#one-login-to-a-machine) for `host.NAME` on each
   of its two paths, which ends the guests' connections too. For a lost YubiKey, take
   [its page's steps](../../../macos/lost-yubikey.md).

Where the host refuses a key, `ssh -v -o ControlPath=none host.NAME` on the Mac prints the
fingerprint of each key it offers. `ssh-keygen -lf /root/.ssh/authorized_keys` at the host's console
prints those that root takes. A key that root lacks joins by steps 1 and 2.

A new host lets in ws's own keys from its first boot, those of the ws that ran `servers add`
([A new server](../../../README.md#a-new-server)). Write a list of your own into its values after
that. A new guest takes its host's list at its create.

## Limits

- The guard stops the run before passwords go off, on every machine, where root holds no key that
  sshd takes. A key behind a forced command is none, as cloud-init writes for root. The guard reads
  what the unit of `WS_KEYS` wrote.
- The keys of `WS_KEYS` are a host's guard, as a host keeps its guests' secrets. ws's own list holds
  hardware-bound keys alone: the
  [YubiKey's](../../../macos/runbook.md#the-yubikey) and Rex's, from the iPad's Secure Enclave.
  Keep a list of your own hardware-bound by hand, as no check of ws's can tell.
- The host writes its list into each guest's values, so a guest's own file that names `WS_KEYS`
  fails the host's load. A host with a list of its own takes no release's, until the value is
  empty again.
- A fork runs no setup, so it keeps the keys that its parent held at the fork, until its removal. A
  guest restored from a snapshot holds that day's keys until its next setup.
- `.ssh/authorized_keys` is sshd's one source of keys: no `authorized_keys2`, and no command or CA
  of keys that a cloud image may set. A value of sshd's `-o`, or a later `Match` block, still wins,
  and the guard reads neither.
- One login carries 32 sessions at most, on a host and on a guest, by sshd's `MaxSessions`. ssh
  prints that the next one is refused, and logs in anew for it. A login made before a change of the
  limit keeps the old one.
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

- [The runbook](../../runbook.md), for the keys, and step 2 of
  [A new server](../../../README.md#a-new-server), for the provider's firewall.
- [tailscale](../tailscale/README.md#the-port) and [docker](../docker/README.md), whose rules sit
  beside ufw's.
