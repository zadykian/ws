# The fork cases

[fork/checks.sh](../fork/checks.sh) runs the host job's cases of the fork service
([fork](../../ubuntu/roles/fork/README.md)), `NN-*.sh` beside it, as root on the host after
[host-checks.sh](../host-checks.sh)'s last case. Each takes the host as the one before left it, so
the first that fails stops the rest, and prints the service's journal since it began.
[lib.sh](../fork/lib.sh) bounds each call by 60 seconds, and
one that starts a fork by 15 minutes, as its boot waits for cloud-init. The
runner's values hold `WS_FORKS` with `running: 4`, `total: 16` and `depth: 2`, so that a default
cannot pass for a value that was read, and `WS_FORKS_SEMAPHORES` with `ci1`, a slot of 1.

## 10-list.sh

- `ws-forks.service` is active, and the plan of setup exits 0 beside it.
- `ws ubuntu host forks reload` prints the bounds of the file: running 4, total 16, depth 2.
- `ci`'s device `fork` connects to `unix:/run/ws/guests/ci/fork.sock`, as `ci`'s id, and makes its
  socket root's in the guest, at `0600`.
- `/run/ws/guests/ci/fork.sock` is root's at `0666`, and the directory stays `0710` with that id as
  its group.
- `ws ubuntu guest fork list`, run in `ci`, exits 0 and prints no fork, and so does the host's
  `forks list`.
- A frame that `ci`'s python3 sends with a length of `0x7fffffff` gets its connection closed, within
  5 seconds, well before the 10 that the service gives an idle one. The image has python3 for
  cloud-init.
- The service restarts, `systemctl restart` waits for its ready signal, and `ci` lists again.

The device `fork` is in `ci`'s first launch, so these cases do not prove that Incus adds it to a
running guest at a host's setup. [The real machine's checks](../../ubuntu/checks/README.md) list that.

## 20-create.sh

`ci` runs `fork --label c1 -- true`, and a trap removes the fork by `fork remove`, or by Incus.

- The fork is `ci-N`, its parent `ci`, its label `c1`, its id above `ci`'s. The label again makes
  none.
- Its device `fork` connects to its own directory as its id, and its `ssh-agent` to `ci`'s as
  `ci`'s id. Its directory is `0710`, root's, with its id as the group.
- ZFS gives its root `ci`'s refquota, 24 GiB, and its Docker volume 8 GiB, each with no
  refreservation. Its profile is `ws-fork` alone, and `boot.autostart` is unset.
- In the fork, `hostname` is its name, `/etc/machine-id` is not `ci`'s, `git commit -S` signs by
  `ci`'s agent, and Docker holds no image while `ci`'s holds one.

## 30-exec.sh

`ci` runs `fork --label e1`, then `fork exec` on that fork. A trap removes it.

- `pwd` prints the directory of `--dir`, and `ci` lists the label.
- With no terminal, the fork's stdin is none, and stdout and stderr stay apart. On one, `tty`
  prints a pseudo-terminal's.
- 1 MiB of random bytes passes `cat` whole, and `exit 7` exits 7.
- A stopped fork starts at `fork exec`.
- A command that leaves a detached process returns within 10 seconds, and its scope `ws-run-*`
  stays active.
- `nc` in the fork reads `SSH-` from its sshd, the path of a ProxyCommand.
- `fork --rm -- true` leaves no fork.

## 40-tables.sh

`ci` runs `fork --label t1 -- true`, and a trap removes the fork.

- The fork's port is `ws-fN`. `owned4` and `/run/ws/forks/sets/forks.nft` hold its address and
  port, the file at `0600` and root's. `vpn4` does not hold it, as `ci` takes no VPN.
- The fork reaches the bridge's resolver on TCP 53 from its address, as the ACL drops a ping of the
  host. A connection from a second address on its `eth0` gets no answer.
- `systemctl reload incus-sources` keeps its element, and the fork reaches the resolver after it.
- Its NIC takes another ACL as it runs, and the service's reload gives it `ci`'s again.
- The plan of setup exits 0 while it runs. `incus stop` takes its element out of `owned4` and the
  file, by the event that the service reads, whose hooks unset the fork's address. The plan exits
  0 after the stop and after its removal.

A stop by the service, `fork stop` of #1943, is the Go tests'. The VPN's set waits for a runner
with a VPN, and a start that Incus makes alone for a host's reboot.
[The real machine's checks](../../ubuntu/checks/README.md) list both.

## 50-mounts.sh

`ci` runs `fork --label m1`, whose command commits on a branch `m1` in a new repository, and `m1`
makes a fork of its own (#1941). A trap removes the forks.

- The host keeps `m1`'s directory, `/var/lib/ws/forks/NAME`, and no mount there. In `ci`,
  `/forks/NAME/root` is root's, and a write under `/forks/NAME` fails.
- `ci` fetches the branch from `/forks/NAME/root/m1` while `m1` runs, after `fork stop` (#1943), and
  after `systemctl restart ws-forks`.
- `m1`, started again by `fork --label m1`, sees its fork's root again, and the host keeps no mount
  of it.
- `ci` and `m1` both see `m1`'s fork. That fork sees no fork's root, and nor does a second fork of
  `ci`.
- `fork remove --tree --force` (#1944) takes both forks, `ci`'s devices of them, their mounts and
  directories, and the plan of setup exits 0 after it.

A start of a guest while the service is down, as at a host's reboot, waits for a reboot. [The
real machine's checks](../../ubuntu/checks/README.md) list it.

## 60-volume.sh

`ci` runs `fork --label v1`, whose command writes a file under `/root/.claude/projects`. A trap
removes the snapshot, the fork and the file.

- `ci`'s device `claude` is the volume `ci-claude` at `/var/lib/ws/claude`. The volume is
  `security.shifted`, and a snapshot of `ci`, which the case deletes, leaves it no snapshot, by
  Incus and by ZFS. In `ci`, `~/.claude/projects` and `~/.claude/.credentials.json` are links into
  it.
- The fork's device `claude` names `ci-claude`, and `ci` reads the file as root's, uid 0.
- The service's removal of the fork, which must succeed and leave no instance, leaves the volume
  and the file.

## 70-remove.sh

`ci` holds `/root/g`, a repository with a commit and a dirty file, and makes forks for it by
`fork --label`. Each runs `fork remove`, and a trap removes what stays.

- A fork with its parent's dirt and commit alone goes, and `ci` lists it no more.
- A fork that changed a file, and one that made a commit, stay with exit 3, and the refusal names
  `/root/g` and the commits. `--force` removes each.
- A fork with a fork of its own stays with exit 3, and the refusal names its fork. `--tree`
  removes both, its fork first.

Unproved until the job runs: that a clone keeps each file's ctime and the parent's reflog, and that
no first boot touches a repository. So are `stat --printf` in the guests' image, and git's exit 128
through `incus exec`. The prune's removal is [80-idle.sh](#80-idlesh)'s.

## 80-idle.sh

`ci` holds `/root/guard`, a repository with a tracked file. The case sets `WS_FORKS` idle and keep
to a minute, makes three forks for it by `fork --label`, and waits on each change for 3 minutes at
most. A trap removes the forks and puts the values back.

- `i1`, clean, goes within 3 minutes. `i2`, whose command changed the tracked file, stops, and
  `fork remove` refuses it with exit 3. `i3`, which left a detached process, runs 2.5 minutes on.
- Another file in place of `i3`'s `ws`, then a reload, gives it the host's again, and so does
  `fork start` for the stopped `i2`. `fork stop` stops `i2`.
- Off a terminal `fork stop` refuses `i3` with exit 4 and names `--force`, which stops it.
- A minute past `i3`'s stop, `prune` removes it and keeps `i2`.
- With the values back, a new clean fork i4 runs beside stopped i2. The plan exits 0 and warns of
  no fork, and `guests list` names neither, as each fork's profile is `ws-fork` alone.

Unproved until the job runs: `incus file push` into a stopped fork, and the list of `systemctl` in
the guests' image. So are a move over a `ws` that runs, and that the waits fit the job's 60 minutes.

## 90-sem.sh

`ci` makes its fork, `fork --label s1`, then holds `ci1` by `sem run`, and the fork asks for it too.
The fork boots first, as a boot that outlasted the holder would free `ci1` too soon. A trap kills
what the case started and removes the fork.

- `ci` lists `ci1` with a count of 1 and no holder. `sem run nosuch` exits 70, and its command does
  not run.
- A holder in `ci` runs its command within 30 seconds. Within 30 seconds more, `ci`'s list names
  `ci` holding and the fork waiting, by its `sem run` from the host by `incus exec`, and the fork's
  command has not run.
- The holder's `ws` is killed: within 30 seconds the fork's command runs, and its `sem run` exits
  0. `ci1` then has no holder.

Unproved until the job runs: that a client killed in `ci` closes the host's end of Incus's proxy
at once, so that its slot frees within 30 seconds. No case proves on a real guest that a restart
of the service drops every lease and `sem run` warns, nor that standard input reaches CMD by a pipe.

## 91-mark.sh

`ci` makes `m1` by `fork --label`, and `m1` makes `m2`. A trap removes `m1` with its fork.

- `m1` and `m2` each hold `/etc/ws/fork` with their own name, `444 root root`. `ci` holds none.
- In `m1`, once root's manager has started its units, `rex.socket` is inactive by its condition,
  with `ConditionResult` `no`, a `ConditionTimestampMonotonic` above 0, which shows that systemd
  checked it, `is-enabled` `enabled` and `ws-fork.conf` among `DropInPaths`. A start of
  `rex.service` exits 0, and the unit stays inactive by its checked condition, drop-in read.
  `rex server status` exits 1, and no server socket is there.
- In `m1`, `REX_AUTOSTART=0 rex ls` exits 4 and its error names the variable, and `rex server
  status` still exits 1.
- In `ci`, both drop-ins stay after a second `rex server install`, and `rex.socket` is active.
  `REX_AUTOSTART=0 rex ls` exits 0, so a server that the client did not start answers, and
  `rex.service` is active. The host's plan exits 0.

Unproved until the job runs: `incus file push` into a stopped fork over a clone's mark. So is
root's manager in a fork, which read the drop-ins in Rex's trial in a container.

## 92-claude-session.sh

`ci` holds a stand-in `claude` and `/root/p92`. The stand-in, `stand_in` of `lib.sh`, prints its
host, directory, `REX_AUTOSTART`, arguments and id, opens `~/.claude/projects/-root-p92/ID.jsonl`
and runs the hook's command with the hook's input, as claude does. A trap drops the fork `c92` and
what `ci` holds.

- `ci`'s `settings.json` holds the record hook and Rex's.
- `fork --label c92 -- ws ubuntu guest claude session`, from `/root/p92`, runs the stand-in plain
  in that directory with `REX_AUTOSTART=0`. The fork's record holds the id, the directory and the
  fork's name, and `ci` holds no `claude-sessions`.
- The second run in the fork is `--resume ID`, and the record keeps the id.
- Once `ci` removes the transcript from the shared volume, the third run is plain, says on stderr
  that the transcript is gone, and the record follows the new id.
- A run in `ci` is plain, with `REX_AUTOSTART` unset, and `ci` still holds no record.

No case proves that the stand-in's hook input has the form of claude's, or that the hook runs in an
untrusted directory ([the claude page](../../ubuntu/roles/claude/README.md#sessions-in-a-fork)).
The job never runs claude, so only the real hosts of #1948 do.

## 93-rex-session.sh

`ci` holds a stand-in `claude`, which a fork clones. It logs its host, directory, `REX_AUTOSTART`,
arguments and id to `/root/stand-in.log`, and waits for `/root/stand-in.stop`. `rex new` makes a
session `ws-case-93` in `/tmp`. A trap kills the sessions and drops the fork and the stand-in.

- `rex do ws_forked_claude -b BLOCK` prints a label of `s` and twelve digits, `rex ls` lists the
  session by it, and its pane is labelled `fork:LABEL`.
- A fork of `ci` takes the label, and the stand-in runs in it, plain, in `/tmp`, with
  `REX_AUTOSTART=0`, under the fork's hostname.
- Once the stand-in ends, the fork is gone and the pane says `fork: removed`. The line renames the
  pane `shell`, so it drops its label. The host's plan exits 0, which holds the reload's stamp.

The case waits up to 15 minutes each for the fork and for its log, and 4 minutes for each other
step. Unproved until the job runs:

- `session.create` with `initial_input` on the guest's own server. Rex's trial ran it by `-S`, and
  with a `command`.
- `rex actions` and `rex config check` from `incus exec` with no `XDG_RUNTIME_DIR`, in
  `rex-config-checks.sh`.
- The pane's typed line, which no trial ran whole.

The job never runs claude, so a real session in a fork is the real hosts' of #1948.

## 94-rex-reenter.sh

`ci` holds a stand-in `claude`, as case 93's, which also opens a transcript and runs the
SessionStart hook's command, so the fork's record names its id. `rex do ws_forked_claude` starts a
session, and a trap kills it and drops the fork, the stand-in and the transcripts.

- The stand-in runs in a fork that holds the session's label, plain, in `/root`.
- Rex's server stops and comes back. The session is listed again, its pane labelled `fork:LABEL`,
  and the fork is still listed.
- `rex do ws_reenter_forks` prints the label, and the stand-in runs in the same fork with
  `--resume ID` and `REX_AUTOSTART=0`. A second press prints `""` and starts nothing within 10
  seconds.
- After a second stop, the fork is removed by hand and a press makes a new fork for the label,
  whose stand-in runs plain.
- Once that stand-in ends, the fork is gone and the pane drops its label. A press prints `""`, and
  the host's plan exits 0.

The case waits up to 15 minutes each for the fork and for its log, and 4 minutes for each other
step. Unproved until the job runs:

- The restore of the pane after `rex server stop` inside `ci`: Rex's trial stopped a server in a
  container, and the pane's old `incus exec` may leave the first stand-in running.
- `rex do` with no `-b` making a session whose pane starts in `/root`.
