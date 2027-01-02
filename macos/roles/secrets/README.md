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

`ws macos servers enroll NAME` sets a new server up, gives GitHub its deploy key, sends it the
fleet key, and runs its setup under the secrets. Then it gives GitHub the guests' signing keys, and
runs the Mac's bootstrap, which writes the host's address on the tailnet to ssh's config. It needs:

- a terminal with the Nano, whose touch comes before the long waits, and the host's console, to
  compare a new host key's fingerprint;
- gh's login, with admin on the secrets' repository and the scope `admin:ssh_signing_key`
  ([GitHub](../../runbook.md#github));
- no open change of the secrets ([How a change lands](#how-a-change-lands));
- the tailnet's key in the secrets. An empty `WS_TAILSCALE_AUTHKEY` fails enroll, as the host then
  joins no tailnet: set it ([The tailnet](../../../ubuntu/runbook.md#the-tailnet)) and enroll again.
  So a host with the public path alone cannot be enrolled;
- you, 30 to 55 minutes in on a new host, as the Mac's bootstrap asks for sudo's password. It applies
  every other unit of the Mac too. On a reinstall, enroll also asks 8 to 14 minutes in, before it
  replaces the old deploy key, and the long setup waits for the answer. At its end it asks before it
  deletes the guests' old signing keys.

After any failure, mend what the output names and enroll again:

- Both of the host's setups are systemd's there, so a dropped ssh or a Ctrl-C leaves a run going, and
  the next enroll joins it.
- An enroll whose setup fails, or whose ssh drops before the setup ends, adds no guest's signing key.
  The next one that passes adds each.
- After a no to the question about the deploy key, the host gets no fleet key, and so no hourly fetch.
- Where the Mac's bootstrap alone fails, as at a sudo that nobody answers, enroll exits 0 and says so
  at its end: run `ws macos setup`, which finishes it.

Any other empty input leaves its part of the host off, such as the alerts. enroll names each such
part, and its exit does not change. A second run changes nothing but the run.

On a reinstall, enroll drops the old keys of the host and its guests from `~/.ssh/known_hosts`.
[A server's removal](../../values/README.md#a-servers-removal) tells which hashed line stays, and how
to drop it.

### ws macos servers remove

`ws macos servers remove NAME` gives the fleet a new key, as the removed host keeps the old one. Then
it deletes the host's deploy key and its guests' signing keys at GitHub, and last the Mac's files of
the server. It asks the host nothing, so a dead one goes too. It needs the Nano, a card's PIN and
touch for the commit, gh's login as enroll does, and no open change of the secrets. Without gh's
scope, it names each signing key to delete by hand.

- A failure before the Mac's files go leaves them whole: run it again. Each run, a rerun
  too, makes a new fleet key.
- Where the network, gh's login or the Nano cannot serve, `--skip-secrets` leaves the secrets as they
  are. Do by hand what it prints, [a new fleet key](#a-new-fleet-key-by-hand) included.
- A server that took no new key opens no shared value once the change lands: run
  `ws macos servers enroll NAME` for each that remove names.

[A server's removal](../../values/README.md#a-servers-removal) holds the steps around it.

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

A server that goes for good takes the other steps of
[A server's removal](../../values/README.md#a-servers-removal). After a move to another machine, take
none of them: NAME is the new machine by then, and `remove` would act on that one.

### The tools

`make pins` moves fnox and age-plugin-yubikey on
([The pins](../../../.tools/README.md#the-pins)), or you do
([A pin by hand](../../../.tools/README.md#a-pin-by-hand)). fnox's pin is the role's `mise.toml`,
which links the server's [`tools.toml`](../../../internal/fnox/tools.toml), and the plugin's is in
[`mise.macos.toml`](mise.macos.toml). A bump of fnox wants a step of its own
([fnox](../../../ubuntu/roles/secrets/README.md#fnox)).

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
