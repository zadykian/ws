# sshagent

The `sshagent` role keeps each guest's SSH key on its host, which serves it to the guest by an ssh
agent. A guest's root signs while the guest runs, but holds no copy to take elsewhere. The host
holds one key of its own too, the deploy key that fetches the secrets. `systemd-creds` seals each
key by the host's key, and by the TPM's too where the host has one. systemd opens a guest's seal as
it starts the guest's agent. No agent serves the deploy key:
[the secrets' task](../secrets/README.md#the-fetch) opens it for each fetch.

## Use

A guest signs through its agent with no step of yours: [git](../git/README.md#signing) takes it,
and the host pushes each guest its key's `.pub`.

### The keys

The host makes each key once, as P-256, with its `.pub` beside it:

| Key | Its use |
| --- | --- |
| `/var/lib/ws/keys/guests/GUEST/sign.cred` | A guest's agent, for each guest of `WS_INCUS_GUESTS`. |
| `/var/lib/ws/keys/host/deploy.cred` | The host's own fetch of the secrets. |

## Limits

- The keys never leave the host, so a guest's root cannot copy one. It can still sign with its
  guest's key while the guest runs, and the host's root can use and copy any key.
- A copy of the drive alone opens no key that the host made with its TPM on, but opens one made with
  none. A TPM turned on later seals new keys alone, and
  [the keys' reset](../../runbook.md#the-keys-reset) makes the old ones anew.
- An agent refuses to add, remove, lock or unlock a key, so `ssh-add -D` or a lock in a guest stops
  none of that guest's own signing.
- Each run opens each seal, and its plan too. One that does not open fails the run and stays, as a
  new key would not match GitHub's copy. The error names both mends: of that one key, and
  [the keys' reset](../../runbook.md#the-keys-reset).
- A `.pub` that differs from its key is written again.
- A link at a key's path, or at its `.pub`, fails the run.
- A guest taken off the list keeps its key, so a guest launched anew under its name keeps the key
  that GitHub knows.
- CI's job `metal` alone seals by a TPM, one of software's
  ([The metal job](../../../.github/workflows/README.md#the-metal-job)).
- No seal bounds root, which reads a bearer token too, such as gh's. Only another kernel uid does, so
  a secret that a guest's root can read stays readable. A token stays out of a guest by the
  [git proxy](../gitproxy/README.md) alone.

### What a guest can make it hold

A guest's agent runs on the host, outside the guest's memory limit. So each guest's agent stops at
64 MiB, with no swap, and its socket starts it again at the next connection.

- ws's agent serves 64 connections at once, each request within 10 s. A request holds 256 KiB at
  most, OpenSSH's own cap. 64 such requests are 16 MiB: a trial took the agent from 18 MiB at rest
  to 35 MiB.
- An idle connection stays open, as ssh and git's signing keep theirs between requests.
- An agent writes a line to the host's journal for each request that it refuses, at most 20 each
  10 minutes, times journald's factor of its free disk.

## See also

- [incus](../incus/README.md#the-link-to-the-agent), whose handle leads a guest to its agent.
- [git](../git/README.md#signing), which signs by it, and [secrets](../secrets/README.md#the-fetch),
  which fetches by the deploy key.
