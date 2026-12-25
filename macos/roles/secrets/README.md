# The secrets on the Mac

The Mac keeps ws's secrets in fnox, in the private secrets' repository. fnox encrypts them to the
YubiKey 5C Nano and to a backup key. It encrypts the shared values to the fleet key too, which every
host holds, and a host's profile to that host's secrets key. This role installs fnox and
age-plugin-yubikey, and `ws macos secrets` sets the repository up and adds each host to it.

## Use

### ws macos secrets init

1. Make the private repository that `WS_SECRETS_REPO` names in `mise.toml`, as
   [the runbook](../../runbook.md#the-secrets) says.
2. Plug the Nano in, and run `ws macos secrets init` as yourself.
3. Keep the backup's secret line that it prints, on paper or in a password manager, then press
   Enter. init shows the line once and writes it nowhere. An end of input or a commit that no card
   signs stops it before the push. The next run makes a new backup, so throw the old line away.
4. Run init again after an update of ws, which may declare a new input. A server's run of that
   release fails at mise until init declares it.

The backup is a plain age key that opens every value where the Nano is lost, as the maintainer owns
one YubiKey alone. By it, a new card takes the Nano's place
([Give the secrets a new card](../../lost-yubikey.md#give-the-secrets-a-new-card)).

init makes the fleet key, an age identity that opens the shared values of `fnox.toml` on every host.
Its identity sits in `fleet.age`, armored and sealed to the Nano and the backup alone, outside fnox.
On a `fnox.toml` that predates the key, init adds its recipient and encrypts each value again, which
takes the Nano's touch, in the same pull request as `fleet.age`. It refuses a recipient `fleet`
whose `fleet.age` is gone: restore the file from the repository's history.

### ws macos secrets add

For a host with a profile, `fnox.HOSTNAME.toml`:

1. Let the host's first boot end, as [A new server](../../../README.md#a-new-server) says: its
   setup makes the secrets key.
2. Plug the Nano in, and run `ws macos secrets add HOST`. Where the Mac's ssh names no way to the
   host yet, give `--address`, which add reaches at port 22 unless `--port` names another. ssh's
   own port for `host.HOST` is the router's public one.
3. Compare each fingerprint it prints with the host's console: the host's key, where
   `~/.ssh/known_hosts` holds none under `host.HOST`, and the secrets key, which the host's setup
   prints last. add reaches the host by ssh as `host.HOST`, as `HOST` alone is its guest `main`.
4. Answer `yes` to a loss only where the host was rebuilt or renamed: a label's secrets key that
   leaves.

A step that is done changes nothing, so a run that fails runs again whole. add makes the secrets
key a recipient of the host's profile alone, and encrypts that file again: the host opens the
shared values of `fnox.toml` by the fleet key. It runs nothing on the host, and takes no admin
rights of gh's.

### ws macos servers enroll

`ws macos servers enroll --server NAME` gives a server what the secrets need, at a terminal with
the Nano at hand:

1. It trusts the host's key as add does, and waits for the first boot's cloud-init to end. It fails
   where that boot did, until the host reboots.
2. It opens `fleet.age` by the Nano's touch. It refuses while any change of the secrets waits
   ([How a change lands](#how-a-change-lands)), and a fleet key that is not `fnox.toml`'s recipient
   `fleet` ([A new fleet key by hand](#a-new-fleet-key-by-hand)).
3. It registers the host's deploy key, read-only, by gh's admin rights. It asks first where the
   hostname's title holds another key, and lists each key tied to no host, to drop by hand.
4. It sends the fleet's identity on the standard input of `ws ubuntu host secrets-key fleet`
   there, which starts the host's hourly fetch. So a no at step 3 changes nothing on the host.
5. It starts `ws-secrets-fetch.service`, the setup under the secrets, and shows its journal. It
   fails where the run does. The run is systemd's, so a dropped ssh leaves it going.
6. After a run that passes, it adds each guest's signing key that the maintainer's account lacks,
   titled `GUEST@NAME`, by gh's scope `write:ssh_signing_key`. Then it reads the host's list of the
   empty inputs that leave a part off
   ([The task](../../../ubuntu/roles/secrets/README.md#the-task)). A run that found nothing moved
   keeps that list, so a second enroll reads it too. After a run that fails or a lost ssh, enroll
   does neither, and an enroll once the run ends does both.
7. After a run that passes, it runs the Mac's bootstrap, also where step 6 failed. The host
   joined the tailnet in that run, and the bootstrap writes its address there to ssh's config, which
   is root's. So on a new host sudo asks for the password 20 to 40 minutes in. The bootstrap applies
   every other unit of the Mac too.
8. It prints what is left to do by hand, then a line for each part of the host that an empty input
   leaves off, such as the alerts. After them, a line says whether ssh tries the tailnet first or
   has the public path alone. The Mac's tailnet lists no node of a host that never joined, and none
   at all while the Mac's own app is off or logged out.

The exit is the result of the host's run, of the signing keys and of the tailnet's key. An empty
`WS_TAILSCALE_AUTHKEY` fails enroll, as the host then joins no tailnet: set it
([The tailnet](../../../ubuntu/runbook.md#the-tailnet)) and enroll again. So a host for the public
path alone cannot be enrolled. Any other part that stays off changes no exit.

Where the Mac's bootstrap alone fails, as at a sudo that nobody answers, enroll exits 0 and its last
line says so: run `ws macos setup`, which finishes it.

A second run changes nothing but the run.

### ws macos servers remove

`ws macos servers remove NAME` takes the host's key out of the secrets and deletes its deploy key,
and its guests' signing keys, titled `GUEST@NAME`, before it touches the Mac's files. Without gh's
scope `admin:ssh_signing_key`, it names each signing key to delete by hand. A failure stops it with
the Mac's files of the server whole: run it again. Where it cannot reach the host, or known_hosts
lacks the host's key, its label and its deploy key stay, and it prints what to drop by hand. `--skip-secrets`
leaves the secrets where the network, gh's login or the Nano cannot serve. enroll lists such a key
at its next run. Each removal ends by naming the host's public record, which no command deletes.

The removed host keeps the fleet key, so remove gives the fleet a new one, reached or not. One pull
request takes the host's label out and brings the new key:

1. It refuses while any change of the secrets waits ([How a change lands](#how-a-change-lands)).
2. It takes the hostname's label out of the recipients, and lists the deploy keys, which takes gh's
   admin rights.
3. It opens `fleet.age` by the Nano's touch, seals a new key in its place, makes it `fnox.toml`'s
   recipient `fleet`, and encrypts the values of the changed files again. A refusal up to here
   leaves nothing done.
4. It sends the new key beside the old to each server left, as enroll does. It asks nothing: ssh
   reaches a `host.NAME` that known_hosts holds alone.
5. It lands the change, whose commit takes a card's PIN and a touch. Then it deletes the deploy key
   and the signing keys.

Each run makes a new fleet key, a rerun too, as nothing records which key the removed host holds.

A server that took no key opens no shared value once the change lands. remove prints
`ws macos servers enroll --server NAME` for each, also where a later step fails. It prints none
where no pull request opened, as the old key stays.

### A new fleet key by hand

`--skip-secrets` and a Mac with no fnox key leave the removed host with the fleet key. So does a
removal that fails before its change lands. It leaves the host's label too, and a rerun of remove
finishes both. Without that rerun, two ways give the fleet a new key:

- The next `ws macos servers remove` of another server, which makes a new key as above.
- Drop the recipient `fleet` from `fnox.toml` by a pull request to the secrets' repository. Then
  `ws macos secrets init` makes a new fleet key, encrypts the shared values again, and lands them.
  Then run `ws macos servers enroll --server NAME` for each server.

Where `fleet.age` holds another key than the recipient `fleet`, enroll and remove refuse it, and the
second way alone mends it.

### After remove

A removed host keeps what it opened: its secrets key, its clone of the secrets, and what its setup
sealed. Where the host may be lost to another, make each value that it opened anew:

1. Revoke each value of its profile, `fnox.HOSTNAME.toml`, at its source, such as a token at GitHub.
   A rebuild of the host gets new ones.
2. Make each shared value of `fnox.toml` anew at its source, and set it by
   `fnox set NAME --provider age` ([The secrets](../../runbook.md#the-secrets)). The VPN's is a new
   client at its server ([The fleet's VPN](../../../ubuntu/roles/ikeward/README.md#the-fleets-vpn)).
3. Run `ws macos servers enroll --server NAME` for each server left, so that its setup seals the new
   values, or wait for its hourly fetch. Then revoke the old ones.
4. Where no host takes the hostname again, delete the host's public record, `*.HOSTNAME`, at
   Cloudflare ([The record](../../../ubuntu/roles/caddy/README.md#the-record)). A host that still
   runs may write it again until the old DNS token is revoked, at step 3.
5. In Tailscale's console, on the Machines page, delete the host's node. A node under a tag never
   expires, so a lost host stays on the tailnet until then.
6. At home, delete the router's rules for the host: its port forward, its masquerade and its
   static lease ([The router](../../../ubuntu/bare-metal.md#the-router)).

### The tools

`make pins` moves fnox and age-plugin-yubikey on, with the locks
([The pins](../../../.tools/README.md#the-pins)). fnox's pin is the role's `mise.toml`, which links
the server's [`tools.toml`](../../../internal/fnox/tools.toml), and the plugin's is in
[`mise.macos.toml`](mise.macos.toml). By hand, change the pin and lock it again in a copy of the
tree:

```sh
MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64
```

A bump of fnox locks the server's sides too ([fnox](../../../ubuntu/roles/secrets/README.md#fnox)).

From release 0.6.0 on, age-plugin-yubikey makes the Nano's identity on firmware 5.7 and later too,
whose default management key is AES-192. ws checks no firmware, as the plugin's own error names the
cause.

init makes an identity of the plugin's type `tag`, whose recipient starts with `age1tag1`, and skips
one of the plugin's default, `tagpq`, a hybrid. age refuses a hybrid and a classic recipient in one
file, and the backup and the fleet key are classic. To seal to `age1tag1`, fnox and ws's own age run
the plugin as `age-plugin-tag`, a link to its copy.

Both sides run one fnox, as they read one secrets' repository. A unit copies each tool into
`/usr/local/bin`, as fnox and ws's own age run the plugin from `PATH`, and you run `fnox` by hand
in a clone. ws puts `/usr/local/bin` first on both's `PATH`, so another copy that yours puts first
never gets the Nano.

ws runs both with an empty `SSH_AUTH_SOCK`. The plugin asks the agent there for its keys each time
it lets the card go. gpg's agent would then open the card, which ends the PIN's session. fnox by
hand takes your shell's `SSH_AUTH_SOCK`. Where that names gpg's agent, each value may ask for the
PIN.

## Limits

- Each decrypt asks for the Nano and a touch, and each fnox process for its PIN once.
- A change's commit is signed by a card, which asks for its OpenPGP PIN, another than the age
  identity's, and a touch ([The signing key](../git/README.md#the-signing-key)). ws says so before
  it commits. A refused one pushes nothing: run the command again.
- Neither tool's publisher lists a checksum, so the lock holds GitHub's digest of each file.
- fnox's pin names mise's `github` backend. The registry's default asks GitHub's API for the release
  unauthenticated, and a CI runner meets the API's limit there.
- A host's hostname serves as its profile, its label and its deploy key's title, so it must be one
  DNS label. `nano`, `backup`, `fleet`, `local` and `default` are refused, as fnox or ws takes each.
- gh's login adds the deploy keys, and needs admin on the repository. Where that login is revoked,
  GitHub deletes every deploy key it added, and each host's fetch fails until add runs again.
- Each command looks for an open pull request once, as it starts, so two that start together both go
  on. Run one command of the secrets at a time.
- A removed host keeps the fleet key, which opens the shared values that are set after it too, until
  a new fleet key replaces it.

### How a change lands

ws changes the secrets' repository by a pull request from a temporary clone, as its ruleset on
`main` refuses a push and requires its checks. It merges the pull request once the checks pass.
A failed check or a wait of 15 minutes stops it, and leaves the pull request open.

While any pull request of a branch `ws/*` is open there, add, remove, init and enroll refuse, and
name it. So a change that is stuck for one host holds up work on another. Merge it once its checks
pass, or close it, then go on:

- add, init and enroll: run the command again. Where init's first pull request was closed, the next
  run makes a new backup, so throw the old line away.
- remove: run it again, or give it `--skip-secrets` and do by hand what it prints.

No value, age identity's secret or backup's line enters an argument, a file or an error. The fleet
key's identity enters `fleet.age` alone, sealed.

## See also

- [The server's secrets](../../../ubuntu/roles/secrets/README.md): the repository's files and
  recipients, and the host's fetch.
