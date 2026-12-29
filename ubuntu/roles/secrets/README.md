# secrets

The `secrets` role gives a host the secrets that its services and its guests' need, from a private
repository of fnox's files that age encrypts. The host fetches them, opens them by the fleet key and
its own secrets key, and seals each as a credential for the service that takes it. A guest holds no
secret: its host keeps them and serves them by sockets.

## Use

### The task

Run the host's bootstrap under the secrets:

```sh
ws ubuntu host setup --secrets
ws ubuntu host setup --secrets --plan
```

- `--secrets` runs the task `secrets`, which clones the secrets on its first run. Without it, setup
  runs the task where the clone stands, and the bare bootstrap where it does not. Where the agent's
  socket, the deploy key or the secrets key is missing, the bare bootstrap runs first, as the task
  refuses to run without them. Its plan is then the bare bootstrap's alone.
- A timer runs the task hourly, once `ws macos servers enroll` has sealed the fleet key, so a value
  merged lands within the hour. It runs on the tree in place, and fetches no release. It
  [asks for no work](../../work/README.md#a-new-ws).
- The task refuses a run where an input has no value, before it changes anything but the clone. It
  names the input, and the page of its value where the input gives one
  ([Secret inputs](../frame/README.md#secret-inputs)).
- The task runs its commands under the declared inputs alone, from files that ws checked
  ([The fetch](#the-fetch)). It names each other secret on a line, and hands its value to no command.
- A full run that passes lists the empty inputs that leave a part of the host off, in
  `/var/lib/ws/secrets-key/empty-inputs`. Each stands with its part, and no value. An empty
  `WS_VPN_PASSWORD` leaves nothing off, so the list has no line for it. `ws macos servers enroll`
  reads the list ([ws macos servers
  enroll](../../../macos/roles/secrets/README.md#ws-macos-servers-enroll)). A plan, a failed run and
  a timer's run that finds nothing moved keep the list of the last full run. The VPN's inputs are in
  it only where the host's `WS_VPN_ENABLED` is true.
- Before the bootstrap, the task runs `ws ubuntu host ikeward values` under the same values, as
  the bootstrap's templates read the file that it writes
  ([The VPN's values](../ikeward/README.md#the-vpns-values)). A plan writes nothing, and exits 2
  where the file would change.
- The task's exit is the bootstrap's, and each refusal of its own exits 1. A plan that finds a
  change exits 2, and mise prints `[secrets] ERROR task failed` for it, as for any task that exits
  other than 0 ([The host job](../../../.github/workflows/README.md#the-host-job)).
- The host's setup ends by the line `secrets key: RECIPIENT SHA256:…`, which `ws macos secrets add`
  shows to compare.

A run of the bootstrap without the task loads none of the secrets, and leaves what they made
unchanged.

### The repository

ws keeps no secret of its own. The secrets sit in the private repository that `WS_SECRETS_REPO`
names, and the Mac changes it ([The secrets on the Mac](../../../macos/roles/secrets/README.md)).

#### The files

- `fnox.toml` holds the values that every server shares, encrypted by its provider `age` to the
  Nano, the backup and the fleet key. `root = true` keeps fnox from a file above the clone, and
  `if_missing = "error"` fails a run at a value that no key opens.
- `fnox.HOSTNAME.toml` is one host's profile, its overrides of the shared values, which fnox reads
  beside `fnox.toml` under `-P HOSTNAME` alone. Its provider `host` encrypts to the Nano, the backup
  and that host's secrets key alone. A host with no profile runs on the shared values. fnox merges
  providers by name, so a second `age` would replace the shared one, and a re-encryption would hand
  the shared values to one server.
- Each provider is of `type = "age"` with its table of recipients alone. A `key_file`, an `identity`
  or a `default_identity` would beat the key that the reader names. A host refuses any other key
  ([The fetch](#the-fetch)).

#### The recipients

- `nano`: the YubiKey 5C Nano, by age-plugin-yubikey, with a PIN once a session and a touch each
  time it decrypts.
- `backup`: a plain age key, which opens every value where the Nano is lost. `ws macos secrets init`
  prints it once, and writes it nowhere.
- `fleet`: the fleet key, which every host holds, and which opens the shared values alone.
- Each host's hostname, in its profile alone: its secrets key's recipient, which opens its own
  host's values and no other host's.

#### The inputs

Each input of a role's `mise.secrets.toml` is a secret of that name
([Secret inputs](../frame/README.md#secret-inputs)). `ws macos secrets init` declares each one in
`fnox.toml`, empty, and a value of one server goes in its profile, where it wins. The roles' pages
say what each input holds:

| Input | Role |
| --- | --- |
| `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` | [otelcol](../otelcol/README.md#claudes-metrics-elsewhere) |
| `WS_GITHUB_APP_PRIVATE_KEY` | [gitproxy](../gitproxy/README.md#the-apps-token) |
| `WS_GITHUB_REVIEW_APP_PRIVATE_KEY` | [gitproxy](../gitproxy/README.md#the-reviewers-token) |
| `WS_GIT_TOKENS` | [git](../git/README.md#git-credentials) |
| `WS_REVIEW_CLAUDE_TOKEN` | [fork](../fork/README.md#the-claude-token) |
| `WS_VPN_SSWAN`, `WS_VPN_PASSWORD` | [ikeward](../ikeward/README.md#the-profiles-inputs) |
| `WS_VPN_DNS`, `WS_VPN_DOMAINS`, `WS_VPN_FLOORS` | [ikeward](../ikeward/README.md#the-vpns-values) |
| `WS_TAILSCALE_AUTHKEY` | [tailscale](../tailscale/README.md#the-input) |
| `WS_DNS_TOKEN`, which every host needs | [caddy](../caddy/README.md#the-token) |
| `WS_TELEGRAM_TOKEN`, `WS_TELEGRAM_CHAT` | [notify](../notify/README.md#the-inputs) |

#### References

One input takes another's value by fnox's `default`, with no `value` beside it, as a `value` would
win even empty:

```toml
NAME = { default = "${OTHER}" }
```

- In `fnox.HOSTNAME.toml`, the line gives one server another input's value.
- OTHER is an input too, never a secret of its own, as the run hides the inputs alone from a
  command that is not ws's. A host refuses a file whose input refers to any other name.
- A shared value never refers to a profile's: under any other profile, fnox would fail as it loads.
  A host refuses such a file, a reference to a name that no file holds, and a loop.
- `fnox set` over a reference keeps its `default` beside the new value, and in a profile it copies the
  `default` of `fnox.toml` too. A host refuses the pair, as fnox falls back to the `default` where the
  value does not open, though the check `values` passes it. So take the `default` out after the set.

#### Changes

Every change lands on `main` by a pull request, from a clone
([How a change lands](../../../macos/roles/secrets/README.md#how-a-change-lands)):

- `ws macos secrets init` starts `fnox.toml` with the Nano, the backup and the fleet key, whose
  identity `fleet.age` holds sealed to the first two. It declares the inputs.
- `ws macos secrets add HOST` makes the host's secrets key the recipient of its profile.
  `ws macos servers enroll` registers its agent's key as the deploy key, which changes nothing in
  the repository.
- `ws macos servers remove HOST` takes the hostname's label and its deploy key out, and gives the
  fleet a new key.
- A value or a reference goes in by hand, on a branch: `fnox set NAME --provider age` for a shared
  one, `fnox -P HOSTNAME set NAME --provider host` for one server's, the value on standard input
  ([The secrets](../../../macos/runbook.md#the-secrets)).

The repository's ruleset on `main` takes signed merge commits alone, and requires the checks
`values` and `gitleaks`. `values` fails where a value is not an age ciphertext, or a `default` holds
more than `${NAME}` references.

### fnox

`ReadInputs` in [inputs.go](inputs.go) lists the files that fnox loads. On a bump, compare the list
with `all_config_filenames` in fnox's `crates/fnox-core/src/config.rs`.

The role's `mise.toml` links [`tools.toml`](../../../internal/fnox/tools.toml), the one pin of
fnox, which the Mac's role links too, as both sides read one repository. `make pins` bumps it with
each side's lock ([The pins](../../../.tools/README.md#the-pins)). To bump it by hand:

1. Change its version in `tools.toml`.
2. Write the locks again, in a container with git and mise:
   `MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`,
   `MISE_ENV=host MISE_LOCKED=0 mise -C ubuntu/host lock --platform linux-x64,linux-arm64` and
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`.

## Limits

- The task runs as root alone, with fnox from the lock alone. It refuses a host without the agent's
  socket, the deploy key or the secrets key, which setup makes. It refuses one without the fleet
  key too, which `ws macos servers enroll` sends.
- fnox fails closed: a value that it cannot decrypt stops the run. No key but the host's two takes
  part, and both sit in one file of the tmpfs for the run alone.
- The run opens the shared values first, by the fleet key, then the host's profile, by the secrets
  key. `ws macos servers enroll` mends a deploy key that GitHub refuses, and a fleet key that is
  missing, does not open, or opens no shared value. `ws macos secrets add HOST` mends a secrets key
  that opens no value of the profile.
- Whoever merges into the repository still sets the inputs' values on every host. A commit there
  sets no other variable of a command, and runs no command of its own.
- An input that is newer than a host's ws is left out there, with a line that names it, until
  `ws update`. A default that refers to one is refused.
- journald drops a line of a token's shape from the timer's runs, but a key's later lines would
  stay. The run prints no value: a plan leaves a secret file's content out.
- git keeps every encrypted version of `fnox.toml` and the profiles, and a new recipient list
  changes the current files alone. So a leaked identity, the fleet key, the YubiKey's or the
  backup's, opens each value ever sealed to it. Rotate each value that it sealed, and revoke the
  old ones at their source: a new key alone is not enough.

### The secrets key

A host's secrets key is an age identity that `systemd-creds` seals, by the TPM where the host has
one. A run makes it once. Its recipient is `/var/lib/ws/secrets-key/secrets-key.pub`, for the Mac
to read over ssh. A key whose seal fails to open fails the run and stays, as a new one would open
nothing that the Mac sealed to the old. A TPM turned on, off or cleared, or a new board, needs
[the keys' reset](../../runbook.md#the-keys-reset). A link at the key's path, or at its `.pub`,
fails the run, which reads nothing through it: put the file itself there.

### The fleet key

Every host holds the fleet key, an age identity that opens the shared values of `fnox.toml`, so a
new host opens them with no change to the repository. `ws macos servers enroll` sends it, and
`ws ubuntu host secrets-key fleet` reads it on standard input and seals it as
`/var/lib/ws/secrets-key/fleet.cred`, by the TPM where the host has one. It holds the identity in
use, and the one before it while a new one waits to land, so the host opens the file on either side
of the merge. The same identities sent again write nothing.

### The credentials

The host's services take its secrets as credentials that `systemd-creds` seals, never as plain
files. An empty input removes its credential. One whose seal fails to open fails the run and stays,
naming the keys' reset.

### The fetch

The task clones the repository that `WS_SECRETS_REPO` names, in the root `mise.toml`, by the host's
read-only deploy key, titled with the hostname. GitHub's ed25519 key alone proves github.com, as
[github_known_hosts](github_known_hosts) pins it, and ssh reads nothing of root's own. The task
refuses a clone that differs from origin's `main` in any way. Remove the clone, and the next run
clones it again.

fnox runs what its files configure as root, such as a lease's command. So the task has
`ws ubuntu host secrets inputs` check the files before a key opens:

- A host reads `fnox.toml` and its own profile, each a regular file. Any other file that fnox would
  load for it, such as `fnox.local.toml` or `.fnox.toml`, is refused. Another host's profile is left
  alone.
- `fnox.toml` holds `root = true`, as fnox would load the files above the clone without it.
- A file holds `root`, `if_missing`, providers and secrets alone. A secret is a value of an age
  provider that the files hold, or a `default` of [references](#references) that fnox can follow.

A refusal names the file and the key, and never a value: mend the file by a pull request there. fnox
then takes the inputs alone, by `--only`. The flag is no check of the files, as a provider's command
would still run under it.

mise starts in ws's own directory, as a `.miserc.toml` of the clone could hide a config file of ws's
from the bootstrap.

## See also

- [The secrets on the Mac](../../../macos/roles/secrets/README.md), and the
  [runbook](../../runbook.md#the-keys-reset).
