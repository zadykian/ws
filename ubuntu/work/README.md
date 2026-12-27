# work

The package tells whether a machine runs work that an upgrade, a reboot or a new `ws` would cut,
and names each piece.

## Use

Run `ws ubuntu host work` on a host, or `ws ubuntu guest work` in a guest or a fork. It prints a
line for each piece and exits 1, or prints `no work runs` and exits 0. The host names its own work
and that of each guest and fork that runs. A guest names its own alone.

```text
main: claude, pid 41822, in a Rex pane
main-3: make, pid 52710, in a command of fork exec
main: a sem run that holds build
```

The pid is the one that `ps` shows where the command ran, so a guest's work on the host shows in
the host's `ps`. A line holds a program's name and never its arguments, which may hold a secret.

## What counts

- A claude process, wherever it runs, working or waiting for input.
- Anything that a login session or a Rex pane runs besides its shell. No list names the work, so a
  forgotten `tail -f` counts, and so does a build daemon that a session left behind.
- A command of `fork exec` or `fork run`, its shell and what it detached too, a `sem run` that holds
  its slot or waits, and a review round.

A probe that cannot read `/proc`, or gets no answer from the fork service, counts as work and says
why.

## What does not

- A shell at its prompt.
- sshd's own processes: a login that jumps through the host leaves nothing else there, and a
  connection that ssh keeps open leaves nothing else anywhere.
- Rex's server and client and Zed's server, with what they run outside a terminal, as language
  servers. A Mac asleep holds them open, so what a pane or a terminal runs decides. Zed's terminals
  are [ssh logins of their own](../roles/zed/README.md#secrets-in-sshs-arguments).
- The `nc 127.0.0.1 22` by which ssh reaches a fork
  ([the ProxyCommand](../roles/fork/README.md#reaching-a-fork-by-ssh)). The fork's own login session shows its work.
- The command itself, what started it and the rest of its pipeline. So a claude that runs it does
  not find itself, but finds what else it started, as an MCP server or a build.
- Commits and changed files in a fork, which its [guard](../roles/fork/README.md#the-guard) finds.
  `no work runs` is no leave to remove a fork.

## A new ws

A command that brings a new `ws` refuses before it writes anything while work runs, and names the
work. It refuses where the probe fails too, and names the fault. `--cut-work` goes ahead.

- `ws update` asks on Ubuntu where it would replace the file, but not before the machine's first
  setup. The Mac's asks nothing.
- `ws ubuntu host setup` asks where the fork service, the tree or a guest that runs is of another
  `ws`. A tree changed by hand counts as another's, as the setup replaces it whole and its units
  with it. It counts the host's work and that of each guest and fork.
- `ws ubuntu host guests setup NAME` asks where the guest holds another `ws` than the host. It counts
  that guest's work alone, and none of its forks'.

These ask nothing:

- A setup that brings no new `ws`, and a host's first.
- `install.sh`. A setup refused after it leaves the new file in place. So does one refused at the end
  of `ws update`, where work began during the download.
- The secrets' hourly run, which restarts the services on such a file where a secret has moved.

## Limits

- A guest's processes are told by their cgroup, `lxc.payload.NAME`, in the host's `/proc`. Where a
  cgroup of that name is left over, LXC adds a number: work of `main` may show as `main-1`, which
  may be a fork's name. Under any other name, the work counts as the host's own.
- Where what started `ws` leads the pipeline's group, as a script or `timeout` does, `ws ... | tee`
  finds its `tee`.
- A loop of a shell's builtins alone, typed at a prompt, looks like the prompt.

## See also

- [fork](../roles/fork/README.md): the service whose commands and rounds count.
- [rex](../roles/rex/README.md) and [zed](../roles/zed/README.md): the servers that a Mac holds
  open.
- [base](../roles/base/README.md#unattended-upgrades): the night's upgrade and reboot, which wait for
  the probe.
