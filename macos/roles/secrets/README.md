# The secrets on the Mac

The Mac keeps ws's secrets in fnox, in the private secrets' repository. fnox encrypts them to the
YubiKey 5C Nano, to a backup key and to the fleet key, which every host holds. This role installs
fnox and age-plugin-yubikey. `ws macos secrets init` sets the repository up, and
`ws macos secrets set` gives the inputs their values.

## Use

### ws macos secrets init

1. Make the private repository that `WS_SECRETS_REPO` names in `mise.toml`, as
   [the runbook](../../runbook.md#the-secrets) says.
2. Plug the Nano in, and run `ws macos secrets init` as yourself. A Nano with no age identity asks
   for its PIN and a touch.
3. Keep the backup's secret line that it prints, on paper or in a password manager, then press
   Enter. init shows the line once and writes it nowhere. An end of input or a commit that no card
   signs stops it before the push. The next run makes a new backup, so throw the old line away.
4. Run init again at any time after an update of ws that declares a new input. No server waits for
   it, as one counts an input that `fnox.toml` lacks as empty
   ([The task](../../../ubuntu/roles/secrets/README.md#the-task)).

The backup is a plain age key that opens every value where the Nano is lost, as the maintainer owns
one YubiKey alone. By it, a new card takes the Nano's place
([Give the secrets a new card](../../lost-yubikey.md#give-the-secrets-a-new-card)).

init makes the fleet key, an age identity that opens the shared values of `fnox.toml` on every host.
Its identity sits in `fleet.age`, armored and sealed to the Nano and the backup alone, outside fnox.
On a `fnox.toml` that predates the key, init adds its recipient and encrypts each value again, which
takes the Nano's touch, in the same pull request as `fleet.age`. It refuses a recipient `fleet`
whose `fleet.age` is gone: restore the file from the repository's history.

### ws macos secrets set

`ws macos secrets set NAME...` gives each input a new value, all by one pull request:

1. It refuses a name that no role of `/opt/ws` declares, as no host would read it. An input that
   `fnox.toml` lacks is added, so it needs no run of init first.
2. It asks for each value with no echo. Paste it, several lines too, then press Enter. Without a
   terminal it takes one NAME and the whole of standard input, as for a file:

   ```sh
   ws macos secrets set WS_GITHUB_APP_PRIVATE_KEY < key.pem
   ```

   An empty value is refused: turn an optional input off
   [by hand](../../runbook.md#a-change-by-hand). A Ctrl-C up to here leaves nothing done.
3. It lands the change ([How a change lands](#how-a-change-lands)), whose commit takes a card's PIN
   and a touch. A `default` that stood beside the old value goes too.

Each host takes the change at its next hourly fetch, or at once by `ws macos servers enroll NAME`.

### ws macos servers enroll

`ws macos servers enroll NAME` sets a new server up and gives it what the secrets need, at a
terminal with the Nano at hand:

1. It reaches the host by ssh as `host.NAME`, and compares the key that the host offers with the one
   under that name in `~/.ssh/known_hosts`. Where that file holds none, or another, as after a
   reinstall, it prints the offered key's fingerprint: compare it with the host's console, and answer
   `yes`. It then records the key, and drops the older keys of `host.NAME` and of its guests. Any
   other answer changes nothing and stops enroll.
   - It leaves a hashed line of a guest other than `main` and `review`: drop it by
     `ssh-keygen -R GUEST.NAME`.
   - Where `known_hosts` is a link, it drops nothing, and stops with the lines to delete and to
     append there.
   - Where the host gives no key to the scan, it says so, and goes on with the one that
     `known_hosts` holds.
2. It opens `fleet.age` by the Nano's touch. It refuses while any change of the secrets waits
   ([How a change lands](#how-a-change-lands)), and a fleet key that is not `fnox.toml`'s recipient
   `fleet` ([A new fleet key by hand](#a-new-fleet-key-by-hand)).
3. It waits for the first boot's cloud-init to end, whose last step on a cloud VM fetches ws. Where
   the boot left no ws, it stops with the log and the command that runs those steps again. Then it
   refuses a host whose hostname is not NAME: run `hostnamectl hostname NAME` on the host, and enroll
   again.
4. Where the host has no `/var/lib/ws/secrets`, it runs the first setup, which takes 8 to 14 minutes:
   it starts `ws-first-setup.service` and shows its journal. That setup makes the host's keys, its pool
   and the guests `main` and `review`.
5. It registers the host's deploy key, titled NAME and read-only, by gh's admin rights. It asks
   first where that title holds another key, or another title holds the host's.
6. It sends the fleet's identity on the standard input of `ws ubuntu host secrets-key fleet`
   there, which starts the host's hourly fetch. So after a no at step 5 the host gets no fleet key.
7. It starts `ws-secrets-fetch.service`, the setup under the secrets, and shows its journal.
8. After a run that passes, it adds each guest's signing key that the maintainer's account lacks,
   titled `GUEST@NAME`, by gh's scope `write:ssh_signing_key`. Then it reads the host's list of the
   empty inputs that leave a part off
   ([The task](../../../ubuntu/roles/secrets/README.md#the-task)). A run that found nothing moved
   keeps that list, so a second enroll reads it too. After a run that fails or a lost ssh, enroll
   does neither, and an enroll once the run ends does both.
9. After a run that passes, it runs the Mac's bootstrap, also where step 8 failed. The host
   joined the tailnet in that run, and the bootstrap writes its address there to ssh's config, which
   is root's. So on a new host sudo asks for the password 30 to 55 minutes in. The bootstrap applies
   every other unit of the Mac too.
10. Where step 8 read and added every key, it lists each key titled `GUEST@NAME` that no guest's
    `sign.pub` on the host holds, as of a guest that a reinstall made anew. On `yes` it deletes them
    by gh's scope `admin:ssh_signing_key`. Push the commits of each guest and its forks first:
    GitHub verifies a commit at its push, so an unpushed one of an old key would count as
    unverified. On any other answer, or with no terminal or scope, it prints each key to delete by
    hand.
11. It prints a line for each part of the host that an empty input leaves off, such as the alerts.
    After them, a line says whether ssh tries the tailnet first or has the public path alone. The
    Mac's tailnet lists no node of a host that never joined, and none at all while the Mac's own app
    is off or logged out.

Enroll fails where either run does, and its error names the unit. Both are systemd's: a dropped ssh
or a Ctrl-C leaves a run going, and the next enroll joins it. After any failure, mend what the
output names and enroll again. A first setup that passed runs again only where the host rebooted
before it held the secrets, and changes nothing then.

The exit is the result of the host's runs, of the signing keys and of the tailnet's key. An empty
`WS_TAILSCALE_AUTHKEY` fails enroll, as the host then joins no tailnet: set it
([The tailnet](../../../ubuntu/runbook.md#the-tailnet)) and enroll again. So a host for the public
path alone cannot be enrolled. Any other part that stays off changes no exit, and neither does an old
signing key that stays.

Where the Mac's bootstrap alone fails, as at a sudo that nobody answers, enroll exits 0 and its last
line says so: run `ws macos setup`, which finishes it.

A second run changes nothing but the run.

### ws macos servers remove

`ws macos servers remove NAME` gives the fleet a new key, and deletes the host's deploy key and its
guests' signing keys, titled `GUEST@NAME`, before it touches the Mac's files. Without gh's scope
`admin:ssh_signing_key`, it names each signing key to delete by hand. A failure stops it with the
Mac's files of the server whole: run it again. Past the secrets it ends the Mac's ssh connections to
the server ([One login to a machine](../ssh/README.md#one-login-to-a-machine)). It asks the host
nothing, and finds the deploy key by the title NAME, so a dead host's goes too. `--skip-secrets`
leaves the secrets where the network, gh's login or the Nano cannot serve. Each removal ends by
naming the host's node of the tailnet and its public record, which no command deletes.

The removed host keeps the fleet key, so remove gives the fleet a new one:

1. It refuses while any change of the secrets waits ([How a change lands](#how-a-change-lands)).
2. It lists the deploy keys, which takes gh's admin rights.
3. It opens `fleet.age` by the Nano's touch, seals a new key in its place, makes it `fnox.toml`'s
   recipient `fleet`, and encrypts its values again. A refusal up to here leaves nothing done.
4. It sends the new key beside the old to each server left, as enroll does. It asks nothing: ssh
   reaches a `host.NAME` that known_hosts holds alone.
5. It lands the change, whose commit takes a card's PIN and a touch. Then it deletes the deploy key
   and the signing keys.

Each run makes a new fleet key, a rerun too, as nothing records which key the removed host holds.

A server that took no key opens no shared value once the change lands. remove prints
`ws macos servers enroll NAME` for each, also where a later step fails. It prints none
where no pull request opened, as the old key stays.

### A new fleet key by hand

`--skip-secrets` and a Mac with no fnox key leave the removed host with the fleet key. So does a
removal that fails before its change lands, which a rerun finishes. Without that rerun, two ways
give the fleet a new key:

- The next `ws macos servers remove` of another server, which makes a new key as above.
- Drop the recipient `fleet` from `fnox.toml` by a pull request
  ([A change by hand](../../runbook.md#a-change-by-hand)). Then
  `ws macos secrets init` makes a new fleet key, encrypts the shared values again, and lands them.
  Then run `ws macos servers enroll NAME` for each server.

Where `fleet.age` holds another key than the recipient `fleet`, enroll and remove refuse it, and the
second way alone mends it.

### After remove

A removed host keeps what it opened: the old fleet key, its clone of the secrets, and what its setup
sealed. Where the host may be lost to another, make each value that it opened anew:

1. Make each value of `fnox.toml` anew at its source, such as a token at GitHub, and set it by
   [`ws macos secrets set NAME`](#ws-macos-secrets-set). The VPN's is a new
   client at its server ([The fleet's VPN](../../../ubuntu/roles/ikeward/README.md#the-fleets-vpn)).
2. Run `ws macos servers enroll NAME` for each server left, so that its setup seals the new
   values, or wait for its hourly fetch. Then revoke the old ones.
3. Where no host takes the name again, delete the host's public record, `*.NAME`, at Cloudflare
   ([The record](../../../ubuntu/roles/caddy/README.md#the-record)). A host that still runs may
   write it again until the old DNS token is revoked, at step 2.
4. In Tailscale's console, on the Machines page, delete the host's node. A node under a tag never
   expires, so a lost host stays on the tailnet until then.
5. At home, delete the router's rules for the host: its port forward, its masquerade and its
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
- A terminal that marks no paste ends a value at its first line, and cuts that line at 4,096
  characters. Give such a value by standard input.
- A change's commit is signed by a card, which asks for its OpenPGP PIN, another than the age
  identity's, and a touch ([The signing key](../git/README.md#the-signing-key)). ws says so before
  it commits. A refused one pushes nothing: run the command again.
- Neither tool's publisher lists a checksum, so the lock holds GitHub's digest of each file.
- fnox's pin names mise's `github` backend. The registry's default asks GitHub's API for the release
  unauthenticated, and a CI runner meets the API's limit there.
- A host's hostname is its server's NAME, as the Mac finds the host's deploy key and its node of the
  tailnet by that name.
- gh's login adds the deploy keys, and needs admin on the repository. Where that login is revoked,
  GitHub deletes every deploy key it added, and each host's fetch fails until enroll runs again.
- Each command looks for an open pull request once, as it starts, so two that start together both go
  on. Run one command of the secrets at a time.
- A removed host keeps the fleet key, which opens the shared values that are set after it too, until
  a new fleet key replaces it.

### How a change lands

ws changes the secrets' repository by a pull request from a temporary clone, as its ruleset on
`main` refuses a push and requires its checks. It merges the pull request once the checks pass.
A failed check or a wait of 15 minutes stops it, and leaves the pull request open.

While any pull request of a branch `ws/*` is open there, remove, init, set and enroll refuse, and name
it. So a change that is stuck for one host holds up work on another. Merge it once its checks
pass, or close it, then go on:

- init, set and enroll: run the command again. Where init's first pull request was closed, the next
  run makes a new backup, so throw the old line away.
- remove: run it again, or give it `--skip-secrets` and do by hand what it prints.

No value, age identity's secret or backup's line enters an argument, a file or an error. The fleet
key's identity enters `fleet.age` alone, sealed.

## See also

- [The server's secrets](../../../ubuntu/roles/secrets/README.md): the repository's files and
  recipients, and the host's fetch.
