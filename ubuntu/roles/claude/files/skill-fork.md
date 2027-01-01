---
# Written by github.com/zadykian/ws, whose next run replaces any change made here.
name: fork
description: Run a command that may break this machine, or a builder that needs its own ports or Docker, in a fork of this machine, a copy-on-write clone with its own Docker, ports and address. Use before a command that could wreck this session's state, or before work that collides with this machine's ports or containers. Not for work that edits files alone.
---

# Fork

A fork is a clone of this machine, made as you ask, with its dirty trees. It has its own Docker,
ports and address. It has the same trust as this machine: it reaches what this machine reaches,
and it signs and pushes by the same key. A fork walls off collisions and is no sandbox.

`fork` runs a command in a fork of this machine, started in the current directory. Its output and
exit code come back as `fork`'s own. The command runs as root with the system's `PATH`, so wrap a
tool of the login shell, as `claude` is, in `zsh -lc '...'`.

## A command that may break the machine

```sh
fork --rm -- CMD
```

The fork goes as CMD ends, with whatever it holds and no question. Take out what you want first:
what comes back is CMD's output and exit code alone.

## A builder that needs its own ports or Docker

Write the brief to a file: the goal, the files, the branch to push and the report to print. The
child sees nothing of this session. Then run it, with the brief as its input:

```sh
fork --label N -- zsh -lc 'claude -p --permission-mode auto' < BRIEF
```

Run it in the background, as a call that waits is bounded and `fork` ends its command where its
client closes. The child works in its own fork, pushes its branch and prints a report. Its
transcript joins this machine's store. Fetch the branch from the remote, or by
`git fetch /forks/NAME/DIR BRANCH`: NAME is the fork's name in the list, and DIR what
`git rev-parse --path-format=absolute --git-common-dir` prints in the repository here. A
worktree's path there reads this machine's repository, as its `.git` names an absolute path. Run no
other git command in a repository there: it runs that repository's config as root, which the child
may have planted. Diff in a repository of your own.

- `--label N` finds the fork again: the same command runs there, with its Docker and builds kept.
- `ws ubuntu guest fork list` shows the forks. `ws ubuntu guest fork exec N -- CMD` runs CMD in one,
  in root's home. `fork --label N -- CMD` runs it in the current directory.
- `ws ubuntu guest fork remove N` removes a fork. It refuses one that runs a command, with exit 4,
  and one that holds work no remote has, with exit 3. `--force` takes either, with its work.
- A heavy suite, which many forks run at once, takes a host-wide slot:
  `ws ubuntu guest sem run NAME -- CMD`, NAME one that `ws ubuntu guest sem list` shows.

## When not

Not for work that edits files alone. In a fork, this session's fork walls it already. On a listed
guest, the edits land on the guest's own tree, as this session's do. Not a fork for a workflow or a
subagent: they run whole where this session runs. No hook starts a fork, so you decide.

## The caps

The host bounds the forks, as `WS_FORKS` says, and `fork` prints the cap it hit and exits:

- `depth` is how many levels of forks may stand below a guest, 3 by default. A fork at the last
  level cannot fork, and `fork` exits 77 and names `WS_FORKS depth`.
- `running` and `total` bound the forks that run and that exist. `fork` exits 75 and names
  `WS_FORKS running` or `total`. Stop or remove a fork of yours that you no longer need, then run
  it again. Never retry in a loop.
- A 75 whose message says `try again` met the forks as they changed: run it once more.
