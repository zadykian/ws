# sshagent

The `sshagent` role keeps each guest's SSH key on its host. One service there is the ssh agent of
them all: it gives each guest a socket, and serves it that guest's key alone. A guest's root signs
while the guest runs, but holds no copy to take elsewhere. The host holds one key of its own too,
the deploy key that fetches the secrets. `systemd-creds` seals each key by the host's key, and by
the TPM's too where the host has one. systemd opens the guests' seals as it starts the service. No
agent serves the deploy key: [the secrets' task](../secrets/README.md#the-fetch) opens it for each
fetch.

## Use

A guest signs through its agent with no step of yours: [git](../git/README.md#signing) takes it,
and the host pushes each guest its key's `.pub`.

### The keys

The host makes each key once, as P-256, with its `.pub` beside it:

| Key | Its use |
| --- | --- |
| `/var/lib/ws/keys/guests/GUEST/sign.cred` | The guest's agent, for each guest of `WS_INCUS_GUESTS`. |
| `/var/lib/ws/keys/host/deploy.cred` | The host's own fetch of the secrets. |

## Limits

- The keys never leave the host, so a guest's root cannot copy one. It can still sign with its
  guest's key while the guest runs, and the host's root can use and copy any key.
- A copy of the drive alone opens no key that the host made with its TPM on, but opens one made with
  none. A TPM turned on later seals new keys alone, and
  [the keys' reset](../../runbook.md#the-keys-reset) makes the old ones anew.
- The service knows a guest by the path of its socket, whose directory that guest alone passes, and
  never by what a request says. So no guest lists another's key, or signs by it. A fork's device
  leads to its parent's socket, so a fork signs by its parent's key.
- One process holds every guest's key, so a fault in it reaches all. A seal that is missing, or that
  does not open, stops every guest's agent at the next start. systemd tries again each 5 s, and a
  guest's call waits. Once the seal is back, the service starts with no command.
- A new guest, a new key or a new ws restarts the service, which cuts the connections open then.
- The agent refuses to add, remove, lock or unlock a key, so `ssh-add -D` or a lock in a guest stops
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

The agent runs on the host, outside a guest's memory limit. So the service stops at 32 MiB, and 32
MiB more for each guest, with no swap. systemd starts it again 5 s later.

- Each guest's socket serves 64 connections at once, each request within 10 s. A guest that fills
  its own takes none of another's.
- A request holds 256 KiB at most, OpenSSH's own cap. A guest's 64 are 16 MiB, and Go's garbage
  comes on top. Go's own limit, 32 MiB for each guest, keeps it below the cap. In a trial of full
  requests without end, one busy guest took 41 MiB, two took 80 MiB and four took 148 MiB.
- An idle connection stays open, as ssh and git's signing keep theirs between requests.
- The journal takes a line for each request that the agent refuses, with the guest's name. An
  extension that the agent lacks gets none, as ssh asks for one at each login. All guests share 20
  lines each 10 minutes, times journald's factor of its free disk. So one guest can hide another's
  refusals for that time.

## See also

- [incus](../incus/README.md#the-link-to-the-agent), whose handle leads a guest to its agent.
- [git](../git/README.md#signing), which signs by it, and [secrets](../secrets/README.md#the-fetch),
  which fetches by the deploy key.
