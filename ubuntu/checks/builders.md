# What the builders left to the real machine

Each line is a claim that a sub-issue's builder could not prove, as its handoff wrote it, with
where it runs, its command and what passes. The [checks](README.md) hold the issues' own. A
line that a script covers names it. The rest are by hand, on the host unless the line says
otherwise. Run `ws ubuntu host setup` twice first, with the guests of the checks. `incus` is run
as root on the host. A cloud VM is a host too, set up by the runbook's steps by hand.

## A cloud host

1. A cloud VM set up by [the steps by hand](../runbook.md#the-steps-by-hand) runs
   `ws ubuntu host setup` twice, and `ws ubuntu host setup --plan` exits 0 after each. `fans`,
   `cable` and nvidia's driver say in a line that they are off by their facts.
2. The provider's firewall lets in TCP 22 and the tunnels' UDP ports alone, the host's and each
   guest's. The Mac then reaches the host and each guest through its tunnel, and
   `ufw status verbose` shows incoming denied.
3. The drops: `incus network acl show ws-egress` holds the host's public address as a `/32`, and
   `168.63.129.16/32`. In a guest, `curl -m 5 http://169.254.169.254/` fails, and so does
   `ping -c 1 -W 2 ADDRESS`, ADDRESS the host's public one. The bridge has no IPv6
   (`ipv6.address: none`), so `ip -6 address show scope global` in a guest prints nothing, and no
   guest reaches the host's IPv6 address. The pool on the attached volume:
   `incus storage show ws` holds its `/dev/disk/by-id/ID` as `volatile.initial_source`, and
   `zpool list ws` lists it after a reboot.

## The host's first boot and its firewall

4. CI's `host` job runs the forward-policy case and the ports on loopback in its guest `ci`, on a
   booted runner. Its first run on the landing pull request shows it. [The host job](../../.github/workflows/host.md)
5. CI's `host` job has never run. Its first run must show the setup twice with plan 0 after each.
   It must show fans off by their fact, ufw with SSH and Docker's rules, sshd taking keys alone,
   and a container resolving a name. It proves `otlp-checks.sh` on alpine and ufw's rule line for
   4317. It proves plan 0 after the socket's units too. [The host job](../../.github/workflows/host.md)
6. The first boot after the installer reaches `ws ubuntu host setup` with no `values.yml` error:
   `ws ubuntu host values check` exits 0, and `cloud-init status --long` ends `done`.
7. With ufw and Docker on the host, a published port on another address is open on every
   network, as Docker's rules come first. Check that no container of ws's publishes one:
   `docker ps --format '{{.Ports}}'` lists none beyond loopback, and `host.sh 8` finds no
   listener on every address but SSH, the DHCP client and the tunnels' UDP ports.
8. The container proof was not run: `units.verified` is made by the bootstrap and a real run.
   `host.sh 10` after two setups shows it.
9. On a real host, a container on `docker0` and one on a compose network (`br-+`) both reach
   `BRIDGE:4317`. `guests.sh 9` covers a guest's. On the host, run
   `docker run --rm -i alpine:3.24.3 ...` as `.github/otlp-checks.sh IMAGE` does, once on the
   default bridge and once with `docker network create n` and `--network n`. SigNoz shows the data
   under the host's `host.name`: in its UI, or by the query of `guests.sh` with the host's name.
10. A moved `WS_DOCKER_BRIDGE_IP` restarts `otelcol-docker.socket` after Docker moves `docker0`:
    change the value, run `ws ubuntu host setup`, then `systemctl is-active otelcol-docker.socket`
    and `ss -ltn | grep 4317` show the new address.
11. ufw's rule for 4317, and a published port on another address, on the real host:
    `ufw show added | grep 4317` holds the rule, and `host.sh 8` finds no stray allow.

## Incus's objects

12. `incus network acl list --format json`, `incus network list --format json` and `incus profile
    list --format json` print an array whose elements have `name`, and an empty list prints `[]`.
    `incus profile list --format json | jq 'map(.name)'` must hold `ws`.
13. `incus ... edit NAME` and `create NAME` take YAML on stdin with no flag. `incus profile show
    ws | incus profile edit ws` exits 0 and changes nothing, and so does the same for a network,
    an ACL and the pool. `ws ubuntu host setup --plan` exits 0 afterwards.
14. A YAML edit of a pool or network from the listed keys is accepted, with no key of `used_by`,
    `status` or `managed`. The plan after an edit by hand, such as `incus network set incusbr0
    ipv4.nat false`, shows the change and the run mends it.
15. The bridge lists `type: bridge` and `managed: true`, and `incus network create incusbr0 --type
    bridge` takes the YAML on stdin: `incus network show incusbr0 | grep -E 'type|managed'`.
16. `incus storage create ws zfs` on stdin YAML with `config.source: /dev/...` makes the pool, and
    `incus storage show ws` holds the partition as `volatile.initial_source`, `source` being the
    pool's name. A second run changes nothing.
17. Zabbly's key fingerprint `4EFC 5906 96CB 15B8 7C73 A3AD 82CC 8797 C838 DCFD` matches the key
    URL: `curl -fsS https://pkgs.zabbly.com/key.asc | gpg --show-keys --with-colons | grep ^fpr`
    prints it without the spaces, among its lines.
18. Incus reads root's range from `/etc/subuid` as it first starts, and needs no `incus admin
    init`: on a new host, `incus info | grep -A3 idmap` shows the range `1000000`, size
    `1000000000`.
19. The ZFS module loads on the host's kernel: `modprobe -n -v zfs`, then `zpool list ws`.
20. The first boot's setup fails at the pool where no `WS_INCUS_POOL_SOURCE` is set. Then the
    value goes in `/etc/ws/values.yml` and a second `ws ubuntu host setup` makes the pool.
21. `security.port_isolation` and `security.mac_filtering` are accepted on a managed network's
    NIC: `incus config device show NAME | grep -E 'isolation|filtering'`.
22. The ACL's `destination` takes a comma list of CIDRs, and the drops apply to guest-to-host
    traffic, so a guest reaches no port of the host's, SSH included. `guests.sh 3` covers it.
23. Each `linux.kernel_modules` entry loads on the host's kernel: `modprobe -n -v` of each name in
    `incus profile get ws linux.kernel_modules`. A missing one fails a guest's start.
24. A guest's resolver is the DHCP's, never the bridge's address: in a guest, `resolvectl dns` or
    `cat /etc/resolv.conf` names `9.9.9.9` and `1.1.1.1`, or the values' resolvers.
25. `incus launch local:ALIAS NAME` and `incus config edit NAME` take the instance YAML on stdin.
    A live NIC `ipv4.address` edit applies: change a guest's `address` in the list, run the
    setup, and `incus list NAME -c 4` shows it. Ubuntu's root tarball imports with ws's metadata,
    and cloud-init takes the seed: `incus image list`, and in the guest `cloud-init status`.
26. `volume.zfs.use_refquota` and `volume.zfs.reserve_space` reach the guest's root volume, and
    the root `size` is the quota. `zfs get refquota,refreservation ws/containers/NAME` prints the
    disk's size twice. Daily snapshots expire:
    `incus config get NAME snapshots.expiry`.
27. The idmap range with `security.idmap.isolated` holds. So does overlayfs for Docker in a
    nested unprivileged guest. `cat /proc/self/uid_map` in each guest shows a range apart from
    the other guests', and check 1 shows Docker's driver.
28. `nft -j list set bridge ws_sources owned4` prints `elem[].concat = [addr, ifname]`, and an
    empty set prints no `elem`. Run it with guests, and again after `nft flush set bridge ws_sources
    owned4`, which `ws ubuntu host setup` mends.
29. `incus exec` passes the exit status through: `incus exec NAME -- false; echo $?` prints 1. The
    guest's setup works under its NIC's ACLs, with GitHub and apt reachable, and the guest takes
    the pushed ws: `incus exec NAME -- ws ubuntu guest setup --plan` exits 0.

## The table of sources

30. `nft -c -f` accepts the file: `nft -c -f /usr/local/lib/ws/incus/sources.nft` exits 0, with
    `arp saddr ip . iifname @owned4` and `destroy table`. The unit loads it in a namespace of its
    own with `unshare --net`: `systemctl status incus-sources`.
31. The table and Incus's MAC filter hold together on one port. A guest's ARP and IP from its own
    address pass. A forged one in the subnet or the slots drops. A lease from `0.0.0.0` passes.
    `guests.sh 3` covers the forged ones, and a new guest's lease is check 11. The table leaves
    Docker's bridges on the host alone: SigNoz's containers stay healthy, `docker ps`.
32. ufw's `user.rules` holds `route:allow any any 0.0.0.0/0 any 0.0.0.0/0 in_incusbr0`, so a
    second run changes nothing: `grep in_incusbr0 /etc/ufw/user.rules`, and `host.sh 10`.
33. No `br_netfilter` loads, which `host.sh 7` shows. A guest's Docker network with ICC off
    fails, as ws does not support it. In a guest, `docker network create -o
    com.docker.network.bridge.enable_icc=false n` fails, or a container on it reaches no other.
34. `nft -s -t list table bridge ws_sources` prints the same in force as in the unshared load.
    A frame tagged VID 0 drops: from a guest, `ip link add link eth0 name v0 type vlan id 0` with
    `ping -I v0` reaches nothing. `systemctl show incus.service -p Requires` names
    `incus-sources.service`.

## The tunnels

35. networkd accepts `IPv4Forwarding=yes` and a `[Route]` on an interface with no address, and
    creates `wgN` with the key file: `ip -br link show wg1` and `wg show wg1`.
36. `ufw insert 1 deny in on wgN` goes before the host's SSH rule, and ufw's route rules by way-in
    `wgN` pass what the NIC's ACLs allow: `host.sh 8` and `ufw status numbered`.
37. rp_filter on `wgN` and `incusbr0` lets a peer's reply from the guest return. `mac.sh 4` logs
    in. If it hangs, `sysctl -w net.ipv4.conf.all.rp_filter=2` is the loose setting to try.
38. A NIC `ipv4.routes` of `10.99.N.1/32` works with a static `ipv4.address`, and the guest holds
    that address: `incus exec NAME -- ip -4 -o addr show dev eth0`.
39. The NIC's ingress ACL applies to the packets that the host forwards from `wgN` to the
    guest. `ws-ingress` allows only as written. `mac.sh 4` passes. From the Mac, a port of the
    guest that the ACL leaves out, such as 8080 with a listener, does not connect.
40. `ip rule add iif wgN lookup T priority T` and the route `default via GUEST dev incusbr0 onlink
    table T`, T being 1000 plus N, forward with no NAT: `host.sh 7`, and `mac.sh 4` shows
    `10.99.N.2`.
41. `tunnel-forward.service` runs after boot once `incusbr0` exists, and retries on failure:
    after a reboot, `systemctl status tunnel-forward` and `host.sh 7`.
42. The Mac handshakes with `wgN`'s public key, which `guests check` shows: `ws ubuntu host tunnel
    guests check` on the host, then `mac.sh 4`, and a peer's reply returns by the same route.
43. `iifname "ws-NAME" meta mark set` in the bridge's input hook keeps the mark to the ip forward
    hook. `oifname wgN meta mark != M drop` at priority raw passes a guest's replies. Read
    `nft list table ip ws_guest_out`. `mac.sh 4` works, and a guest's forged reply, check 3,
    does not.
44. networkd keeps the rule and route of `ip` after `systemctl restart systemd-networkd`: restart
    it, then `host.sh 7`. `service/tunnel-networkd` restarts it once.
45. On the Mac, `ws macos secrets add HOST` reads `ssh HOST cat /var/lib/ws/secrets-key/secrets-key.pub`
    and `/var/lib/ws/keys/host/deploy.pub`, its `secrets key:` line is the last line of the host's
    setup, and its `ssh -t HOST /usr/local/bin/ws ubuntu host setup --secrets` works.
46. A guest's tunnel needs its key at `/etc/wireguard/wgN/mac.pub` on the host, and the host's
    `ws ubuntu host setup` before the guest's check prints its `WS_PUBLIC_KEY`.
47. The router forwards UDP `WS_TUNNEL_PORT` of each guest, and the host's, to the host:
    [the router](../roles/cable/router.md). `mac.sh 4` over the remote way, from the hotspot.

## The link to SigNoz

48. The real proxy device makes the socket owned by uid 800 at 0600 in an idmapped guest:
    `guests.sh 9` checks the owner and mode.
49. forkproxy runs as the guest's id on the host and still reaches `127.0.0.1:4319`:
    `pgrep -u "$(incus config get NAME user.ws.uid)" -f forkproxy` finds it, and check 9 passes.
    CI's `host` job settles it for its guest `ci`: "the guest's forkproxy runs as its id".
50. Incus makes `/var/lib/ws/handles` from the image's template file, so a guest's first start
    does not fail a device: launch a new guest and `incus list` shows it `Running`. CI's `host`
    job checks the directory in its guest `ci`.
51. A collector's `unix://` exporter works over the real device, and SigNoz receives a guest's
    data: check 9.
52. A guest whose device lost `security.uid`, `security.gid` or `mode` is edited back by the next
    run: `incus config device unset NAME otlp mode`, then `ws ubuntu host setup` restores it. A
    missing directory fails a guest's start: remove `/var/lib/ws/handles` from a stopped guest's
    disk and start it, and `incus start` fails on the device.

## The GPU and the host's VPN

53. `incus config edit` accepts a `gpu` device `{type: gpu, vendorid: "10de"}`, and a second guest
    holds it too: `incus config device show NAME | grep -A2 gpu`, `guests.sh 2`.
54. `/dev/nvidia0` and `/dev/nvidia-uvm` exist after the host's boot with Ubuntu's packages, or
    the wait times out and a guest starts without them: `ls /dev/nvidia*` on a cold boot, and in a
    guest. `nvidia-modprobe -u` creates the uvm node.
55. A container's `nvidia-smi` works with the userspace package alone, whose compute library
    installs at the same version: `guests.sh 2`, and `apt-cache policy` of its
    `nvidia-*-server` package after the host's driver moves.
56. `/sys/module/nvidia/version` reads in a container as the host's, and `apt-get install`
    of that package at `=V-*` takes a glob. A pin at 1001 does not make a plain `apt-get
    upgrade` downgrade it wrongly: `apt-get -s upgrade` in the guest lists no nvidia package.
57. strongSwan's ESP tunnel comes up on the host beside Incus's, ufw's and Docker's rules.
    `ws_guest_out`'s drop keeps every forward off `ikeward0` but the VPN guest's: check 5.
58. `systemctl show incus.service -p Wants,After` names `ws-nvidia-devices.service`, and the unit
    is active with no GPU module loaded. CI's `host` job runs it on a runner with no GPU, where
    the unit is off by `gpu_vendor`.

## The secrets on the host

These are the open points of the build that moved a guest's secrets to its host. A guest is one
the host serves, and the VPN's guest the one whose values hold `WS_PRIVATE_NETWORK`.

59. apport and cores: `systemctl is-enabled apport.service` prints `masked`. After a reboot,
    `sysctl -n kernel.core_pattern fs.suid_dumpable` prints `|/bin/false` and `0`, as no unit
    writes them after `systemd-sysctl`.
60. zram: change `WS_BASE_SWAP_SIZE_MB` and run the setup, and `zramctl` shows the new size with
    `/dev/zram0` the one swap. At `0`, after a reboot, there is no `/dev/zram0`, as ws's file
    with no `[zram0]` stands over the package's. On Azure, check 13 after a reboot.
61. claude's history in a guest: `tail -n 1 /root/.claude/history.jsonl | jq .timestamp` prints
    milliseconds since the epoch, 13 digits. `systemctl status ws-claude-history.service` shows
    its last run passed on that file. claude's own sweep keeps 14 days of transcripts:
    `find /root/.claude/projects/ -name '*.jsonl' -mtime +15` prints nothing, with the slash, as
    `find` follows no link given as its start.
62. bash's history with ble.sh attached: in a guest's ssh session, run `echo` with a made-up
    `ghp_` and 36 letters, then `history | grep -c ghp_` prints `0`.
63. strongSwan's journal filter: after `systemctl restart strongswan`, `systemctl show -p
    LogFilterPatterns strongswan.service` lists the five patterns. A VPN that ran before the
    landing logs unfiltered until that restart.
64. A guest's first run after the landing removes `/etc/ws/env`, `/etc/ws/gh-token` and
    `claude.env`, check 15. gh's `hosts.yml` then holds the placeholder `ws-git-proxy` alone.
65. A guest made before its image held `/var/lib/ws/handles` fails to start on its new devices:
    launch it anew, as [handles.md](../roles/incus/handles.md) says. After the host's setup,
    `incus list` shows every guest `Running`.
66. The Mac's key: after the installer's first boot, `ssh-keygen -lf /root/.ssh/authorized_keys`
    prints one line, whose fingerprint is the value `WS_SECURITY_MAC_KEY`. No guest holds
    `/dev/incus`: `incus exec NAME -- test ! -e /dev/incus`. `apt-config dump | grep
    Automatic-Reboot` prints `"true"`.
67. A guest that took the host's tree, from a build that names no release, has no checkout, so a
    release's setup fails there until `/opt/ws` goes: `incus exec NAME -- rm -rf /opt/ws`, then
    `ws ubuntu host guests setup NAME`.
68. A guest that ran in the self-contained mode keeps `/opt/signoz` and `wg0`, as no unit removes
    them: `incus exec NAME -- test ! -e /opt/signoz`, and `ip link show wg0` there fails. Remove
    them by hand where not.
69. A cloud host: `modinfo zfs` names the module. A provider that maps a public address onto a
    private one escapes the drop: item 3's ping from a guest fails. Where the uplink's MTU is under
    1500, as GCP's 1460, a guest's download of 100 MB and an `scp` through its tunnel both end.
    On Azure, `nft list ruleset | grep 168.63.129.16` shows waagent's rule in an output chain
    alone, so the ACL's drop of the address is what stops a guest.
70. A cloud VM with a vTPM on holds the fact `tpm`. After a stop and a start of the VM, check 12
    passes, its seals open. Where they do not, the provider keeps no vTPM state: turn it off.
71. A Mac with tunnels to the guests of a cloud host alone: `ws macos setup --plan` exits 0, and
    `mac.sh 4` logs in, so the Mac's firewall keeps its rules for those tunnels.
72. The TPM's agent: remove a guest's `sign.pub` on a host with a TPM, and `ws ubuntu host setup`
    puts it back by `ssh-tpm-keygen --print-pubkey`, equal to its agent's `ssh-add -L`. After the
    runbook's lockout step, `tpm2_getcap properties-variable` prints `lockoutAuthSet: 1` under
    `TPM2_PT_PERMANENT`.
73. With a TPM, `ssh-add -D` at a guest's agent: ssh-tpm-agent 0.8.0 takes it, and lists no key
    until its restart. In the guest, `ssh-add -D` and `ssh-add -L`, then on the host
    `systemctl restart ws-ssh-agent@NAME.service`, and check 14 passes. Note in the issue what it did.
74. A change of `ws-ssh-agent@.service` reaches a running guest's agent at its next start alone. After
    a setup that changed it, `systemctl restart ws-ssh-agent@NAME.service` for each guest.
75. Each guest's `/var/lib/ws/keys/guests/NAME/sign.pub` is a signing key of the machine account,
    and its old `ws-sign` key is gone from it: the account's SSH signing keys on GitHub.
76. The host's lock: in a clone, not `/opt/ws`, `MISE_ENV=host mise -C ubuntu/host lock --platform
    linux-x64,linux-arm64`, then `git diff --exit-code ubuntu/host/mise/mise.host.lock` exits 0.
77. `ws macos secrets add HOST` against a host before its first setup says to run
    `ws ubuntu host setup` there first, and against a host that is down gives ssh's failure.
    `ws macos remove HOST` with the host down prints its `By hand:` line and changes no secret. A
    remove of a host that answers drops its secrets key and its deploy key on the secrets' repository.
78. The VPN's guest: `ufw status` holds a route rule of each listed peer out `ikeward0`.
    `ip route show table T | grep throw`, T being 1000 plus N, lists the floors before and after
    `networkctl reload`. In the guest, `resolvectl domain` shows `~.` on eth0, and `networkctl
    status eth0` names `10-netplan-eth0.network`. Check 16 passes with `ws-egress-vpn`'s prefixes.
79. The git proxy: a run that seals a token anew restarts each `ws-git-proxy@NAME.service` once,
    its `ActiveEnterTimestamp` after the credential's time, and a second run restarts none. The
    VPN's guest's `ws-git-proxy@NAME.service.d/ws-git-tokens.conf` allows the real floors, and check
    18's GIT_REPO passes.
80. In a guest, `mise settings get github.gh_cli_tokens` prints `false`, and gh-stack's calls pass
    by the git proxy, with no 401 in its journal: check 18 by hand.
81. After the landing, replace `WS_GITHUB_TOKEN` and `WS_GIT_TOKENS` in the secrets' repository,
    then revoke the tokens of old. Two gaps stay open until the git proxy's token is the machine
    account's. A guest may push to the secrets' repository, which the secrets task's next run loads.
    It may also create a `v*` tag, a release that `ws update` takes.
82. The fork service: after `ws ubuntu host setup`, `systemctl is-active ws-forks.service` prints
    `active` and `ws ubuntu host forks list` prints nothing. In a running guest, `ws ubuntu guest
    fork list` exits 0 with no line. A guest made before the handle `fork` gets its device at the
    host's next setup: `incus config device show NAME` lists `fork`. CI's `host` job settles it
    for `ci` alone, which is made with the device ([host-forks.md](../../.github/workflows/host-forks.md)).
83. The registry mirrors: `systemctl is-active ws-registry@ghcr.io.service` prints `active`, and
    `zfs get -H -o value refreservation ws/registry/mirrors` prints the size of `WS_REGISTRY`'s
    `mirror`. A guest made before the mirrors gets their devices at the host's next setup:
    `incus config device show NAME` lists `registry-mirror-1`. A pull of a ghcr.io or an
    mcr.microsoft.com image in a guest raises that mirror's hits at `/debug/vars` on its debug port
    (14501 to 14503). A push to the mirror fails with a 4xx of its own, and a pull passes where the
    mirror is down. CI's `host` job settles it for `ci`, on the images that the script names, which
    no run has pulled yet ([host-registry.md](../../.github/workflows/host-registry.md)).
84. A fork in the host's tables: a fork of the guest of `WS_PRIVATE_NETWORK` is in
    `nft list set ip ws_guest_out vpn4` while it runs, and reaches a floor through `ikeward0`. A
    fork that ran comes back at a host's reboot, and the start that Incus made runs its hooks. `owned4`
    and the service's file hold it, and it reaches the bridge's resolver
    ([The host's tables](../roles/fork/README.md#the-hosts-tables)).
85. A fork's disk after a host's reboot: Incus starts a guest that holds a fork before the
    service mounts the fork's root. Once `ws-forks.service` runs, the guest shows that root at
    `/forks/NAME`. `findmnt /var/lib/ws/forks/NAME` shows the mount, read-only, and a `git fetch` in
    the guest from `/forks/NAME/root` passes
    ([A fork's disk in its ancestors](../roles/fork/README.md#a-forks-disk-in-its-ancestors)).
