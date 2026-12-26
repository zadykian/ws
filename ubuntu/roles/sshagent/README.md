# sshagent

The `sshagent` role keeps each guest's SSH key on its host, which serves it to the guest by an ssh
agent. A guest's root signs while the guest runs, but holds no copy to take elsewhere. The host
holds one key of its own too, the deploy key that fetches the secrets. Each key sits in the TPM
where the host has one, and is sealed by the host's key where not. ws's own agent serves both forms,
and has `ssh-tpm-agent` sign behind it by a key of the TPM. That agent refuses a request which comes
as it starts, so ws takes none until it lists the key.

## Use

A guest signs through its agent with no step of yours: [git](../git/README.md#signing) takes it,
and the host pushes each guest its key's `.pub`.

### The keys

The host makes each key once, a P-256 key on both forms, so that neither a guest nor GitHub tells
the hosts apart:

| Key | Its agent |
| --- | --- |
| `/var/lib/ws/keys/guests/GUEST/sign` | A guest's, for each guest of `WS_INCUS_GUESTS`. |
| `/var/lib/ws/keys/host/deploy` | The host's own, the deploy key of the secrets. |

On a host with a TPM, set the TPM's lockout password as
[the runbook](../../runbook.md#the-tpms-lockout) says. Until then, any root may clear the TPM,
and every key in it, and each run says so.

## Limits

- The keys never leave the host, so a guest's root cannot copy one. It can still sign with its
  guest's key while the guest runs, and the host's root can use any key.
- An agent refuses to add, remove, lock or unlock a key, so `ssh-add -D` or a lock in a guest stops
  none of that guest's own signing.
- A key of the other form, as a `.tpm` on a host with no TPM, fails the run. A new key over it
  would break GitHub's copy and the secrets' recipient: follow
  [the keys' reset](../../runbook.md#the-keys-reset).
- Where `ssh-tpm-agent` lists no key, as of a damaged `.tpm`, each start of the agent fails after
  10 s. After five in two minutes systemd closes its socket, and the client that waits gets an
  error. The next run of setup opens the socket again.
- A link at a key's path, or at its `.pub`, fails the run.
- A guest taken off the list keeps its key, so a guest launched anew under its name keeps the key
  that GitHub knows.
- CI's job `metal` alone runs `ssh-tpm-agent` and its keygen, by hand and on a TPM of software's
  ([The metal job](../../../.github/workflows/README.md#the-metal-job)). Only a real host shows a
  chip's lockout.
- A TPM stops a key's copy and its offline read. It stops neither root's use of a key nor root's
  read of a bearer token, such as gh's. Only another kernel uid bounds root, so a secret that a
  guest's root can read stays readable. A token stays out of a guest by the
  [git proxy](../gitproxy/README.md) alone.

### What a guest can make it hold

A guest's agent runs on the host, outside the guest's memory limit. So each guest's agent stops at
64 MiB, with no swap, and its socket starts it again at the next connection.

- ws's agent serves 64 connections at once, each request within 10 s. A request holds 256 KiB at
  most, OpenSSH's own cap. 64 such requests are 16 MiB: a trial took the agent from 18 MiB at rest
  to 35 MiB.
- An idle connection stays open, as ssh and git's signing keep theirs between requests.
- `ssh-tpm-agent` signs one request at a time behind ws's agent, under the same caps. With a
  stand-in for it, a trial of 64 full requests took the two to 49 MiB beside their binaries.
- An agent writes a line to the host's journal for each request that it refuses, at most 20 each
  10 minutes, times journald's factor of its free disk.

## See also

- [incus](../incus/README.md#the-link-to-the-agent), whose handle leads a guest to its agent.
- [git](../git/README.md#signing), which signs by it, and [secrets](../secrets/README.md#the-fetch),
  which fetches by the deploy key.
