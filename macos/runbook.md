# The Mac's runbook

The steps a person takes to set up a Mac with Apple silicon, and the Mac's tasks for the servers
it works on, in this order. Each step is done once the check beside it holds. `ws macos setup`
sets up the Mac's end ([The Mac](README.md#setup)), and a new server takes
[the README's steps](../README.md#a-new-server).

## Use

### Before the erase

Before you erase a Mac that worked on the servers, take off it what it alone holds:

1. Push or copy off the work that no remote holds. In each clone, `git status --short`,
   `git stash list` and `git log --oneline --branches --not --remotes` must each print nothing. A
   directory that is no clone goes by a copy.
2. Copy the local list of words, `~/.config/ws/forbidden-words`, where no other machine has it.
3. Copy the servers' values, `/etc/ws/servers`, as this Mac alone holds them
   ([The Mac's values](values/README.md)). DIR is a directory outside this Mac, as on a USB stick:

   ```sh
   tar -czf DIR/ws-servers.tgz -C /etc/ws servers
   tar -tzf DIR/ws-servers.tgz
   ```

   The second command must list a `values.yml` for each server. The file holds the servers'
   addresses, so keep it out of every public place.
4. Have a second factor for GitHub, Tailscale, Cloudflare and Apple outside this Mac. From another
   device, log in to each. Open the password manager there too: it holds the secrets' backup line and
   each host's TPM lockout, or a paper does.
5. At <https://github.com/settings/keys>, delete the authentication key and the signing key that are
   titled with this Mac's name. ws adds the cards' signing keys and deletes none. Commits that GitHub
   verified by the deleted one stay verified.

### Tools

Run `install.sh` through sudo, by the three lines of
[Install](../.github/workflows/release.md#install). It installs ws alone, checked against the
release's SHA-256, as `/usr/local/bin/ws`. Where it refuses a `/usr/local` that another user owns or
may write, it names the chown to run.

### The bootstrap

The first run writes the preferences and stops at Tailscale, and the second installs the apps. So take
these in order:

1. Log in at the console first, as gpg's agent loads into that session.
2. Run `ws macos setup` as the user, not as root. It asks sudo for what root's paths need.
   Where the command line tools are missing, it opens Apple's dialog and waits for them. It logs
   gh in ([GitHub](#github)), then must stop at Tailscale's login, which is by hand. Where it stops
   before that, its error says what to mend: run it again.
3. Log out and in again, before any app opens. The Dock, Finder, menu bar, sounds and keyboard read
   their preferences at a login.
4. Log Tailscale in, by [its steps](#tailscale) 1 and 2.
5. After an erase, put the servers' values back, from the copy of
   [Before the erase](#before-the-erase):

   ```sh
   sudo mkdir -p /etc/ws
   sudo tar -xzf DIR/ws-servers.tgz -C /etc/ws
   ls /etc/ws/servers
   ws macos values check
   ```

   `ls` must name each server, and the check must exit 0. With no copy, write each server's file by
   hand, with the `WS_SLOT` of the host's own `/etc/ws/values.yml`
   ([The server's file](values/README.md#the-servers-file)).
6. Run `ws macos setup` again: it must exit 0. Where an app's install fails, run it once more.
7. Reboot, as Logi's installer asks.
8. Run `ws macos setup --plan`: it must exit 0, as a run then changes nothing and asks no password.
9. For each server put back, trust its host's key again ([A host's key](#a-hosts-key)).
10. Once the Mac has a server, plug the YubiKey in and run `ws macos doctor`: it must exit 0. Run it
    again whenever something is off ([The doctor](README.md#the-doctor)).

### GitHub

`ws macos setup` logs gh in and keeps each card's key among the account's signing keys
([The keys on GitHub](roles/git/README.md#the-keys-on-github)). Run it in a terminal.

1. At the first run, gh prints a one-time code, and Enter opens the browser. Log in there with
   the maintainer's account, and grant gh's scopes with `workflow` and `admin:ssh_signing_key`.
   Setup waits for the login, and a run after a failed one asks again.
2. Setup then adds the key of each card of `WS_KEYS` as a signing key, titled by the card's name.
3. `ws macos setup --plan` exits 0 once each is on GitHub. It asks GitHub, and fails where GitHub
   gives no answer.

No server reads a login key from GitHub, as root takes the keys of `WS_KEYS` alone
([SSH](../ubuntu/roles/security/README.md#ssh)). So an account that still holds a Mac's own keys loses
them, by step 5 of [Before the erase](#before-the-erase). On a Mac that was not erased, whose gh login
predates the cards, run `gh auth refresh --remove-scopes admin:public_key`, as setup's own refresh
keeps that scope. `gh auth status` must then list no `admin:public_key`.

### The YubiKey

The YubiKey's OpenPGP authentication key logs in to each server and signs each commit of the Mac's
([A YubiKey](roles/ssh/README.md#a-yubikey)). Take steps 1 to 3 after [the bootstrap](#the-bootstrap),
which installs gpg and ykman, and before [a new server](../README.md#a-new-server).

1. Where the card holds no Ed25519 authentication key, make its keys anew. The reset deletes the
   card's three OpenPGP keys for good, and what was encrypted to them stays unreadable. It leaves PIV
   and FIDO alone. The old key then logs in nowhere.
   1. Run `ykman openpgp reset`, then set the PIN and the Admin PIN by `gpg --change-pin`. The reset
      gives `123456` and `12345678`.
   2. Run `gpg --card-edit`, and in it `admin`, then `key-attr` with ECC and Curve 25519 for each
      key, then `generate` with no off-card backup.
2. Run `ykman openpgp keys set-touch aut cached`, which asks for the Admin PIN. A touch then holds
   for 15 s, so that one serves logins that follow each other. A reset turns the touch off.
3. Run `ws macos ssh card`, which must print `yubikey-5c-nano`. Where it finds no card with the
   YubiKey plugged in, the card's key is not the one in `WS_KEYS`. Print the key, and leave out its
   comment, `cardno:` and the card's serial number:

   ```sh
   SSH_AUTH_SOCK=$(gpgconf --list-dirs agent-ssh-socket) ssh-add -L
   ```

   Put it in the old one's place in ws's own list,
   [loginkeys](../internal/loginkeys/loginkeys.go), by a release, and run `ws update` on the Mac and
   on each host. On a host whose values hold a list of their own, change it there, and keep every
   other key ([SSH](../ubuntu/roles/security/README.md#ssh)). Log in to a host for it by the iPad or
   at its console.
4. Once a server is added, run `ssh -o ControlPath=none host.NAME` in a terminal. The option makes a
   login of its own, as a live connection would answer with no key. Within 60 s, type the PIN in
   pinward's dialog, with "Keep this PIN on this Mac" checked where Touch ID is to give it from then
   on. Then touch the YubiKey, whose light alone says that it waits
   ([The PIN's prompt](roles/devtools/README.md#the-pins-prompt)).

Where the YubiKey is lost, take [its own page's steps](lost-yubikey.md) the same day.

Run `pinward forget` before you change the card's PIN, as a stored one costs a try. Three wrong PINs
block the PIN. Run `gpg --change-pin` and choose `unblock PIN`, which takes the Admin PIN and sets a
new PIN. After three wrong Admin PINs, only step 1's reset is left.

### The secrets

1. Once, create the secrets' repository as a private repository, with its README, license and
   `check` workflow, whose jobs `values` and `gitleaks` its ruleset on `main` requires.
2. With the Nano plugged in, run `ws macos secrets init`. Where the Nano holds no age identity, it
   asks for the Nano's PIN and a touch. It prints the backup key's secret line once: keep it on
   paper or in a password manager, then press Enter
   ([ws macos secrets init](roles/secrets/README.md#ws-macos-secrets-init)).
3. Run it again once `/opt/ws` moves to a release that declares a new input. Until then, a
   server's run of that release fails before any change, and names the input.
4. To set a value, such as `WS_GITHUB_APP_PRIVATE_KEY`, clone the repository by `gh repo clone`,
   and switch to a new branch in the clone. Run `fnox set NAME --provider age` for a value that
   every host shares, or `fnox -P HOSTNAME set NAME --provider host` for one host's. A guest has no
   profile: a value that it reads is shared, or sits in its host's profile. Give the value on
   standard input, never as an argument:
   a PEM goes whole, by `< key.pem`. Where the line then holds a `default` beside the value, take the
   `default` out, as a host refuses the pair
   ([References](../ubuntu/roles/secrets/README.md#references)).
5. Commit the changed file, signed, push the branch and open a pull request by `gh pr create`. Once
   `values` and `gitleaks` pass, merge it by `gh pr merge --merge --delete-branch`.
6. For each host whose profile or guests read the value, run `ws macos servers enroll --server
   NAME`, or wait for the host's hourly fetch
   ([The task](../ubuntu/roles/secrets/README.md#the-task)).

### A host's key

`ws macos servers enroll` and `ws macos secrets add NAME` trust the host's key themselves, once you
compare the fingerprint they print with the host's console. ssh refuses a host whose key it lacks,
and never asks. A guest's key is trusted at its first login ([Login](#login)). To trust a host's
key by hand:

1. Read its key with `ssh-keyscan -t ed25519 -p PORT ADDRESS`, at the server's `WS_PUBLIC_ADDRESS`
   and `WS_PUBLIC_SSH_PORT`.
2. At the host's console, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` prints its
   fingerprint. Compare it with the scan's, from `ssh-keygen -lf -`.
3. Where they match, append the scan's line to `~/.ssh/known_hosts`, with `host.NAME`, NAME the
   server's name, in place of the scan's first field.

### Login

1. Run `ssh host.NAME` for the host, which reaches its public address and port until the tailnet
   answers ([ssh's hosts](roles/ssh/README.md#sshs-hosts)). It logs in as root by the
   YubiKey's key, which the host's `WS_KEYS` names. Where neither answers, a host on the LAN takes
   `ssh -o HostName=NAME.local -p 22 host.NAME`, as `host.NAME`'s port is the router's
   ([The host's name](../ubuntu/roles/base/README.md#the-hosts-name)).
2. Run `ssh NAME` for the guest `main`, and `ssh GUEST.NAME` for another guest, through the host.
   A guest's first login asks to trust its key, which ssh files under `main.NAME` or `GUEST.NAME`.
   A later session rides the first one's login, and waits for one under way
   ([One login to a machine](roles/ssh/README.md#one-login-to-a-machine)). A guest's login that fails
   may hide its host's cause: `ssh host.NAME true` shows it.
3. Where ssh names another host key, as a new machine that reuses the name gives, drop the old one
   with `ssh-keygen -R host.NAME` or `ssh-keygen -R GUEST.NAME`. Then trust the host's new one
   ([A host's key](#a-hosts-key)).

### Tailscale

The first `ws macos setup` installs Tailscale's app and fails at its unit, as the login is by hand.
The units after it wait for the second run ([The bootstrap](#the-bootstrap)).

1. Open Tailscale from Applications. Allow its network extension and the VPN configuration where
   macOS asks, and log in to the tailnet in the menu bar.
2. In the tailnet's console, turn key expiry off for the Mac and the iPad: each would ask for a
   login again every 180 days.
3. Run `ws macos setup` again. `ws macos tailscale set --check` must exit 0
   ([Tailscale](roles/tailscale/README.md#the-node)).
4. On the iPad, install Tailscale from the App Store and log in to the same tailnet.

### claude

Run `ssh -t NAME claude auth login` for the guest `main`, or
`ssh -t GUEST.NAME claude auth login` for another, and open the address it shows in the Mac's
browser.

### Rex

After [Tailscale](#tailscale), with `ssh NAME` working
([rex](roles/rex/README.md#the-keys)):

1. Open `/Applications/Rex.app`. For each guest, choose **Add Remote Host…** and enter
   `ssh://NAME` for `main`, NAME the server's name, or `ssh://GUEST.NAME` for another. Add no
   `host.NAME`, add none by `rex hosts`, and leave Rex's Tailscale off
   ([The hosts](roles/rex/README.md#the-hosts)).
2. In Settings › Terminal › Typography, pick JetBrainsMono Nerd Font Mono as the terminal font.
   In Settings › Terminal › Keyboard, set the Option key to Alt: Fresh's Alt keys and fzf's Alt+C
   need it.
3. In Settings › Notifications › Program Activity, turn on Show system notifications. Allow Rex's
   notifications where macOS asks, or in System Settings › Notifications › Rex.
4. Open a tab on a guest: it must show a shell there. Press `ctrl+cmd+n` in it: a new session
   starts claude in a fork. After a run that changed ws's module, quit and open the app first.

### The iPad

Rex's iPad app reaches a host by the tailnet or by its public address, and its guests by the tailnet,
with its own key ([The iPad's app](roles/rex/README.md#the-ipads-app)). Root takes that key from
`WS_KEYS`, as `rex-ipad` ([SSH](../ubuntu/roles/security/README.md#ssh)). With the YubiKey lost, no
other key logs in, so prove it on the cloud VM, before the home server.

1. Install Rex from the App Store, and Tailscale by [its step](#tailscale).
2. Make the app's ssh key, which it keeps in the iPad's Secure Enclave. Where its public key is not
   the one that `rex-ipad` names, change that entry of ws's own list,
   [loginkeys](../internal/loginkeys/loginkeys.go), by a release and `ws update` on each host. On a
   host whose values hold a list of their own, change it there, keep every other key, and run
   `ws ubuntu host setup`.
3. Add a server in the app for the host: `ssh://root@ADDRESS`, ADDRESS the host's tailnet
   address, which Tailscale's app lists under the server's name. At its first login, compare its
   key with the host's console ([A host's key](#a-hosts-key)). The Mac's app adds no host, but the
   iPad has no other way to the host's shell. The login must show a shell. A host runs no Rex
   server, so this session goes untried ([Rex's limits](roles/rex/README.md#limits)).
4. Add a server for the host's public path: `ssh://root@PUBLIC:PORT`, the host's `WS_PUBLIC_ADDRESS`
   and `WS_PUBLIC_SSH_PORT`. Turn Tailscale off on the iPad: the login must show a shell by it too,
   with the same host key. Turn Tailscale on again.
5. Add a server for each guest: `ssh://root@10.99.H.G`, its address in the host's slot H
   ([The host's slot](../ubuntu/roles/incus/README.md#the-hosts-slot)). On the host,
   `ws ubuntu host guests list` prints each guest's address. With Tailscale on, the login must
   show a shell there.
6. For a session that runs claude in a fork, run `rex do ws_forked_claude` in a guest's shell. With
   no `-b`, it names no pane, so claude starts in root's home, not in the pane's directory as the
   Mac app's `ctrl+cmd+n` does.
7. Once steps 3 to 5 have passed, take "untried" out of step 3 and of the lines of
   [Rex's page](roles/rex/README.md#the-ipads-app) on these logins, by a pull request.

Where a login fails, `journalctl -u ssh` on the host says why: a key that root lacks, or an address
that fail2ban holds for an hour ([SSH's limits](../ubuntu/roles/security/README.md#limits)).

### What stays by hand

- With Secure Boot on, where the kernel refuses the fans' driver, DKMS's key, enrolled at the
  host's console ([Secure Boot](../ubuntu/roles/fans/README.md#secure-boot)).
- macOS's grant of the local network to an app.
- gh's login in the browser, at the first run of setup ([GitHub](#github)).
- A log out after the first run and a reboot after the second, by [the order](#the-bootstrap).
- Apple's sign-in, the language and region, FileVault, the apps' licences and the privacy
  permissions that an app asks for.
- The menu bar's order and the apps' switches in it
  ([The menu bar](roles/desktop/README.md#the-menu-bar)), Translate for Safari, and Logi's and
  Safari's settings.
- The YubiKey's keys, PINs and touch, by [its steps](#the-yubikey), and gpg's other keys
  ([devtools](roles/devtools/README.md)).
- The screen saver, Macintosh, in System Settings › Screen Saver. macOS keeps the choice in a
  file that Apple documents nowhere, so no unit sets it.
- Tailscale's login, key expiry and the iPad's app, by [its step](#tailscale).
- The remote network's VPN, until a host relays it
  ([The relay](../ubuntu/roles/ikeward/README.md#the-relay)). Keep its profile and password off the
  Mac, as a wipe deletes both. Install the profile in System Settings › VPN, and remove it once the
  relay answers.
- `colima start`, as the machine's size and its start at login are the user's
  ([docker](roles/docker/README.md)).
- Rex's hosts, its font, its Option key and its notifications, by [its steps](#rex).
- Rex's iPad app, its key in `WS_KEYS` and its servers, by [its steps](#the-ipad).
- A server's removal, and the cloud VM's end once the home server stands
  ([The cloud VM's end](values/README.md#the-cloud-vms-end)).
- The upgrades: setup installs each cask and formula at its latest and never upgrades it.
  `ws macos upgrade` does, as the user, once for the formulae and once for the casks. It runs no
  unit of ws's, and a cask may ask a password or quit its app. A cask that updates itself is left
  to itself. mise's tools move by a pin's bump, with ws's next release.

## Limits

- Setup removes nothing that no role sets up: remove such a tool or app by hand.
- A failure in the apps' env leaves ws's units set up, and fails setup, as mise ends a run at its
  first failed step ([The apps' env](roles/frame/README.md#the-apps-env)).
- A new cloud VM faces the internet, past its provider's firewall, until its first boot loads
  ufw's rules.

## See also

- [The Mac](README.md) and [the server's runbook](../ubuntu/runbook.md)
- [Update](../.github/workflows/release.md#update), for `ws update`
