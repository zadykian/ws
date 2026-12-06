# sshagent

The `sshagent` role keeps each guest's SSH key on its host, which serves it to the guest by an ssh
agent. A guest's root signs while the guest runs, but holds no copy to take elsewhere. The host
holds one key of its own too, the deploy key that fetches the secrets. The role is the units of
[its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)). Its Go is in this directory, and its commands are
`ws ubuntu host ssh-agent` and `ws ubuntu host tpm`.

The fact `tpm` picks the form of every key: in the TPM where `/dev/tpmrm0` is there, and sealed by
the host's key where not ([when](../../../engine/core/kind/README.md#the-specs)). A guest sees the
same socket and a P-256 `.pub` in both, so it cannot tell them apart.

| Unit | What it does |
| --- | --- |
| `file/ssh-agent-socket` | Writes `ws-ssh-agent@.socket`, a socket a guest. |
| `file/ssh-agent-service-tpm` | With a TPM: writes `ws-ssh-agent@.service`, which runs `ssh-tpm-agent`. |
| `file/ssh-agent-service-key` | With none: writes `ws-ssh-agent@.service`, which runs [ws's agent](#wss-agent). |
| `service/ssh-agent-host-tpm`, `service/ssh-agent-host-key` | Write the host's own agent's socket and service, by the same fact, and keep the socket enabled and running. |
| `guard/tpm-lockout` | With a TPM: says [the runbook's step](../../runbook.md#the-tpms-lockout) where its lockoutAuth is unset. |
| `state/ssh-agent-keys` | Makes [the keys](#the-keys) and starts [the sockets](#the-sockets). |

mise installs `ssh-tpm-agent` and `tpm2-tools` from Ubuntu's archive on every host, as its packages
take no `when`. apt checks the archive's signature. tpm2-tools pulls tpm-udev, which makes the
group `tss` and gives it `/dev/tpmrm0`.

The units run after incus's `state/incus-owned`, and incus's `state/incus-guests` runs after `state/ssh-agent-keys`.
So each guest's socket is there before the guest starts.

## The keys

`ws ubuntu host ssh-agent keys`, the unit `state/ssh-agent-keys`, makes each key once:

| Key | Its agent |
| --- | --- |
| `/var/lib/ws/keys/guests/GUEST/sign` | `ws-ssh-agent@GUEST`, a guest of `WS_INCUS_GUESTS` each. |
| `/var/lib/ws/keys/host/deploy` | `ws-ssh-agent-host`, the host's own. |

Each is a `.tpm` or a `.cred`, beside its `.pub`. Each directory is root's, with the group `tss`,
`0750`. A `.tpm` is `0640`, a `.cred` `0600` and a `.pub` `0644`. No directory of keys nests in
another, as `ssh-tpm-agent` loads every key below its directory.

- **In the TPM:** `ssh-tpm-keygen -t ecdsa -b 256` makes a P-256 key with no PIN. Its askpass is
  `/bin/true`, as `-N ''` equals no flag to it.
- **Sealed:** ws makes a P-256 key in memory and pipes it to
  `systemd-creds encrypt --with-key=host`, named `sign` or `deploy`. No clear copy touches a disk.
  The `.pub` is ws's own.
- A lone `.pub` goes before its new key, as `ssh-tpm-keygen` asks before it overwrites a file. A
  key whose `.pub` is missing gets it back from the key.
- **A key of the other form fails the unit,** as a `.tpm` on a host with no TPM. A new key over it
  would stop GitHub's copy and the secrets' matching, with no word. [The keys'
  reset](../../runbook.md#the-keys-reset) says what to do.
- **A link at a key's path, or at its `.pub`, fails the unit** by its name. Its own mode never
  matches, and a change of its owner or mode would reach its target.
- **Not ed25519:** a P-256 `.pub` on both forms, so neither a guest nor GitHub tells the hosts
  apart.

## The sockets

`ws-ssh-agent@GUEST.socket` listens at `/run/ws/guests/GUEST/ssh-agent.sock`, root's and `0666`, in
the guest's directory of sockets ([A guest's directory](../incus/handles.md#a-guests-directory)).
Its directory admits the guest's id alone, and the guest reaches it by its device `ssh-agent` ([The
link to the agent](../incus/handles.md#the-link-to-the-agent)). `ws-ssh-agent-host.socket` listens
at `/run/ws/ssh-agent-host.sock`, `0600`. Each service runs under `DynamicUser=yes`, and the socket
starts it at the first connection.

- **With a TPM:** `ssh-tpm-agent --key-dir` of the key's one directory, with the group `tss`.
  `TemporaryFileSystem=` hides every other directory of keys.
- **With none:** [ws's agent](#wss-agent), whose seal systemd opens by `LoadCredentialEncrypted=`.
  The credential's ID is the seal's name, which systemd checks.

`state/ssh-agent-keys` first makes `/run/ws` and `/run/ws/guests` `0755`: a socket that made them would
leave them `0700`, shut to the guest's id until a reboot. It then enables and starts the host's
socket and each guest's. A guest gone from
`WS_INCUS_GUESTS` has its socket stopped and disabled, and its key kept: a guest launched anew under
that name keeps the key that GitHub knows. `ws ubuntu host guests remove` stops and disables the
socket before it takes the guest's directory away.

A new key restarts its agent where it runs, as each loads its key once. So does a new binary, of ws
or of `ssh-tpm-agent`: the unit reads the binary of the agent's process, which is then the deleted
one. A change to `ws-ssh-agent@.service` reaches a running agent of a guest at its next start. The
host's restarts with its socket, as the files are its unit's.

## ws's agent

On a host with no TPM, `ws ubuntu host ssh-agent serve NAME` serves a key that the host's key seals.
systemd opens the seal by `LoadCredentialEncrypted=`, and gives the service the key as the file
NAME of `$CREDENTIALS_DIRECTORY`. The command parses it, takes the one socket that systemd passes,
and answers each connection there until SIGTERM. `--comment` names the key in the agent's list,
as its `.pub` does. A failed accept, as at the host's limit of files, ends no agent: it tries again
5 ms later, the wait doubling up to 1 s.

The agent lists its one key and signs with it. It refuses to add, remove, lock or unlock a key.
So `ssh-add -D` or a lock in a guest stops none of that guest's own signing.

- **Not OpenSSH's `ssh-agent`:** it drops a peer whose uid is neither 0 nor its own, and a
  guest's proxy connects as the guest's id, which has no user.
- **Not the keyring of `golang.org/x/crypto`:** it takes `ssh-add -D` and a lock, so a guest's
  root would stop its own signing until a restart.
- **Not one agent for both forms:** a TPM's key never leaves the TPM.

## What a guest can make it hold

A guest's agent runs on the host, outside the guest's `limits.memory`. Each `ws-ssh-agent@.service`
sets `MemoryMax=64M` and `MemorySwapMax=0`: past them, the kernel ends that guest's agent alone, and
its socket starts it again at the next connection. The swap's 0 keeps the cap off zram.

- **ws's agent** serves 64 connections at once, and the next waits for one to end, as OpenSSH's
  `ssh-agent` does at its limit of files. A request holds 256 KiB at most, OpenSSH's own cap. It
  has 10 s from its length to its answer.
- **An idle connection stays:** ssh, `ssh -A` and git's signing keep theirs open between two
  requests, so the time runs from a request's length alone.
- **The sum:** 64 requests of 256 KiB are 16 MiB. A trial of the built agent that held them all
  took it from 18 MiB at rest to 35 MiB.
- **`ssh-tpm-agent`** takes a request of 16 MiB, on any count of connections, so its unit's cap is
  its one bound.
- **The journal:** each request that an agent refuses, and each connection that fails, writes a
  line to the host's journal. An honest client's write none. So each `ws-ssh-agent@.service` sets
  `LogRateLimitIntervalSec=10min` and `LogRateLimitBurst=20`. journald multiplies the burst by a
  factor of its free disk, 6 at 1 TB, and drops the rest with one line that counts them.

## The TPM's lockout

`ws ubuntu host tpm lockout`, the guard `guard/tpm-lockout`, reads `lockoutAuthSet` under
`TPM2_PT_PERMANENT` of `tpm2_getcap properties-variable`. Where 0, any root may clear the TPM,
and every key in it with it. There, or where the read fails, the guard says the runbook's step and
passes, as a host's first run comes before the step.

## What it stops

The keys never leave the host, so a guest's root cannot copy one. It can still sign with its
guest's key while the guest runs, and the host's root can use any key. Only a real host with a TPM
shows `ssh-tpm-agent`, its keygen and the guard at work.
