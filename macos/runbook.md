# The Mac's runbook

The steps a person takes to set up a Mac with Apple silicon, and the Mac's tasks for the servers
it works on, in this order. Each step is done once the check beside it holds. `ws macos setup`
sets up the Mac's end ([The Mac](README.md#setup)), and a new server takes
[the README's steps](../README.md#a-new-server).

## Use

### Tools

Run `install.sh` through sudo, by the three lines of
[Install](../.github/workflows/release.md#install). It installs ws alone, checked against the
release's SHA-256, as `/usr/local/bin/ws`. Where it refuses a `/usr/local` that another user owns or
may write, it names the chown to run.

### The bootstrap

1. Log in at the console first, as seward's agent loads into that session.
2. Run `ws macos setup` as the user, not as root. It asks sudo for what root's paths need.
   Where the command line tools are missing, it opens Apple's dialog and waits for them.
3. Run `ws macos setup --plan`: it must exit 0, as a second run changes nothing and asks no
   password.
4. Once a server is added and Tailscale is logged in, run `ws macos doctor`: it must exit 0. Run
   it again whenever something is off ([The doctor](README.md#the-doctor)).

### GitHub

`ws macos setup` logs gh in and keeps seward's two keys on the account
([The keys on GitHub](roles/git/README.md#the-keys-on-github)). Run it in a terminal.

1. At the first run, gh prints a one-time code, and Enter opens the browser. Log in there with
   the maintainer's account, and grant gh's scopes with `workflow`, `admin:public_key` and
   `admin:ssh_signing_key`. Setup waits for the login, and a run after a failed one asks again.
2. Setup then adds `ws-auth.pub` as an authentication key and `ws-sign.pub` as a signing key,
   each titled with the Mac's local name, the key's and an ID of the Mac.
3. `ws macos setup --plan` exits 0 once both are on GitHub. It asks GitHub, and fails where
   GitHub gives no answer.

Take this step before [a new server](../README.md#a-new-server): root on a server takes the
account's keys from GitHub, and nothing copies a key to the server.

### The secrets

1. Once, create the secrets' repository as a private repository, with its README, license and
   `check` workflow, whose jobs `values` and `gitleaks` its ruleset on `main` requires.
2. With the Nano plugged in, run `ws macos secrets init`. Where the Nano holds no age identity, it
   asks for the Nano's PIN and a touch. It prints the backup key's secret line once: keep it on
   paper or in a password manager, then press Enter
   ([ws macos secrets init](roles/secrets/README.md#ws-macos-secrets-init)).
3. Run it again once `/opt/ws` moves to a release that declares a new input. Until then, a
   server's run of that release fails at mise, which finds no value of the input.
4. To set a value, such as `WS_GITHUB_APP_PRIVATE_KEY`, clone the repository by `gh repo clone`,
   and switch to a new branch in the clone. Run `fnox set NAME --provider age` for a value that
   every host shares, or `fnox -P HOSTNAME set NAME --provider host` for one host's. A guest has no
   profile: a value that it reads is shared, or sits in its host's profile. Give the value on
   standard input, never as an argument:
   a PEM goes whole, by `< key.pem`.
5. Commit the changed file, signed, push the branch and open a pull request by `gh pr create`. Once
   `values` and `gitleaks` pass, merge it by `gh pr merge --merge --delete-branch`.
6. For each host whose profile or guests read the value, run `ws macos servers enroll --server
   NAME`, or wait for the host's hourly fetch
   ([The task](../ubuntu/roles/secrets/README.md#the-task)).

### A host's key

`ws macos servers enroll` and `ws macos secrets add NAME` trust the host's key themselves, once you
compare the fingerprint they print with the host's console. A guest's is trusted at its first
login ([Login](#login)). To trust a host's key by hand:

1. Read its key with `ssh-keyscan -t ed25519 -p PORT ADDRESS`, at the host's fallback: `NAME.local`
   at port 22 for a machine on the LAN, a cloud VM's `WS_REMOTE` at `WS_REMOTE_SSH_PORT`.
2. At the host's console, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` prints its
   fingerprint. Compare it with the scan's, from `ssh-keygen -lf -`.
3. Where they match, append the scan's line to `~/.ssh/known_hosts`, with `host.NAME`, NAME the
   server's name, in place of the scan's first field.

### Login

1. Run `ssh host.NAME` for the host, which reaches its fallback until the tailnet answers:
   `NAME.local` for a machine on the LAN, a cloud VM's `WS_REMOTE`
   ([The host's name](../ubuntu/roles/base/README.md#the-hosts-name)). It logs in as root by the
   Mac's key.
2. Run `ssh NAME` for the guest `main`, and `ssh GUEST.NAME` for another guest, through the host.
   A guest's first login asks to trust its key, which ssh files under `main.NAME` or `GUEST.NAME`.
3. Where ssh names another host key, as a new machine that reuses the name gives, drop the old one
   with `ssh-keygen -R host.NAME` or `ssh-keygen -R GUEST.NAME`.

### Tailscale

The first `ws macos setup` installs Tailscale's app and fails at its unit, as the login is by hand.
The units after it wait for the second run.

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

### The VPN

Skip it where the shared secrets hold no `WS_VPN_P12`, or where the Mac's `/etc/ws/values.yml`
sets `WS_VPN: false`. macOS's own client is the Mac's backup way to the VPN's networks, for when
the host or the tailnet is down ([vpn](roles/vpn/README.md)). Run each command as the user, in the
Mac's Terminal.

1. Set the VPN's values in the shared secrets, as
   [the host's VPN](../ubuntu/roles/ikeward/README.md#the-profiles-inputs) says.
2. Run `ws macos vpn install`. The Nano asks its PIN and a touch for each of its five reads.
3. In System Settings › General › Device Management, open the profile and press Install. Give your
   password, then the one-time password that install printed.
4. Run `ws macos vpn on`. Ping `WS_VPN_DNS`: `ws macos vpn status` must exit 0.
5. Run `ws macos vpn off`. `ws macos vpn status` must exit 5.

To change the values later, set them in the secrets and run `install` again: the approval replaces
the profile.

### The cable

Skip it on a cloud host.

1. Dock the Mac. At the host, list the wired ports with their carrier: `ip -br link` and
   `ip -br addr`.
2. Set `WS_CABLE_INTERFACE` at the host, and `WS_CABLE_SERVICE` on the Mac. `networksetup
   -listallnetworkservices` lists the services, and the cable's has a `169.254` address.
3. Run the host's setup, then `ws macos setup`.
4. Ping `10.77.0.1`, the host's end ([The cable](README.md#the-cable)).

### What stays by hand

- With Secure Boot on, where the kernel refuses the fans' driver, DKMS's key, enrolled at the
  host's console ([Secure Boot](../ubuntu/roles/fans/README.md#secure-boot)).
- macOS's grant of the local network to an app.
- gh's login in the browser, at the first run of setup ([GitHub](#github)).
- A log out after the first run, before any app opens, and a reboot. The Dock, Finder, sounds and
  keyboard read their preferences at the next log out, and Logi's installer asks a reboot.
- Apple's sign-in, the language and region, FileVault, the apps' licences and the privacy
  permissions that an app asks for.
- The menu bar, Translate for Safari, and Logi's and Safari's settings.
- GPG's and the YubiKey's keys ([devtools](roles/devtools/README.md)).
- The screen saver, Macintosh, in System Settings › Screen Saver. macOS keeps the choice in a
  file that Apple documents nowhere, so no unit sets it.
- Tailscale's login, key expiry and the iPad's app, by [its step](#tailscale).
- The VPN's profile, its approval and its switch, by [its step](#the-vpn).
- `colima start`, as the machine's size and its start at login are the user's
  ([docker](roles/docker/README.md)).
- Rex's hosts, its font, its Option key and its notifications, by [its steps](#rex).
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
