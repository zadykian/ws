# The server's runbook

The steps a person takes at a server, a host or a guest, in the order a new one needs them. The
Mac's steps are in [its runbook](../macos/runbook.md), and a role's page gives a step's reasons.

## Use

### A new server from the installer

The Mac writes the installer's answers for Ubuntu Server 26.04 ([Answers](../macos/runbook.md#answers)).
The installer takes root's keys from the GitHub account, and the first boot runs the release's
`ws ubuntu host setup`.

1. On the Mac, erase a USB stick as MS-DOS (FAT) named `CIDATA`, and run
   `ws macos servers add NAME --volume /Volumes/CIDATA`, which asks for root's console password.
2. Plug the stick into the machine, beside the installer's.
3. Boot the installer with `autoinstall` on the kernel's line. It asks for the network and the
   storage. A host on Wi-Fi joins the network at its screen by its name and password, as WPA2 or
   WPA2/WPA3 mixed. A wired host takes the screen's default. ws keeps no Wi-Fi password: a new
   one is an edit of `/etc/netplan/00-installer-config.yaml` and `netplan apply`, at the console
   or over the cable. Then pick the ws drive in "Use an entire disk", with "Set up this disk as
   an LVM group" on, as by default.
   The first boot sizes root and gives the rest of the drive to the pool
   ([The pool](roles/incus/README.md#the-pool)). The firmware boots the ws drive first, and its
   boot menu reaches another drive's system.
4. Read the first boot's run by `cloud-init status --wait --long`.

[The installer's answers](../.github/workflows/release.md#the-installers-answers) says what they
hold.

### The steps by hand

A cloud VM takes the cloud-config that `ws macos servers add NAME --target cloud` prints, pasted
into the provider's form. A VM whose provider takes none takes these steps, as does a server whose
installer ran without the answers.

1. Log in by key, as root or as the installer's or the provider's user. On a cloud VM, delete the
   provider's lines from `/root/.ssh/authorized_keys` first. cloud-init puts them behind a command
   that refuses a login, and ssh-import-id skips a key that is there.
2. Run `sudo -H ssh-import-id gh:LOGIN`, which imports the GitHub account's keys into root's file
   ([SSH](roles/security/README.md#ssh)). Keep the Mac's line alone, and delete each other.
3. On a cloud VM, leave no user but root: give the cloud-config `disable_root: false` and
   `users: []`, or run `userdel -r USER` for the provider's user once root logs in. Its sudo needs
   no password, so its key would be root's too. On bare metal, keep the Mac's line alone in the
   installer's user's `~/.ssh/authorized_keys` too.
4. Let in TCP 22, and UDP 41641 for Tailscale's direct paths, in the provider's firewall, or the
   network's where there is no provider
   ([The host's firewall](roles/security/README.md#the-hosts-firewall)).
5. Write `/etc/ws/values.yml`, root's and mode 600, with `WS_SECURITY_MAC_KEY_FINGERPRINT` and each
   value that differs from its default. On a cloud VM, set `WS_INCUS_POOL_SOURCE` to an attached
   volume's `/dev/disk/by-id/ID`, which the pool takes whole ([incus](roles/incus/README.md)).
6. Run `install.sh` as root, by the three lines of
   [Install](../.github/workflows/release.md#install). It installs ws alone.
7. Run `ws ubuntu host setup` as root.

### The guests of a host

1. In the host's `/etc/ws/values.yml`, keep the `WS_SLOT` of the server's file on the Mac, which
   no other host of the tailnet takes, or 0 where it sets none. A host runs `main` and `review`
   where `WS_INCUS_GUESTS` lists none, and a list replaces both. A guest that writes no address
   takes the lowest free from `.10` at its create, and keeps it. Write a guest's own values to
   `/etc/ws/guests/NAME/values.yml`, root's and mode 600.
2. Run `ws ubuntu host setup`, which launches and sets up each new guest. Check that the host's
   `/etc/hosts` still names it `NAME.HOSTNAME` after the first reboot
   ([tailnet](roles/incus/README.md#the-guests-names)).
3. Put each new guest's signing key on GitHub ([A guest's signing key](#a-guests-signing-key)).
4. Run `ws ubuntu host guests list` to see each guest's state.
5. To take a guest away, take it out of `WS_INCUS_GUESTS`, then run
   `ws ubuntu host guests remove NAME`. Run `ws macos servers remove NAME` on a Mac that holds it.

### The tailnet

The maintainer takes these steps once for the tailnet, and the last two for each host
([tailscale](roles/tailscale/README.md)). Every host shares the client's secret.

1. Paste [policy.hujson](roles/tailscale/policy.hujson) into the console's access controls, before a
   host first advertises its slot: the policy approves a route only then
   ([Limits](roles/tailscale/README.md#limits)). Check in the editor, by Preview rules, that
   no host reaches anything. Keep a `tests` section out of the file: its test refuses one. A host
   that advertised its slot first waits: approve its route by hand on the console's Machines page.
2. Make an OAuth client that may create auth keys, tagged `tag:ws-host`. Its secret shows once.
3. On the Mac, run `ws macos secrets init` again, so that `fnox.toml` declares
   `WS_TAILSCALE_AUTHKEY`.
4. In a clone of the secrets' repository, run `fnox set WS_TAILSCALE_AUTHKEY --provider age` with
   the secret on standard input, and land it by a pull request.
5. Run `ws ubuntu host setup --secrets` at the host, which joins it to the tailnet.
6. Behind a home router with a public IPv4 address, forward UDP 41641 to the host, so that a device
   behind a hard NAT needs no relay ([The port](roles/tailscale/README.md#the-port)). On
   RouterOS 7, pin the host's lease and forward the port, HOST and ADDRESS being the lease's:

   ```routeros
   /ip dhcp-server lease make-static [find host-name=HOST]
   /ip firewall nat add chain=dstnat in-interface-list=WAN protocol=udp dst-port=41641 \
       action=dst-nat to-addresses=ADDRESS to-ports=41641
   ```

   Or turn NAT-PMP on, and tailscaled asks for the port itself. So can any device of the LAN, with
   no authentication. `ether1` and `bridge` are the default's names:

   ```routeros
   /ip nat-pmp set enabled=yes
   /ip nat-pmp interfaces add interface=ether1 type=external
   /ip nat-pmp interfaces add interface=bridge type=internal
   ```

### The SSH keys

`ws ubuntu ssh` keeps root's keys, on a host and on a guest.

1. Run `ws ubuntu ssh keygen NAME` to make a key and its `.pub`.
2. Run `ws ubuntu ssh list` to see each key, its fingerprint, and where it lives: in a file, or in
   the host's agent, as a guest's `ws-sign`.
3. Run `ws ubuntu ssh remove NAME` to delete a key and its `.pub`. It asks for the name again, and
   `--yes` skips the question.

### A guest's signing key

A guest signs its commits by the host's agent, which holds its key
([Signing](roles/git/README.md#signing)). Until GitHub knows the key, the guest's commits show
unverified, and the ruleset on `main` refuses them.

1. After a guest's first run, run `ws macos servers enroll --server NAME` on the Mac. It adds each
   guest's `/var/lib/ws/keys/guests/GUEST/sign.pub` that the account lacks, titled `GUEST@NAME`,
   by the Mac's gh.
2. To revoke it, delete the key on GitHub, then the host's `sign.tpm` or `sign.cred`, and
   `sign.pub`, in that directory. Run `ws ubuntu host setup`, which makes a new key, and enroll
   again.

### A guest's key for GitHub

A guest holds no ssh key for GitHub: its git leads ssh's URLs of GitHub to the host's git proxy
([Git credentials](roles/git/README.md#git-credentials)). A key made there by hand would push by
its account's rights, not the App's token's. To remove one:

1. Find it in `ws ubuntu ssh list` in the guest. `ws-sign` is the host's, not such a key.
2. Run `ws ubuntu ssh remove NAME` there.
3. Delete its `.pub` from the settings on GitHub that hold it, as an authentication key or a
   deploy key.

### The reviewer

The reviewer guest's git proxy acts on GitHub as the App `ws-review`, apart from the author
App `ws-author`, whose approval GitHub refuses on its own pull request
([The reviewer's token](roles/gitproxy/README.md#the-reviewers-token)). The maintainer takes these
steps once:

1. Register the GitHub App `ws-review` under `@zadykian`'s account, with no webhook. Give it
   Contents read, Pull requests write, Issues read, Checks read and Actions read. Note its client
   ID.
2. Install it on `@zadykian`'s repositories, all but the secrets' repository.
3. Make its private key, and set it as `WS_GITHUB_REVIEW_APP_PRIVATE_KEY` in the secrets'
   repository, a shared value, by steps 3 to 6 of [The secrets](../macos/runbook.md#the-secrets).
   Then delete the downloaded file.
4. The guest `review`, a default of [The guests of a host](#the-guests-of-a-host), takes
   `WS_REVIEW` with no file. Its knobs, `parallel`, `rounds` and `exchanges`, 5, 5 and 2 by
   default, go in `/etc/ws/guests/review/values.yml`, and `WS_REVIEW: null` there turns it off.
   One guest of a host at most takes the key.
5. On the Mac, run `claude setup-token` as the account that the rounds bill. Set its token as
   `WS_REVIEW_CLAUDE_TOKEN`, a shared value, by the same steps. The fork service gives
   it to each round, and no file of a guest holds it ([The claude token](roles/fork/README.md#the-claude-token)).
6. Run `ws ubuntu host setup --secrets`.

### The TPM's lockout

Until lockoutAuth is set, any root on the host may clear the TPM, and its keys with it. Set it once,
on a host with a TPM:

1. Make a random value on the Mac, and keep it there, as in its password manager.
2. Pass it on stdin, never as an argument, which `ps` would show:

   ```sh
   ssh host.NAME 'tpm2_changeauth -c lockout file:-' <<<"$VALUE"
   ```

### The keys' reset

After a TPM is turned on, off or cleared, or the host has a new board, the host's keys fail to
open, and setup fails on them. Then make every key anew:

1. Remove `/var/lib/ws/keys`, `/var/lib/ws/secrets-key`, `/var/lib/ws/secrets` and
   `/etc/credstore.encrypted/ws-*`.
2. Run `ws ubuntu host setup`, which makes each key and the secrets key again.
3. On the Mac, run `ws macos secrets add HOST` where the host has a profile, which takes its new
   secrets key. Then run `ws macos servers enroll --server NAME`, which sends the fleet key that
   `/var/lib/ws/secrets-key` held, takes the new deploy key, and runs the setup with the secrets.
4. Step 3's enroll added each guest's new signing key beside the old one: delete each old
   `GUEST@NAME` at <https://github.com/settings/keys>.
5. On a host with a TPM, set lockoutAuth again ([The TPM's lockout](#the-tpms-lockout)): a clear
   or a new board leaves it unset.

A guest gone for good keeps its key, for a guest launched anew under its name. To end it, remove
`/var/lib/ws/keys/guests/GUEST` and its key on GitHub.

### SigNoz's volume

ClickHouse's data sits on a volume of fixed size ([The volume](roles/signoz/README.md#the-volume)).
Take each step as root, on the host.

- **To grow it**, raise the smaller of `WS_SIGNOZ_STORAGE_CAP_GIB` and the share in
  `/etc/ws/values.yml`, and run `ws ubuntu host setup`. With no
  `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT`, the share is an eighth of the drive up to 256 GiB, which a
  set percent of root alone raises.
- **To shrink it**, as setup refuses a lower size, which may lose data:
    1. Bring the data under the new size's mark: `ws ubuntu host signoz trim --mark-bytes N`, with
       N under that mark. Then wait ten minutes, as ClickHouse removes a dropped part's files
       eight minutes after the drop.
    2. Stop ClickHouse and the mount: `docker stop signoz-telemetrystore-clickhouse-0-0`, then
       `systemctl stop var-lib-ws-signoz-clickhouse.mount`.
    3. Shrink the filesystem, then the file, to the same size NEWM in MiB, and never the file
       alone: `e2fsck -f /var/lib/ws/signoz/clickhouse.img`,
       `resize2fs /var/lib/ws/signoz/clickhouse.img NEWMM`, then
       `truncate -s NEWMM /var/lib/ws/signoz/clickhouse.img`.
    4. Lower the value, and run `ws ubuntu host setup`, which starts the mount and the stack.
       Take NEWM at or under the size that the lower value gives, in whole 128 MiB: setup grows
       an image under that size to it, and refuses one over it.
- **To free a full volume** at once, which stops the inserts, drop a partition of today's by hand,
  with its table and its `partition_id` from `system.parts`:
  `docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "ALTER TABLE
  signoz_logs.logs_v2 DROP PARTITION ID 'ID'"`. Else wait for midnight UTC, when the trim may drop
  today's, or grow the volume. `systemctl status ws-signoz-trim.service` says why the trim freed
  none.

## Limits

- `ws ubuntu guest setup` and `ws ubuntu host setup` run as root alone, on Ubuntu 26.04 alone. They
  refuse a tree in `/opt/ws` that another user may write, as mise runs it as root.
- Setup runs the ws of a release alone, and the same version as `/usr/local/bin/ws`, which the
  units run. `--in-place` runs the tree in `/opt/ws` as it stands, and
  `ws update --version X.Y.Z` installs another release.
- A guest takes no `--secrets`, as its host keeps them. A host's setup without `--secrets` runs
  the task `secrets` once a first run under them has cloned the secrets
  ([The task](roles/secrets/README.md#the-task)).
- Oracle's Ubuntu image holds rules of its own in `/etc/iptables`, which reject ahead of ufw's
  chains. Remove them before the setup, or take another image.
- The first boot's run keeps root's line of the Mac key's fingerprint alone. Where no line has it,
  the setup's guard fails and names the keys.

## See also

- [The checks on the real machine](checks/README.md): what CI cannot settle, with the scripts to
  run on a host, a guest, the Mac and the LAN.
- [The README](../README.md) and [Releases](../.github/workflows/release.md)
