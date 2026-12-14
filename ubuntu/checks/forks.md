# The forks' checks

These checks try [the forks](../roles/fork/README.md), [the registry mirrors](../roles/registry/README.md)
and the sessions of Rex that run in a fork, on a real host. CI's `host` job runs one guest, with no
GPU, VPN or Mac, and never reboots. They follow [the real machine's checks](README.md), which end
at 18, and a failure reopens the issue of its part.

## Use

1. Set the host and two guests up, as [the real machine's checks](README.md) say, with
   `ws-forks.service` active. One guest holds `WS_IKEWARD_VIA_HOST`, and one the GPU.
1. Sign Rex's app on the Mac in to a guest, for the keys that stay by hand.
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
- Its `info` lines say what sixteen forks cost in memory and in the pool.

**20. A fork of each guest reaches the VPN and its names, and a stopped fork's address reaches
nothing.**

- Run `reach.sh 20 VPN_TCP=ADDRESS:PORT VPN_NAME=NAME`, both as check 16 takes them. It forks the
  first two guests of the host's list.

**21. A fork uses the GPU beside its parent.**

- Run `forks.sh 21 guest=NAME`, NAME the guest that holds the GPU.

**22. From the Mac, ssh, `ssh -L` and Zed reach a fork.**

- On the Mac, run `mac.sh 22 GUEST FORK`. FORK is a running fork of GUEST, as
  `ws ubuntu guest fork list` names it there.
- Open a project in FORK from Zed, by a `Host` block with the `ProxyCommand` of
  [the fork's page](../roles/fork/README.md#reaching-a-fork-by-ssh).
- Press `ctrl+cmd+n` in Rex's app on a session of GUEST. Record: whether the key made a forked
  session on GUEST's Rex.

**23. After a host's reboot the running forks return, and their disks and sets hold them.**

- Run `forks-life.sh 23 prepare guest=NAME`, reboot within the idle, then run
  `forks-life.sh 23 verify`. NAME has run claude in `/root` once, so that claude trusts it.
- In NAME, a `git fetch` from `/forks/FORK/root` passes.
- Rex's app shows the panes of NAME's forked sessions back as shells, and then the conversations.
  Record: how many panes came back, and how many sessions resumed.
- Run `forks-life.sh 23 clean`.

**24. A host's ws update reaches the running forks at once, and a stopped one at its start.**

- Run `forks-life.sh 24 prepare guest=NAME`, then `ws update` and `ws ubuntu host setup`, then
  `forks-life.sh 24 verify`. Run `forks-life.sh 24 clean` after.
- Hold `ws ubuntu guest sem run NAME -- sleep 600` in NAME across the update: it warns once.

**25. The mirrors count their hits, and a pull passes with one stopped.**

- After a day of use, run `mirrors.sh 25 guest=NAME`.
- For the wipe under a build, set `WS_REGISTRY`'s `cache` to `2GiB` and run
  `ws ubuntu host setup`. In a guest, run `docker buildx build` of an image over 2 GiB, with
  `--cache-to type=registry,ref=127.0.0.1:14400/ws-check-25,mode=max`. Past 80%, run
  `ws ubuntu host registry wipe` while the build pushes. Record: whether the build ended, and
  whether the next build passes. Put `cache` back.

**26. A full pool fails a fork's write, and a guest's write passes.**

- On the cloud VM of check 13, run `forks.sh 26 guest=NAME [count=N]`, where `count` is 4 unless
  given. The writes take minutes on a small pool.
- A line of `Disk quota exceeded` means a fork's own quota filled first: raise `count`.

**27. The idle stop of a forked Rex session keeps its fork, and a key enters its pane again.**

- Set `idle: 5m` in `WS_FORKS`, and run `ws ubuntu host forks reload`.
- In Rex's app on NAME, press `ctrl+cmd+n`, and ask claude to commit a file in the directory's
  repository. The guard keeps a fork that holds work, and the pane's line removes one that holds
  none.
- On the host, run `forks-life.sh 27 run guest=NAME label=LABEL`, LABEL the pane's label less
  `fork:`.
- Open the app: the pane shows the resumed conversation. Record: whether it holds the question.
- In a pane of NAME and in the fork's pane, the prompt is starship's, with no box for a glyph. It
  names NAME, or the fork, and `false` shows `1` before the next `❯`.
- In a pane of NAME and in the fork's, `ctrl+t` pastes a file's path from fzf's list, and `alt+c`
  enters a directory from it. `vim **` then `tab` completes a path from fzf's list. `z` and a part
  of a directory's name, entered before, enters it.
- In the fork's pane, run `echo kept-27` and `echo ghp_27`. In NAME's pane, `ctrl+r` and `27` list
  `echo kept-27` alone, and typing `echo g` suggests no `echo ghp_27`. `up` walks NAME's own
  history.
- Start a session in a directory that claude has not trusted, accept its trust, and read the
  fork's `/var/lib/ws/claude-sessions`. Record: whether a record names the fork.
- Ask claude there for a builder by the fork skill, by `bash -lc`, with
  `-p --permission-mode auto` and the brief on stdin. A day after the parent's login, the fork asks
  for no login.

## Limits

- Check 26 runs on a cloud VM alone: its writes fill the pool, which on the real host would take
  hours and fail every fork's write meanwhile.
- Each script removes the forks that it made, whose labels start with `ws-check-`. Check 19
  removes those that a run of its own left.
