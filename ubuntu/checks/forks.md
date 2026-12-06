# The forks' checks

[The real machine's checks](README.md) end at 18. Checks 19 to 27 try [the forks](../roles/fork/README.md),
[the registry mirrors](../roles/registry/README.md) and the sessions of Rex that run in a fork. CI's
`host` job runs one guest, `ci`, on a runner with a loop-device pool, no GPU, no VPN and no Mac. So
what only a real host shows stays unproved there, and these checks prove it. A failure reopens the
issue of its part. The scripts print and exit as the page's scripts do, and each removes the forks that
it made, whose labels start with `ws-check-`.

## What they need

- The host and two guests, set up as the page says, with `ws-forks.service` active. One guest holds
  `WS_PRIVATE_NETWORK`, the VPN's. One holds the GPU, as check 2 needs.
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
- It checks: the service's `running` forks of NAME start together, each by `fork --name` with a
  `docker run -d` in it. Each is `running` in the host's list, holds its own name in `/etc/ws/fork`,
  has an inactive `rex.socket` and runs its container. A tenth of the host's memory stays available.
  The line gives each fork's memory and root's `used`, and the pool's space. Then one more fork
  exits 75. After a stop, one more passes. At `total`, a create removes the oldest clean fork, the one
  that the forks' births and names put first, and no other. A fork of a fork passes, and one below
  `depth` exits 77. The script stops the forks that it made and removes them.
- Passes: every line is `ok`. The `info` lines say what sixteen forks cost in memory and in the pool.
- Unproved here: sixteen starts at once, the memory they take, and the order in which the caps refuse.

**21. A fork uses the GPU beside its parent.**

- Where: the host, `forks.sh 21 guest=NAME`, NAME the guest that holds the GPU.
- It checks: a fork of NAME holds the `gpu` device. Then `guests.sh 2` runs libcuda's init in NAME and
  in the fork at once.
- Passes: every line is `ok`.
- Unproved here: that a fork shares the GPU as its parent does, which CI has none to try.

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
