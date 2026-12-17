# The forks' checks

These checks try [the forks](../roles/fork/README.md), [the registry mirrors](../roles/registry/README.md)
and the sessions of Rex that run in a fork, on a real host. No case of CI's `host` job tries them
yet. They follow [the real machine's checks](README.md), and a failure reopens the issue of its
part.

## Use

1. Set the host and two guests up, as [the real machine's checks](README.md) say, with
   `ws-forks.service` active.
1. For checks 19 and 27, set their trial values in `/etc/ws/values.yml`, and run
   `ws ubuntu host forks reload` after each change. Put the values back after.
1. Run each check's script where the check says, as root on the host unless it says otherwise.
   A check passes where every line its script prints is `ok`.
1. Take the steps by hand that a check lists, and note in the issue what a `Record:` asks.

Check 19's values allow sixteen running forks, and keep the default idle of 60 minutes, so that
the sweep stops no fork during the check:

```yaml
WS_FORKS: {running: 16, total: 17, depth: 2}
```

## The checks

**19. Sixteen forks run at once, each with a container up, and the caps refuse the next.**

- Run `forks.sh 19 guest=NAME`, with check 19's values. NAME is a guest sized as the home
  server's. No fork may run on the host as it starts, as its bounds count every guest's forks.

**20. A fork of each guest holds the egress ACL, and the host stops a fork.**

- Run `reach.sh 20`. It forks the first two guests of the host's list.

**22. From the Mac, ssh and `ssh -L` reach a fork.**

- On the Mac, run `mac.sh 22 GUEST FORK`. FORK is a running fork of GUEST, as
  `ws ubuntu guest fork list` names it there.

**24. A host's ws update reaches the running forks at once, and a stopped one at its start.**

- Run `forks-life.sh 24 prepare guest=NAME`, then `ws update` and `ws ubuntu host setup`, then
  `forks-life.sh 24 verify`. Run `forks-life.sh 24 clean` after.
- Hold `ws ubuntu guest sem run NAME -- sleep 600` in NAME across the update: it warns once.

**25. A wipe of the build cache under a build leaves the next build whole.**

- Set `WS_REGISTRY`'s `cache` to `2GiB` and run `ws ubuntu host setup`. In a guest, run
  `docker buildx build` of an image over 2 GiB, with
  `--cache-to type=registry,ref=127.0.0.1:14400/ws-check-25,mode=max`. Past 80%, run
  `ws ubuntu host registry wipe` while the build pushes. Record: whether the build ended, and
  whether the next build passes. Put `cache` back.

**26. A full pool fails a fork's write, and a guest's write passes.**

- On the cloud VM of check 13, run `forks.sh 26 guest=NAME [count=N]`, where `count` is 4 unless
  given. The writes take minutes on a small pool.
- A line of `Disk quota exceeded` means a fork's own quota filled first: raise `count`.

**27. The idle stop of a forked Rex session keeps its fork, and a key enters its pane again.**

- Set `idle: 5m` in `WS_FORKS`, and run `ws ubuntu host forks reload`.
- In NAME, run `rex do ws_forked_claude`, and commit a file in the fork's directory's repository.
  The guard keeps a fork that holds work, and the pane's line removes one that holds none.
- On the host, run `forks-life.sh 27 run guest=NAME label=LABEL`, LABEL the pane's label less
  `fork:`.

## Limits

- Check 26 runs on a cloud VM alone: its writes fill the pool, which on the real host would take
  hours and fail every fork's write meanwhile.
- Each script removes the forks that it made, whose labels start with `ws-check-`. Check 19
  removes those that a run of its own left.
