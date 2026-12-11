# The forks' checks

[The real machine's checks](README.md) end at 18. Checks 19 to 27 try [the forks](../roles/fork/README.md),
[the registry mirrors](../roles/registry/README.md) and the sessions of Rex that run in a fork. CI's
`host` job runs one guest, `ci`, on a runner with a loop-device pool, no GPU, no VPN and no Mac. So
what only a real host shows stays unproved there, and these checks prove it. A failure reopens the
issue of its part. The scripts print and exit as the page's scripts do, and each removes the forks that
it made, whose labels start with `ws-check-`.

## What they need

- The host and two guests, set up as the page says, with `ws-forks.service` active. One guest holds
  `WS_IKEWARD_VIA_HOST`, the VPN's. One holds the GPU, as check 2 needs.
- No fork on the host as check 19 starts, as its bounds count every guest's forks. It removes
  those that a run of its own left.
- Rex's app on the Mac, signed in to a guest, for the keys that stay by hand.
- Check 26 runs on the cloud VM of check 13. Its writes fill the pool. The real host's pool would
  take hours to fill, and every write of a fork would fail meanwhile.

## The values

Checks 19 and 27 take trial values, which a person sets by hand in `/etc/ws/values.yml`, and puts back
after. Run `ws ubuntu host forks reload` after each change, which reads them again.

```yaml
WS_FORKS: {running: 16, total: 17, depth: 2}
```

That is check 19's. A fork with only a container in it runs no command, so its idle starts as it
does. The default idle of 60 minutes keeps the sweep from stopping or removing a fork meanwhile.
With the defaults, 19 would make 32 forks. Check 27 sets `idle: 5m` instead, and says so.

## The checks

**19. Sixteen forks run at once, each with a container up, and the caps refuse the next.**

- Where: the host, `forks.sh 19 guest=NAME`, with the trial values. NAME is a guest sized as the home
  server's.
- It checks: the service's `running` forks of NAME start together, each by `fork --label` with a
  `docker run -d` in it. Each is `running` in the host's list, holds its own name in `/etc/ws/fork`,
  has an inactive `rex.socket` and runs its container. A tenth of the host's memory stays available.
  The line gives each fork's memory and root's `used`, and the pool's space. Then one more fork
  exits 75. After a stop, one more passes. At `total`, a create removes the oldest clean fork, the one
  that the forks' births and names put first, and no other. A fork of a fork passes, and one below
  `depth` exits 77. The script stops the forks that it made and removes them.
- Passes: every line is `ok`. The `info` lines say what sixteen forks cost in memory and in the pool.
- Unproved here: sixteen starts at once, the memory they take, and the order in which the caps refuse.

**20. A fork of the VPN's guest reaches the VPN, and a fork of another guest does not.**

- Where: the host, `reach.sh 20 VPN_TCP=ADDRESS:PORT`, ADDRESS:PORT as check 16 takes it.
- It checks: a fork of the VPN's guest and a fork of another guest run. The first holds
  `ws-egress-vpn,ws-ingress` on its NIC, is in `nft list set ip ws_guest_out vpn4`, is routed out
  `ikeward0` and reaches ADDRESS:PORT. The second holds `ws-egress,ws-ingress` and reaches none. Then
  the first stops: `vpn4` lacks its address. The second takes that address, with `ip addr add`, and
  still reaches nothing, by `nc -s`.
- Passes: every line is `ok`.
- Unproved here: that a fork's start takes its root guest's ACLs, and that its address leaves `vpn4`
  at its stop. CI has no VPN, so its `host` job cannot try the first.

**21. A fork uses the GPU beside its parent.**

- Where: the host, `forks.sh 21 guest=NAME`, NAME the guest that holds the GPU.
- It checks: a fork of NAME holds the `gpu` device. Then `guests.sh 2` runs libcuda's init in NAME and
  in the fork at once.
- Passes: every line is `ok`.
- Unproved here: that a fork shares the GPU as its parent does, which CI has none to try.

**22. From the Mac, ssh, `ssh -L` and Zed reach a fork.**

- Where: the Mac, `mac.sh 22 GUEST FORK`. FORK is a running fork of GUEST, as `ws ubuntu guest fork
  list` names it there.
- It checks: `ssh` by the `ProxyCommand` of [the fork's page](../roles/fork/README.md#reaching-a-fork-by-ssh)
  prints FORK's host name, as its host keys are new, and `ssh -L` opens a local port to the fork's
  sshd.
- Passes: every line is `ok`. By hand, Zed opens a project in FORK by a `Host` block with that
  `ProxyCommand`. Then press `ctrl+cmd+n` in Rex's app on a session of GUEST.
  Record: whether the key made a forked session on GUEST's Rex.
- Unproved here: Zed through the `ProxyCommand`, and the app's key against a guest's session.

**23. After a host's reboot the running forks return, and their disks and sets hold them.**

- Where: the host, `forks-life.sh 23 prepare guest=NAME`, then a reboot, then
  `forks-life.sh 23 verify`. Reboot within the idle, with the defaults of `WS_FORKS`. NAME has run
  claude in `/root` once, so that claude trusts it and its hook writes the record.
- It checks: the prepare makes a running fork and a stopped one, two forked sessions of NAME's Rex
  by `rex do ws_forked_claude`, and a fork of the running fork. After the reboot, the running ones
  come back running and the stopped one stays stopped. Each holds its mark and its file, and
  `owned4` holds the address of each, `vpn4` too where NAME is the VPN's. NAME shows each root at
  `/forks/NAME`, and the host shows no mount at the directory. Rex's socket in a fork is inactive.
  `rex actions` lists both actions and `rex ls` both sessions. One `rex do ws_reenter_forks` enters
  both panes, the claude of each fork runs with `--resume` and the id of its record, and a second
  press enters none. `forks-life.sh 23 clean` kills the sessions and removes the forks.
- Passes: every line is `ok`. By hand, Rex's app shows the panes of NAME's forked sessions back as
  shells, and then the conversations. Record: how many panes came back, and how many sessions
  resumed.
- Unproved here: the whole check. The runner's CI never reboots.

**24. A host's ws update reaches the running forks at once, and a stopped one at its start.**

- Where: the host, `forks-life.sh 24 prepare guest=NAME`. Then `ws update` and
  `ws ubuntu host setup`. Then `forks-life.sh 24 verify`. Run `forks-life.sh 24 clean` after.
- It checks: the prepare makes a running fork and a stopped one, both with the host's `ws`, and saves
  the SHA-256 of it and the service's invocation. After the update, the host's differs from the
  saved one, `ws-forks.service` started since, the running fork holds the host's, and the stopped
  one stays stopped. Once the host starts it, it holds the host's too.
- Passes: every line is `ok`. By hand, hold `ws ubuntu guest sem run NAME -- sleep 600` in NAME
  across the update: it warns once (#1947).
- Unproved here: that the push reaches a fork on a real update, which CI's `host` job tries by a
  built `ws` alone.

**25. The mirrors count their hits, and a pull passes with one stopped.**

- Where: the host, `mirrors.sh 25 guest=NAME`, after a day of use.
- It checks: each mirror of `/etc/ws/registry`, but the build cache, gives its hits at its debug
  port, and one of them is above 0. Then the docker.io mirror stops, NAME pulls an image that it
  lacks and removes it, and the mirror starts again and runs.
- Passes: every line is `ok`. By hand, the wipe under a build: set `WS_REGISTRY`'s `cache` to
  `2GiB` and run `ws ubuntu host setup`. In a guest, run `docker buildx build` of an image over
  2 GiB, with `--cache-to type=registry,ref=127.0.0.1:14400/ws-check-25,mode=max`. Past 80% run
  `ws ubuntu host registry wipe` while the build pushes. Record: whether the build ended, and
  whether the next build passes. Put `cache` back.
- Unproved here: what a day of real pulls count, the fallback with a mirror down, and a wipe under a
  build.

**26. A full pool fails a fork's write, and a guest's write passes.**

- Where: the cloud VM, `forks.sh 26 guest=NAME [count=N]`. Each of the `count` forks, 4 by default,
  writes 1 GiB files from `/dev/urandom` until a write fails.
- It checks: each failure says `No space left on device`. A fork's own quota says `Disk quota
  exceeded`, which fails the check: raise `count` so that the forks fill the pool. Meanwhile NAME
  writes 1 GiB, which its reservation holds for it. Once the forks are removed, the pool's free space
  returns to its earlier count, less 2 GiB.
- Passes: every line is `ok`. The writes take minutes on a small pool.
- Unproved here: that the pool's refusal reaches a fork as `No space left on device`, and that a
  guest's reservation holds.

**27. The idle stop of a forked Rex session keeps its fork, and a key enters its pane again.**

- Where: the Mac, then the host. Set `idle: 5m` in `WS_FORKS` of the values, run
  `ws ubuntu host forks reload`, and put it back after. In Rex's app on NAME, press `ctrl+cmd+n`
  and ask claude to commit a file in the directory's repository. The guard keeps a fork that holds
  work, and the pane's line removes one that holds none. Then run
  `forks-life.sh 27 run guest=NAME label=LABEL` on the host. LABEL is the pane's label less `fork:`.
- It checks: a claude runs in the fork and its record names the fork. The script ends that claude
  by SIGTERM, and the fork still runs 20 seconds later. The idle sweep stops it. `rex do
  ws_reenter_forks` in NAME enters LABEL's pane, the host lists the fork running, and a claude
  runs in it with `--resume` and the id of the record.
- Passes: every line is `ok`. By hand, open the app: the pane shows the resumed conversation.
  Record: whether it holds the question. Start a session in a new directory that claude has not
  trusted, accept its trust, and read the fork's `/var/lib/ws/claude-sessions`. Record: whether a
  record names the fork, as claude may hold the hook back until then (#2006). Ask claude there for
  a builder by the fork skill, by `bash -lc`, with `-p --permission-mode auto` and the brief on
  stdin (#1988). A day after the parent's login, the fork asks for none (#1986).
- Unproved here: a real session of Rex's app, which CI has none of, and that SIGTERM ends claude.
