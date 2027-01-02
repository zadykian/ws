# The server's runbook

The tasks a person takes at a server, a host or a guest, once
[the README's steps](../README.md#a-new-server) have set it up. The Mac's are in
[its runbook](../macos/runbook.md), and a role's page gives a step's reasons. What a host needs at the
machine and at the home router is on [its own page](bare-metal.md).

## Use

### A host with no ssh or no ws

`ws macos servers enroll NAME` stops before the first setup in two cases. Mend the one it names, and
run it again. At the console, a cloud VM's at its provider, log in as root by the password that
`ws macos servers add NAME` asked for.

- `cannot log in to NAME`: plug the card in, and wait for the host to answer. Where ssh says
  `Permission denied` with the card in, root's file lacks the card's key: add it at the console
  ([SSH](roles/security/README.md#ssh)).
- `the first boot of NAME left no ws there`: a cloud VM's fetch of ws failed, as where GitHub did not
  answer. Read `/var/log/cloud-init-output.log` there, by `ssh host.NAME` or at the console, and mend
  what it names. Then run `sh /var/lib/cloud/instance/scripts/runcmd`, which must exit 0. It sets ufw
  and fetches ws again, as no reboot does.

### The guests of a host

NAME is the server's name, which is the host's hostname, and GUEST a guest's.

1. In the host's `/etc/ws/values.yml`, list the guests in `WS_INCUS_GUESTS`. A host runs `main`
   and `review` where it lists none, and a list replaces both. A guest that writes no address
   takes the lowest free from `.10` at its create, and keeps it. Write a guest's own values to
   `/etc/ws/guests/GUEST/values.yml`, root's and mode 600.
2. Run `ws ubuntu host setup`, which launches and sets up each new guest. Check that the host's
   `/etc/hosts` still names it `GUEST.NAME` after the first reboot
   ([tailnet](roles/incus/README.md#the-guests-names)).
3. On the Mac, run `ws macos servers enroll NAME`, which puts each new guest's signing
   key on GitHub ([A guest's signing key](#a-guests-signing-key)).
4. Run `ws ubuntu host guests list` to see each guest's state.
5. To take a guest away, take it out of `WS_INCUS_GUESTS`, then run
   `ws ubuntu host guests remove GUEST`. Where it fails or is cut off, run it again to finish. It
   keeps the guest's keys in `/var/lib/ws/keys/guests/GUEST`, and its values in
   `/etc/ws/guests/GUEST`, for a guest launched anew under its name.
6. For a guest gone for good, run `ws ubuntu host setup`, then remove both directories. Until the
   setup drops the guest's key from the ssh agent's unit, the agent of every guest fails its next
   start where that key is missing. On the Mac, drop its host key by `ssh-keygen -R GUEST.NAME`. The
   next `ws macos servers enroll NAME` asks before it deletes the guest's signing key at GitHub.

### Restore a guest

A restore deletes each newer snapshot of the guest, and all work on its disk since the one it
restores. Docker's volume, the claude volume and the shell's history stay as they are. Incus takes a
snapshot of each listed guest every day, and keeps it for two weeks. On the host:

1. Run `incus snapshot list GUEST`, and choose the SNAPSHOT to go back to.
2. For a few files alone, run `mount -t zfs -o ro POOL/containers/GUEST@snapshot-SNAPSHOT /mnt`, with
   POOL from `incus storage get ws zfs.pool_name`. Copy them from `/mnt/rootfs`, run `umount /mnt`,
   and stop here.
3. To keep today's state, push the work, or run `incus export GUEST FILE --instance-only`, with FILE
   on a disk that has room for the guest's whole tree. Without the flag, the file holds each daily
   snapshot's tree too.
4. Run `incus stop --force GUEST`, so that the guest makes no fork from here on.
5. Remove each fork that was cut from the guest since the snapshot, as Incus restores none past a
   younger fork. `ws ubuntu host forks list` names the forks and their parents, and
   `incus list --columns nc` gives their times. Run `ws ubuntu host forks remove NAME` for each, with
   `--tree` where it has forks of its own. It refuses one that holds work or runs a
   command: push that work first, or pass `--force` to lose it.
6. Run `incus snapshot restore GUEST SNAPSHOT`, then `ws ubuntu host forks reload`. Repeat
   `ws ubuntu host forks reload --check` until it exits 0, then run `incus start GUEST`.
7. Run `ws ubuntu host setup`, as the restore brings back the guest's old config and devices, which
   `ws ubuntu host guests setup GUEST` does not write.
8. Where SNAPSHOT is over two days old, run `incus snapshot create GUEST`. The doctor's check
   `disks-snapshots` fails until the guest holds a fresh one, and the next daily one may be a day off.

The restore brings back the device of each fork that the guest had at the snapshot, and Incus starts
no guest whose device leads to a fork that is gone. The reload drops those devices. The restore sets
the guest's count of forks back too, so a new fork can take an old name.

### The tailnet

The maintainer takes these steps once for the tailnet, and 4 and 6 for each host
([tailscale](roles/tailscale/README.md)). Every host shares the client's secret.

1. Paste [policy.hujson](roles/tailscale/policy.hujson) into the console's access controls, before a
   host first advertises its slot and its exit node: the policy approves them only then
   ([Limits](roles/tailscale/README.md#limits)). Paste it again after each change of the file.
   Check in the editor, by Preview rules, that no host reaches anything. Keep a `tests` section
   out of the file: its test refuses one. A host that advertised its slot first waits: approve its
   route by hand on the console's Machines page.
2. Make an OAuth client that may create auth keys, tagged `tag:ws-host`. Its secret shows once.
3. On the Mac, set the secret by `ws macos secrets set WS_TAILSCALE_AUTHKEY`.
4. There, run `ws macos servers enroll NAME`, whose setup under the secrets joins
   the host to the tailnet. Its Caddy then writes the host's public record by itself. Once the host
   is renamed or retired, delete that record at Cloudflare
   ([The record](roles/caddy/README.md#the-record)), and its node on the console's Machines page.
5. On the console's DNS page, keep the global nameservers empty, and Override DNS servers off, so a
   device's other lookups stay its own. The one host that runs the VPN, whose values set
   `WS_VPN_ENABLED: true` ([The fleet's VPN](roles/ikeward/README.md#the-fleets-vpn)), takes two
   steps more ([The relay](roles/ikeward/README.md#the-relay)): approve its `WS_VPN_FLOORS`, and
   send its `WS_VPN_DOMAINS` to its `WS_VPN_DNS`. Mark that nameserver Use with exit node, so that
   a device on an exit node resolves them too.
6. Behind a home router, forward UDP 41641 to the host ([The router](bare-metal.md#the-router)).

### The DNS token

A host asks Let's Encrypt for its certificate by a DNS record, which Caddy writes by a Cloudflare
token ([caddy](roles/caddy/README.md#the-token)). Make it once, for every host:

1. Add the domain, `WS_DOMAIN`, to Cloudflare as a zone, and set the zone's nameservers at the
   domain's registrar. Keep it for ws alone ([The domain](roles/caddy/README.md#the-domain)).
2. On the profile's API Tokens page, create a custom token with the permissions Zone.DNS:Edit and
   Zone.Zone:Read, on that one zone. It shows once.
3. On the Mac, set the token by `ws macos secrets set WS_DNS_TOKEN`. A host's run then seals it and
   starts Caddy.

To rotate it, take steps 2 and 3 anew, and delete the old token once each host took the new one.

### A guest's dev server

A device of the tailnet opens a guest's port as `https://GUEST.HOST.DOMAIN:PORT`, DOMAIN being
`WS_DOMAIN` ([caddy](roles/caddy/README.md#the-sites)):

1. Bind the server to every address, as `vite --host` does, or publish its container's port on
   `0.0.0.0` ([docker](roles/docker/README.md#published-ports)).
2. Allow the host's names as its host: Vite's `server.allowedHosts: ['.HOST.DOMAIN']`, for one.

### The SSH keys

`ws ubuntu ssh` keeps root's keys, on a host and on a guest.

1. Run `ws ubuntu ssh keygen NAME` to make a key and its `.pub`.
2. Run `ws ubuntu ssh list` to see each key, its fingerprint, and where it lives: in a file, or in
   the host's agent, as a guest's `ws-sign`.
3. Run `ws ubuntu ssh remove NAME` to delete a key and its `.pub`. It asks again: `--yes` skips.

### A guest's signing key

A guest signs its commits by the host's agent, which holds its key
([Signing](roles/git/README.md#signing)). Until GitHub knows the key, the guest's commits show
unverified, and a ruleset that requires signed commits refuses their push.

1. After a guest's first run, run `ws macos servers enroll NAME` on the Mac. It adds each
   guest's `/var/lib/ws/keys/guests/GUEST/sign.pub` the account lacks, titled `GUEST@NAME`, by gh.
2. To revoke it, delete the key on GitHub, then the host's `sign.cred` and `sign.pub` in
   that directory. Run `ws ubuntu host setup`, which makes a new key. Enroll again.

### A guest's key for GitHub

A guest holds no ssh key for GitHub: its git leads ssh's URLs of GitHub to the host's git proxy
([Git credentials](roles/git/README.md#git-credentials)). A key made there by hand would push by
its account's rights, not the App's token's. To remove one:

1. Find it in `ws ubuntu ssh list` in the guest. `ws-sign` is the host's, not such a key.
2. Run `ws ubuntu ssh remove NAME` there.
3. Delete its `.pub` from the settings on GitHub that hold it, as an authentication or deploy key.

### The author

For a guest, the git proxy acts on GitHub as the App `ws-author`: its pushes, its pull requests and
its gh ([The App's token](roles/gitproxy/README.md#the-apps-token)). The maintainer takes these
steps once:

1. Register the GitHub App `ws-author` under `@zadykian`'s account, with no webhook. Give it these
   repository permissions, and no other:
   - read: Administration, Checks, Commit statuses, Discussions and Metadata;
   - read and write: Actions, Contents, Issues, Pull requests, Repository creation and Workflows.

   ws pins the App's client ID, in [app.go](roles/gitproxy/daemon/app.go). An App registered anew has
   another: change it there, by a release.
2. Install it, once, on the repositories that a guest may reach, by Only select repositories, and
   never on the secrets' repository, which a guest could then change.
3. Make its private key, and on the Mac set the downloaded file by
   `ws macos secrets set WS_GITHUB_APP_PRIVATE_KEY < FILE`. Then delete the file.
4. On each host, run the setup under the secrets, as an enroll does. In a guest,
   `gh api installation/repositories --jq '.repositories[].full_name'` must then list those
   repositories and no other.

### The reviewer

The reviewer guest's calls act on GitHub as the App `ws-review`, apart from
[the author's](#the-author), whose approval GitHub refuses on its own pull request
([The reviewer's token](roles/gitproxy/README.md#the-reviewers-token)). The maintainer takes these
steps once:

1. Register the GitHub App `ws-review` under `@zadykian`'s account, with no webhook. Give it
   Contents read, Pull requests write, and Issues, Checks and Actions read. Note its client ID.
2. Install it on `@zadykian`'s repositories, all but the secrets' repository.
3. Make its private key, and on the Mac set the downloaded file by
   `ws macos secrets set WS_GITHUB_REVIEW_APP_PRIVATE_KEY < FILE`. Then delete the file.
4. The guest `review`, a default of [The guests of a host](#the-guests-of-a-host), takes
   `WS_REVIEW` with no file. Its knobs, `parallel`, `rounds` and `exchanges`, 5, 5 and 2 by
   default, go in `/etc/ws/guests/review/values.yml`, and `WS_REVIEW: null` there turns it off.
   One guest of a host at most takes the key.
5. On the Mac, run `claude setup-token` as the account that the rounds bill. Set its token by
   `ws macos secrets set WS_REVIEW_CLAUDE_TOKEN`. The fork service gives it to each round,
   and no file of a guest holds it ([The claude token](roles/fork/README.md#the-claude-token)).
6. On the Mac, for a host that already runs, run `ws macos servers enroll NAME`, whose
   setup under the secrets gives the guest its App. A new server takes it at its enroll.

### The bot

A host sends its failed units, a change of its doctor's verdict and smartd's warnings to a
Telegram bot ([notify](roles/notify/README.md)). A host with no token sends nothing. Set the bot up once:

1. In Telegram, send BotFather `/newbot`, and keep the token that it answers with.
2. Send the new bot `/start` from the account that takes the alerts, or add it to a group.
3. On the Mac, read the chat's id once. `read -rs` takes the token with no echo and keeps it out of
   the shell's history, and it stays outside any argument, which `ps` would show:

   ```sh
   read -rs TOKEN
   printf 'url = "https://api.telegram.org/bot%s/getUpdates"\n' "$TOKEN" |
       curl -s -K - | jq '.result[].message.chat.id'
   unset TOKEN
   ```

4. Set the token and the id by `ws macos secrets set WS_TELEGRAM_TOKEN WS_TELEGRAM_CHAT`. Every host
   shares the one bot, as each message starts with the host's name.
5. On each host, once it has taken them by its hourly fetch or an enroll, run
   `ws ubuntu host notify test`, whose message must reach your phone.
6. Take step 5 again after each change of the bot, and every few months. It proves the token, the
   chat, the way out and the phone at once. A host that is well sends nothing, and a failed send ends
   in its journal, so a dead bot looks like a host with no fault.

### The keys' reset

Setup fails on a key whose seal does not open, and its error names the file. Where that key alone
does not open, as of a damaged file, remove it and its `.pub`, run `ws ubuntu host setup`, and enroll
again by steps 3 and 4. Where none opens, as after a TPM is turned off or cleared, or on a new board,
make every key anew:

1. Remove `/var/lib/ws/keys`, `/var/lib/ws/secrets-key`, `/var/lib/ws/secrets`
   and `/etc/credstore.encrypted/ws-*`. Caddy stays up on the token it holds until it restarts.
2. Run `ws ubuntu host setup`, which makes each key of `/var/lib/ws/keys` again. It must exit 0
   before step 3, as enroll's setup of a host with no `/var/lib/ws/secrets` asks nothing of work that
   runs.
3. On the Mac, run `ws macos servers enroll NAME`, which sends the fleet key that
   `/var/lib/ws/secrets-key` held, takes the new deploy key, and runs the setup with the secrets.
4. At its end, step 3's enroll asks before it deletes each guest's old signing key at GitHub. Push the
   commits of each guest and its forks, then answer `yes`.

### SigNoz's volume

ClickHouse's data sits on a volume of fixed size ([The volume](roles/signoz/README.md#the-volume)).
Run each command as root, on the host.

- **To grow it**, raise the smaller of `WS_SIGNOZ_STORAGE_CAP_GIB` and the share in
  `/etc/ws/values.yml`, and run `ws ubuntu host setup`. With no
  `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT`, the share is what the incus role keeps for it on root
  ([The pool](roles/incus/README.md#the-pool)), or 25% of root where
  `WS_INCUS_POOL_SOURCE` is set. A set percent of root alone raises it.
- **To shrink it**, make it anew, as setup refuses a lower size. This loses all the telemetry that
  SigNoz holds. Its dashboards and users stay, as they sit outside this volume.
    1. In `/etc/ws/values.yml`, set `WS_SIGNOZ_STORAGE_CAP_GIB` to the new size in GiB, below the
       image's size now, which `ls -lh /var/lib/ws/signoz/clickhouse.img` shows. Until step 4, each
       setup refuses the larger image before it reaches the retention, so none undoes step 2.
    2. In SigNoz, under Settings › General, set the retention of the logs to 15 days. The new
       tables start at 15, and SigNoz would go on answering 90, so setup would find nothing to set.
    3. Take the stack down with `docker compose -p signoz down`. Never add `--volumes`, which also
       deletes the dashboards, users and alert rules made in SigNoz's pages.
    4. Stop the mount, then remove the image:
       `systemctl stop var-lib-ws-signoz-clickhouse.mount`, then
       `rm /var/lib/ws/signoz/clickhouse.img`.
    5. Run `ws ubuntu host setup`. It makes the image at the new size, starts the stack, and sets
       the 90 days again on the traces, metrics and logs.
- **To free a full volume** at once, which stops the inserts, drop a partition of today's by hand,
  with its table and its `partition_id` from `system.parts`:
  `docker exec signoz-telemetrystore-clickhouse-0-0 clickhouse-client --query "ALTER TABLE
  signoz_logs.logs_v2 DROP PARTITION ID 'ID'"`. Else wait for midnight UTC, when the trim may drop
  today's, or grow the volume. `systemctl status ws-signoz-trim.service` says why it freed none.

## Limits

- `ws ubuntu guest setup` and `ws ubuntu host setup` run as root alone, on Ubuntu 26.04 alone. They
  refuse a tree in `/opt/ws` that another user may write, as mise runs it as root.
- Setup runs the ws of a release alone, and the same version as `/usr/local/bin/ws`, which the
  units run. `--in-place` runs the tree in `/opt/ws` as it stands, and
  `ws update --version X.Y.Z` installs another release.
- Setup replaces a tree in `/opt/ws` that differs from the release's, whole. It refuses a clone
  there, whose commits would go with it: move the clone away, or pass `--in-place`.
- A guest takes no `--secrets`, as its host keeps them. A host's setup without `--secrets` runs
  the task `secrets` once a first run under them has cloned the secrets
  ([The task](roles/secrets/README.md#the-task)).
- Oracle's Ubuntu image holds rules of its own in `/etc/iptables`, which reject ahead of ufw's
  chains. Remove them before the setup, or take another image.
- The installer makes the ws drive the firmware's first to boot. Its menu reaches another system.

## See also

- [The README](../README.md) and [Releases](../.github/workflows/release.md)
