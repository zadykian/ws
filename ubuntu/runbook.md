# The server's runbook

A person does these steps at ws, in this order. The Mac's side sets them in its own order
([The Mac's runbook](../macos/runbook.md)).

## A new server from the installer

A release publishes `autoinstall.yaml`, the installer's answers for Ubuntu Server 26.04. With it
the installer sets root's keys from the GitHub account, and the console password. The first boot
runs the host's setup of that release, `ws ubuntu host setup`, so the steps by hand below are not
done. The installer installs avahi, so the host answers at `HOSTNAME.local` from the first boot.
The secrets come after it, by `ws macos secrets add HOST` on the Mac.

1. Fill the file's host name, root's hash, from `mkpasswd -m sha-512`, and the values, as a `|`
   block of `/etc/ws/values.yml`'s text. It holds `WS_SECURITY_MAC_KEY_FINGERPRINT`, as
   `ssh-keygen -lf` of the Mac key's `.pub` prints it ([SSH](roles/security/README.md#ssh)).
2. Copy it as `user-data` to a volume labelled `CIDATA`, beside an empty `meta-data`.
3. Boot the installer with `autoinstall` on the kernel's line. It asks for the storage alone.
   Leave the pool's partition unformatted, with no filesystem, and note its
   `/dev/disk/by-partuuid/ID`: the pool takes the partition whole ([incus](roles/incus/README.md)).
4. Read the first boot's run in `/var/log/cloud-init-output.log`, or by
   `cloud-init status --wait --long`. The values on the volume cannot name the partition, which
   exists after the storage step, so the run fails at the pool. Put the partition in
   `/etc/ws/values.yml` as `WS_INCUS_POOL_SOURCE`, and run `ws ubuntu host setup` again. Before
   the setup, the first boot keeps root's line of the Mac key's fingerprint alone. Where no line
   has it, the setup's guard fails and names the keys.

[The autoinstall file](../.github/workflows/release.md#the-autoinstall-file) says what the
release fills in.

## The steps by hand

A cloud VM has no installer, so it takes these steps. So does a server whose installer ran
without the file. Either is a host, bare metal or a cloud VM, and runs its guests
([The guests of a host](#the-guests-of-a-host)).

1. Log in by key, as root or as the installer's or the provider's user. On a cloud VM, cloud-init
   has put the provider's keys in root's `/root/.ssh/authorized_keys` behind a forced command that
   refuses a login. ssh-import-id skips a key that is there, so delete those lines first. Then run
   `ssh-import-id gh:LOGIN` as root, by `sudo -H` from the user, which imports the GitHub account's
   keys into root's file ([SSH](roles/security/README.md#ssh)). ws copies no key from another file.
   Keep the Mac's line alone, delete each other, and set `WS_SECURITY_MAC_KEY_FINGERPRINT` to the
   Mac key's fingerprint in step 4.
2. A cloud VM holds no user but root. Its provider's user takes sudo with no password, so that
   user's key is root's too, and the guard never reads it. Give the cloud-config
   `disable_root: false` and `users: []` where the provider takes one. Otherwise, once root logs
   in, run `userdel -r USER`, USER the provider's user. A host on bare metal keeps the installer's
   user, and keeps the Mac's line alone in its `~/.ssh/authorized_keys` too, as it holds sudo.
3. Let in TCP 22, and UDP 41641 for Tailscale's direct paths. Do so in the provider's firewall, or the
   network's where the machine has no provider. ufw stays on at the host and lets in the same
   ports ([The host's firewall](roles/security/README.md#the-hosts-firewall)). Oracle's Ubuntu
   image is the exception: its rules of its own in `/etc/iptables` reject ahead of ufw's chains.
   Remove those rules before the setup, or take another image.
4. Write `/etc/ws/values.yml`, root's and mode 600, with `WS_SECURITY_MAC_KEY_FINGERPRINT` and each
   value that differs from its default ([the values](../README.md#running-it-again)). A cloud VM's
   pool takes an attached volume whole: set `WS_INCUS_POOL_SOURCE` to its `/dev/disk/by-id/ID`
   ([incus](roles/incus/README.md#the-objects)).
5. Run `install.sh` as root, by the three lines of
   [Install](../.github/workflows/release.md#install), `set -o pipefail` among them. It installs ws
   alone, as `/usr/local/bin/ws`, which root's `PATH` holds, and prints the next command.
6. Run `ws ubuntu host setup` as root. A host keeps its guests' secrets, by [its secrets
   key](roles/secrets/README.md#the-secrets-key). Where the machine lacks their hardware, as a cloud
   VM, the roles `fans` and `cable` and nvidia's driver stay off by their facts.

## The guests of a host

A host runs guests, Incus's system containers ([incus](roles/incus/README.md#the-guests)).

1. Set the host's slot, `WS_SLOT`, such as 2, in the host's `/etc/ws/values.yml`. It differs from
   the slot of every other host of the tailnet. List each guest in `WS_INCUS_GUESTS` there. Where a
   guest needs values of its own, write them to `/etc/ws/guests/NAME/values.yml`, root's and mode
   600.
2. Run `ws ubuntu host setup`. The unit `state/incus-guests` launches each guest from the image and
   sets it up. A new guest's root takes the GitHub account's keys at its first boot, as the
   installer's host does. The host's `/etc/hosts` names it `NAME.HOSTNAME`, at its address in the
   host's slot ([tailnet](roles/incus/tailnet.md#the-guests-names)). After the first reboot, check
   that the file still holds the name.
3. Put each new guest's signing key on GitHub, as
   [A guest's signing key](#a-guests-signing-key) says.
4. A guest takes no secret of its own: the host keeps them, and serves its guests by sockets
   ([gitproxy](roles/gitproxy/README.md)). `ws ubuntu host guests list` shows each guest's state.
5. To take a guest away, take it out of the list, then run `ws ubuntu host guests remove NAME`,
   which asks first. Run `ws macos remove NAME` on the Mac where it knows the guest as a server.
6. The host's fork service answers a guest's forks, which `WS_FORKS` bounds, and its semaphores,
   which `WS_SEMAPHORES` sizes ([fork](roles/fork/README.md)). `ws ubuntu host forks list` shows them.
7. The host runs a mirror of each registry of `WS_REGISTRY`, which a guest's Docker pulls through,
   and a registry for the guests' build cache ([registry](roles/registry/README.md)).

## The tailnet

A host joins the tailnet by an OAuth client's secret ([tailscale](roles/tailscale/README.md)).
These steps are the maintainer's, once for the tailnet, and the last two for each host.

1. Paste [policy.hujson](roles/tailscale/policy.hujson) into the console's access controls, before a
   host first advertises its slot. The policy approves a route only when a host first advertises it,
   so a route that waited needs the console's click
   ([The routes](roles/tailscale/README.md#the-routes)). Check in the editor, by its tests or
   Preview rules, that no host reaches anything, and whether the empty `acls` ends the allow-all
   default. Keep a `tests` section out of the file: its test refuses one.
2. Make an OAuth client that may create auth keys, tagged `tag:ws-host`. Its secret shows once.
3. On the Mac, run `ws macos secrets init` again, so that `fnox.toml` declares
   `WS_TAILSCALE_AUTHKEY`, empty.
4. In a clone of the secrets repository, run `fnox -P HOSTNAME set WS_TAILSCALE_AUTHKEY --provider
   host` with the secret on standard input, and land it by a pull request.
5. Run `ws ubuntu host setup --secrets` at the host. The unit `state/tailscale-up` joins the node.
6. Behind a home router with a public IPv4 address, send UDP 41641 to the host, so that a device
   behind a hard NAT needs no relay ([The port](roles/tailscale/README.md#the-port)). On
   RouterOS 7, pin the host's lease and forward the port, HOST and ADDRESS being the lease's:

   ```routeros
   /ip dhcp-server lease make-static [find host-name=HOST]
   /ip firewall nat add chain=dstnat in-interface-list=WAN protocol=udp dst-port=41641 \
       action=dst-nat to-addresses=ADDRESS to-ports=41641
   ```

   Or turn NAT-PMP on, with no lease pinned: tailscaled asks for the port itself. So can any
   device of the LAN, with no authentication. `ether1` and `bridge` are the default's names:

   ```routeros
   /ip nat-pmp set enabled=yes
   /ip nat-pmp interfaces add interface=ether1 type=external
   /ip nat-pmp interfaces add interface=bridge type=internal
   ```

## The SSH keys

`ws ubuntu ssh` keeps root's keys in `/root/.ssh`, on a host and on a guest. A key is a file of
OpenSSH's ed25519 type with no passphrase, at mode 600, beside its `.pub` at 644. Each command
refuses a link at a file or at `/root/.ssh`. A name holds letters, digits, `.`, `_` and `-`, the
first a letter or a digit, and ends in none of `.pub`, `.sock` and `.lock`. No key takes the
name of a file that ssh reads there, as `config` or `known_hosts`, in upper or lower case. A bad
name exits 2.

- `ws ubuntu ssh keygen NAME` makes the key and its `.pub`, and `/root/.ssh` at mode 700 where
  missing. Where the key is there and its `.pub` is not, it writes the `.pub` again by
  `ssh-keygen -y`. Where both are there, or the `.pub` alone is, it changes nothing and exits 1.
- `ws ubuntu ssh list` prints a line for each `.pub` whose name passes the rule: `NAME`, `TYPE`,
  `FINGERPRINT` as `ssh-keygen -l` prints it and `STORE`, tab-separated, with no header. `STORE` is
  `file`, or `host` for a `.pub` alone whose key the host's agent at `/var/lib/ws/handles/ssh-agent.sock`
  lists, as a guest's `ws-sign` is. A `.pub` with no OpenSSH key beside it or in that agent gets
  `-`, `-` and `error`, its reason goes to standard error, and `list` exits 1.
- `ws ubuntu ssh remove NAME` deletes the key and its `.pub`, whichever exist, once you type the name
  again. `--yes` skips the question, which a run with no terminal must pass. It deletes nothing
  and exits 1 where `NAME` is no OpenSSH private key.

## The host's keys

A host keeps each guest's key and its own deploy key under `/var/lib/ws/keys`, in its TPM where it
has one ([sshagent](roles/sshagent/README.md#the-keys)).

### A guest's signing key

A guest signs its commits by the host's agent, which holds its key
([Signing](roles/git/README.md#signing)). Until GitHub knows the key, the guest's commits show
unverified, and the ruleset on `main` refuses them.

- After a guest's first run, add `/var/lib/ws/keys/guests/NAME/sign.pub` of the host to
  `@zadykian`'s settings on GitHub, as a signing key. Delete the guest's old file key there.
- To revoke it, delete the key on GitHub, then the host's `sign.tpm` or `sign.cred`, and `sign.pub`,
  in that directory. The next `ws ubuntu host setup` makes a new key, restarts its agent and pushes
  the `.pub`, which goes to GitHub as above.
- After [the keys' reset](#the-keys-reset), each guest's key is new, and goes to GitHub the same way.

### A guest's key for GitHub

A guest holds no ssh key for GitHub. Its git leads ssh's forms of GitHub's URLs to the host's
git proxy ([Git credentials](roles/git/README.md#git-credentials)). Such a key serves only a form
that no line leads away, as `ssh://git@github.com:22/` or an ssh alias. Root in a guest could copy
one, and it pushes by its account's rights, not the App's token's. Where a guest holds one made by
hand, `ws ubuntu ssh list` shows it. Run `ws ubuntu ssh remove NAME` there, then delete its `.pub`
from the settings on GitHub that hold it, as an authentication key or a deploy key. `ws-sign` is
the host's, not such a key.

### The guests' tokens of old

A guest set up before its host's git proxy took the tokens from the secrets held them: gh's login
held a GitHub token, and `/etc/ws/git-tokens.toml` `WS_GIT_TOKENS`. No guest is a recipient of
the secrets now, so replace both on the Mac. Make a new private key for the GitHub App, and a new
token for each server of `WS_GIT_TOKENS`. Run the host's setup with the secrets, then revoke the
old tokens on GitHub and on each server.

### The TPM's lockout

Until lockoutAuth is set, any root on the host may clear the TPM, and its keys with it. Set it
once, on a host with a TPM. Make a random value on the Mac and keep it there, as in its password
manager. Then pass it on stdin, never as an argument, which `ps` would show:

```sh
ssh HOST 'tpm2_changeauth -c lockout file:-' <<<"$VALUE"
```

The run's `guard/tpm-lockout` then says nothing. A TPM's clear takes the value too.

### The keys' reset

After a TPM is turned on, off or cleared, or the host has a new board, `state/ssh-agent-keys` fails
on a key of the other form, or a key no longer opens. The secrets key and a credential that no
longer open fail too. Then make every key anew:

1. Remove `/var/lib/ws/keys`, `/var/lib/ws/secrets-key`, `/var/lib/ws/secrets` and
   `/etc/credstore.encrypted/ws-*`. With the clone gone, setup makes the keys before the task runs.
2. Run `ws ubuntu host setup`, which makes each key and the secrets key again.
3. Run `ws macos secrets add HOST` on the Mac, for the host's new deploy key and secrets key. It seals
   the host's profile to the new recipient and clones the secrets again, and the next
   `ws ubuntu host setup --secrets` seals the credentials again.
4. Put each guest's new `/var/lib/ws/keys/guests/GUEST/sign.pub` on GitHub, in place of the old one.

A guest gone for good keeps its key, for a guest launched anew under its name. To end it, remove
`/var/lib/ws/keys/guests/GUEST` and its key on GitHub.

## SigNoz's volume

ClickHouse's data sits on a fixed volume, an ext4 image mounted from boot
([The volume](roles/signoz/README.md#the-volume)). Each step is by hand, as root, on the host.

- **To grow it**, raise `WS_SIGNOZ_STORAGE_CAP_GIB` or `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT` in
  `/etc/ws/values.yml`, and run `ws ubuntu host setup`. ClickHouse runs through it.
- **To shrink it**, as setup refuses a lower size, which may lose data:
    1. Bring the data under the new size's mark: `ws ubuntu host signoz trim --mark-bytes N`, with
       N under that mark. Then wait ten minutes: ClickHouse removes a dropped part's files eight
       minutes after the drop.
    2. Stop ClickHouse and the mount: `docker stop signoz-telemetrystore-clickhouse-0-0`, then
       `systemctl stop var-lib-ws-signoz-clickhouse.mount`.
    3. Shrink the filesystem, then the file, to the same size NEWM in MiB, and never the file
       alone: `e2fsck -f /var/lib/ws/signoz/clickhouse.img`,
       `resize2fs /var/lib/ws/signoz/clickhouse.img NEWMM`, then
       `truncate -s NEWMM /var/lib/ws/signoz/clickhouse.img`.
    4. Lower the value, and run `ws ubuntu host setup`, which starts the mount and the stack.
       Take NEWM at or under the size that the lower value gives, in whole 128 MiB: setup grows
       an image under that size to it, and refuses one over it.
- **A full volume** stops the inserts, and the root goes on. `systemctl status
  ws-signoz-trim.service` says why the trim did not free it, and `df -h
  /var/lib/ws/signoz/clickhouse` shows it. Wait for midnight UTC, when today's day can go, or
  grow the volume. To free it at once, drop a partition of today's by hand, with its table and
  its `partition_id` from `system.parts`:
  `docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "ALTER TABLE
  signoz_logs.logs_v2 DROP PARTITION ID 'ID'"`.

## The checks on the real machine

No doc settles some of what a host and its guests do, and CI has no runner of the host's kind.
Once the host and two guests run, [the checks](checks/README.md) say what to run, where and what
passes. They are scripts for the host, a guest, the Mac and the LAN, and steps that stay by hand.

## Setup, the secrets and the runs

`ws ubuntu guest setup`, run as root, sets the machine up. Before any write it refuses
a user but root and a system but Ubuntu 26.04. It refuses a tree in `/opt/ws`, or a directory above
it, that another user owns or that a group or others may write, as mise runs the tree as root. It
installs mise at the version ws pins, from the release's `.tar.zst` checked against its SHA-256.
It writes `/etc/mise/miserc.toml` and `/etc/mise/config.toml`, which trusts the tree ([The
machine's env](roles/frame/README.md#the-machines-env)). It checks this ws's release tag out in `/opt/ws`
and cleans the tree. It links the plugin into `/usr/share/mise/plugins`, and runs mise's bootstrap
in `/opt/ws/ubuntu/guest` with umask 022, from `/`. A second run changes nothing.

- A ws that names no release tag, `devel` and a pseudo-version included, is refused. `--in-place`
  runs the tree in `/opt/ws` as it stands, after the guard.
- A ws of another version than `/usr/local/bin/ws`, which the units run, is refused before any
  write, `--in-place` included, and so is a missing file there. `ws update --version X.Y.Z`
  installs that release there.
- `--plan` plans these steps, and mise's bootstrap where none of them is due, and changes nothing.
  It exits 0 where nothing would change, and 2 where something would. A host's plan goes through
  the task `secrets` where its setup would run it. A guest's then reads
  `bootstrap status --missing --json`, as the Mac's does, for the `[dotfiles]` entries that mise's
  plan leaves out.
- A guest takes no `--secrets`: its host keeps its secrets. A host's `--secrets` runs the task
  `secrets` in place of the bootstrap, as below.
- `ws update`, as root, brings ws to the latest release, or to `--version`'s, and runs that ws's
  setup, once a setup has written the miserc. A new release, or a trial's end, takes it, not `install.sh`
  ([Update](../.github/workflows/release.md#update)).

The secrets come once the Mac has run `ws macos secrets init`, one run for all servers, and
then `ws macos secrets add HOST`, which makes the host's secrets key a recipient of the secrets
repository ([The secrets](../macos/runbook.md#the-secrets)). add then runs
`ws ubuntu host setup --secrets` at the host, whose task `secrets` clones the secrets on its first
run and seals what they give its guests
([The repository](roles/secrets/README.md#the-repository)). A later run under the secrets takes
the form below.

A run by hand, or its plan, takes `ws ubuntu guest setup`:

```sh
ws ubuntu guest setup
ws ubuntu guest setup --plan
```

The tree's `locked = true` installs a tool only as the lock holds it, by its URL and checksum, as
CI's runs do. The plan changes nothing, and exits 0 where a run would change nothing.

A host takes them alike: `ws macos secrets add HOST` makes its secrets key the recipient and runs
`ws ubuntu host setup --secrets` there, whose last line is the secrets key's recipient and its
fingerprint. Its timer fetches hourly after ([The task](roles/secrets/README.md#the-task)).

Without `--secrets`, a host's setup runs the task where `/var/lib/ws/secrets` stands, and the
bootstrap where it does not. `--plan` plans through the task there, so the clone fast-forwards
first, and the plan reads the secrets that origin holds. A run of the bootstrap without the task
loads no `secrets` env, and leaves what that env's inputs made unchanged.

A guest's run removes its clone of the secrets and `/etc/ws/git-tokens.toml`, which its own task
once wrote ([secrets](roles/secrets/README.md), [git](roles/git/README.md#git-credentials)).
