# The Mac's runbook

The steps a person takes to set up a Mac with Apple silicon and the servers it works on, in this
order. Each step is done once the check beside it holds. `ws macos setup` sets up the Mac's end
([The Mac](README.md#setup)).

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

### Answers

`ws macos servers add NAME` writes the server's file on the Mac, `/etc/ws/servers/NAME/values.yml`,
and the answers that set up its host ([The server's file](values/README.md#the-servers-file)). It
takes the smallest slot that no other server holds, and asks root's console password twice. A
guest of a host needs no file: the Mac reaches it through its host.

1. For a machine that the installer sets up, erase a USB stick as MS-DOS (FAT) named `CIDATA`, and
   run `ws macos servers add NAME --volume /Volumes/CIDATA`
   ([A new server](../ubuntu/runbook.md#a-new-server-from-the-installer)).
2. For a cloud VM, reserve its address at the provider first, and run
   `ws macos servers add NAME --target cloud --address ADDRESS`. Add `--port PORT` where its SSH
   port is not 22, and `--pool-source DEV` for the device that its pool takes. Paste the
   cloud-config that it prints into the provider's form.
3. For a reinstall or a lost stick, pass `--rewrite` too. It keeps the server's slot, and the
   file's keys of the cable and the VPN.
4. Set the rest that differs from its default in the file, as root, through sudo.

### GitHub

1. Run `gh auth login --scopes write:public_key,write:ssh_signing_key,admin:ssh_signing_key`.
   `ws macos servers enroll` adds a guest's signing key by them, and `servers remove` deletes it.
2. Add the key for ws with `gh ssh-key add ~/.ssh/ws-auth.pub`.
3. Add git's signing key with `gh ssh-key add --type signing ~/.ssh/ws-sign.pub`, titled with the
   Mac's name ([The signing key](roles/git/README.md#the-signing-key)).

Take this step before [the server's runbook](../ubuntu/runbook.md): root on a server takes the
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

### ws's host key

A guest needs none on the Mac, as its host keeps its secrets. Read the host's:

1. Read its key with `ssh-keyscan -t ed25519 NAME.local`, NAME being the host's name, or with the
   router's name and port off the LAN.
2. At the host's console, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` prints its
   fingerprint. Compare it with the scan's, from `ssh-keygen -lf -`.
3. Where they match, append the scan's line to `~/.ssh/known_hosts`, with `host.NAME`, NAME the
   server's name, in place of the scan's first field.

### Login

1. Run `ssh host.NAME` for the host, which reaches `NAME.local` until the tailnet answers
   ([The host's name](../ubuntu/roles/base/README.md#the-hosts-name)). It logs in as root by the
   Mac's key.
2. Run `ssh NAME` for the guest `main`, and `ssh GUEST.NAME` for another guest, through the host.
   A guest's first login asks to trust its key, which ssh files under `main.NAME` or `GUEST.NAME`.
3. Where ssh names another host key, as a new machine that reuses the name gives, drop the old one
   with `ssh-keygen -R host.NAME` or `ssh-keygen -R GUEST.NAME`.

### ws on ws

1. At the host, write the values that differ from their defaults, as
   [the server's runbook](../ubuntu/runbook.md) says. A guest's go in its own values on its host.
2. Run `install.sh` by the three lines of [Install](../.github/workflows/release.md#install), and
   then `ws ubuntu host setup`. Check ws with `ws version`.
3. Set the guests up through the host
   ([The guests of a host](../ubuntu/runbook.md#the-guests-of-a-host)).
4. Where the host has a profile, run `ws macos secrets add HOST --address ADDRESS`, with
   `--port PORT` off the LAN, once [The secrets](#the-secrets) has run `init`. Compare the secrets
   key's line it shows with the last line of the host's setup
   ([ws macos secrets add](roles/secrets/README.md#ws-macos-secrets-add)).
5. Run `ws macos servers enroll --server NAME`. It asks for the Nano's PIN and a touch, then starts
   the host's setup with the secrets and shows its journal. A first run takes 20 to 40 minutes, and
   goes on where ssh drops
   ([ws macos servers enroll](roles/secrets/README.md#ws-macos-servers-enroll)).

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

Run `ssh -t NAME claude auth login` for the guest `main`, or `ssh -t GUEST.NAME` for another, and
open the address it shows in the Mac's browser.

### Signing key

Add the server's signing key in `@zadykian`'s settings on GitHub, as a signing key
([Signing](../ubuntu/roles/git/README.md#signing)). GitHub then shows a commit that ws signs as
verified under the maintainer.

### Rex

After [Tailscale](#tailscale), with `ssh NAME` working
([rex](roles/rex/README.md#the-keys)):

1. Open `/Applications/Rex.app`. For each guest, choose **Add Remote Host…** and enter
   `ssh://NAME` for `main`, NAME the server's name, or `ssh://GUEST.NAME` for another. Add no
   `host.NAME`, add none by `rex hosts`, and leave Rex's Tailscale off
   ([The hosts](roles/rex/README.md#the-hosts)).
2. In Settings › Terminal › Typography, pick JetBrainsMono Nerd Font Mono as the terminal font.
   In Settings › Terminal › Keyboard, set the Option key to Alt: Fresh's Alt keys need it.
3. In Settings › Notifications › Program Activity, turn on Show system notifications. Allow Rex's
   notifications where macOS asks, or in System Settings › Notifications › Rex.
4. Open a tab on a guest: it must show a shell there. Press `ctrl+cmd+n` in it: a new session
   starts claude in a fork. After a run that changed ws's module, quit and open the app first.

### ikeward

Skip it where no server's secrets hold ikeward's profile. Run each command as the user, which asks
sudo ([ikeward](roles/ikeward/README.md)).

1. Write `WS_IKEWARD_DNS`, `WS_IKEWARD_DOMAINS` and `WS_IKEWARD_FLOORS` in that server's file, as
   root, from its profile ([The VPN's keys](values/README.md#the-vpns-keys)).
2. Run `ws macos ikeward install`. The Nano asks its PIN and a touch for each of its reads.
3. Run `ws macos ikeward on`.
4. Ping an address of the floors, as `WS_IKEWARD_DNS`. `ws macos ikeward status` must exit 0.
5. Run `ws macos ikeward off`. `ws macos ikeward status` must exit 5.

To change the keys later, run `off`, then `install`, then `on`: install refuses while the VPN is on.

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
- git's signing key on GitHub, and ws's in `@zadykian`'s settings, which no run adds.
- A log out after the first run, before any app opens, and a reboot. The Dock, Finder, sounds and
  keyboard read their preferences at the next log out, and Logi's installer asks a reboot.
- Apple's sign-in, the language and region, FileVault, the apps' licences and the privacy
  permissions that an app asks for.
- The menu bar, Translate for Safari, and Logi's and Safari's settings.
- GPG's and the YubiKey's keys ([devtools](roles/devtools/README.md)).
- The screen saver, Macintosh, in System Settings › Screen Saver. macOS keeps the choice in a
  file that Apple documents nowhere, so no unit sets it.
- Tailscale's login, key expiry and the iPad's app, by [its step](#tailscale).
- ikeward's profile and its start, by [its step](#ikeward).
- `colima start`, as the machine's size and its start at login are the user's
  ([docker](roles/docker/README.md)).
- Rex's hosts, its font, its Option key and its notifications, by [its steps](#rex).
- The upgrades: setup installs each cask and formula at its latest and never upgrades it.
  `mise -C /opt/ws/macos -E ws,apps bootstrap packages upgrade` does, as the user. A cask that
  updates itself is left to itself.

## Limits

- Setup removes nothing that no role sets up: remove such a tool or app by hand.
- A failure in the apps' env leaves ws's units set up, and fails setup, as mise ends a run at its
  first failed step ([The apps' env](roles/frame/README.md#the-apps-env)).
- A new host faces the internet until its `security` role runs.

## See also

- [The Mac](README.md) and [the server's runbook](../ubuntu/runbook.md)
- [Update](../.github/workflows/release.md#update), for `ws update`
