# The fork cases

[fork/checks.sh](../fork/checks.sh) runs the host job's cases of the fork service
([fork](../../ubuntu/roles/fork/README.md)), `NN-*.sh` beside it, as root on the host after
[host-checks.sh](../host-checks.sh)'s last case. Each takes the host as the one before left it, so
the first that fails stops the rest, and prints the service's journal since it began.
[lib.sh](../fork/lib.sh) bounds each call by 60 seconds. The
runner's values hold `WS_FORKS` with `running: 4`, `total: 16` and `depth: 2`, so that a default
cannot pass for a value that was read.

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
running guest at a host's setup. [The builders' checks](../../ubuntu/checks/builders.md) list that.
