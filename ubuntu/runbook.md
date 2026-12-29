# The server's runbook

The tasks a person takes at a server, a host or a guest, once
[the README's steps](../README.md#a-new-server) have set it up. The Mac's are in
[its runbook](../macos/runbook.md), and a role's page gives a step's reasons. What a host needs at the
machine and at the home router is on [its own page](bare-metal.md).

## Use

### A first boot that failed

`ws macos servers enroll` stops where the host's first boot failed, and names its log. It says
`cannot log in to NAME` where ssh cannot reach the host or log in: plug the card in, enroll again
once the host answers, and else go to its console. On a cloud VM whose fetch of ws failed,
cloud-init ran the next steps all the same, and runs none again at a reboot. At the console, a cloud
VM's at its provider, log in as root by the password that `ws macos servers add NAME` asked for:

1. Read `/var/log/cloud-init-output.log`, and `/var/lib/cloud/data/result.json` for the step that
   failed. `cloud-init status` says `disabled` on a host that Ubuntu's installer made, even while the
   setup runs. A power cut or a reboot in the setup leaves no `result.json` on that host. A cloud VM
   writes one with no error at its next boot, as it skips the steps that were cut. Its log then holds
   no line `secrets key: …`: go on at step 2.
2. Where `ws` is missing, as where GitHub did not answer, run
   `sh /var/lib/cloud/instance/scripts/runcmd`, which cloud-init wrote. It runs the first boot's
   steps again: the firewall, the fetch of ws, `ws update` and the setup.
3. Where ssh says `Permission denied` with the card in, root's file lacks the card's key. Add it on
   the host ([SSH](roles/security/README.md#ssh)), and go on at step 5.
4. Mend what the log names, such as a value in `/etc/ws/values.yml`, and run `ws ubuntu host setup`,
   which must exit 0. Then run `reboot`, as enroll refuses a boot that failed until the next one.
   Enroll still says of a bare-metal host that its first boot failed, and goes on.
5. On the Mac, run `ws macos servers enroll --server NAME` again.

### The guests of a host

NAME is the server's name, which is the host's hostname, and GUEST a guest's.

1. In the host's `/etc/ws/values.yml`, list the guests in `WS_INCUS_GUESTS`. A host runs `main`
   and `review` where it lists none, and a list replaces both. A guest that writes no address
   takes the lowest free from `.10` at its create, and keeps it. Write a guest's own values to
   `/etc/ws/guests/GUEST/values.yml`, root's and mode 600.
2. Run `ws ubuntu host setup`, which launches and sets up each new guest. Check that the host's
   `/etc/hosts` still names it `GUEST.NAME` after the first reboot
   ([tailnet](roles/incus/README.md#the-guests-names)).
3. On the Mac, run `ws macos servers enroll --server NAME`, which puts each new guest's signing
   key on GitHub ([A guest's signing key](#a-guests-signing-key)).
4. Run `ws ubuntu host guests list` to see each guest's state.
5. To take a guest away, take it out of `WS_INCUS_GUESTS`, then run
   `ws ubuntu host guests remove GUEST`. Where it fails or is cut off, run it again to finish. It
   keeps the guest's keys in `/var/lib/ws/keys/guests/GUEST`, and its values in
   `/etc/ws/guests/GUEST`, for a guest launched anew under its name. For a guest gone for good,
   remove both directories, and delete its signing key `GUEST@NAME` at
   <https://github.com/settings/keys>. On the Mac, drop its host key by `ssh-keygen -R GUEST.NAME`.

### Fresh's package

A guest set up while the fresh role installed upstream's `.deb` keeps the package
`fresh-editor`, whose `/usr/bin/fresh` the wrapper passes over
([The wrapper](roles/fresh/README.md#the-wrapper)). Remove it in each such guest by
`apt-get purge fresh-editor`, after a setup that installed mise's Fresh.

### lazygit's packages

A guest set up while the lazygit role installed Ubuntu's `lazygit` and `git-delta` keeps both,
whose `/usr/bin` programs the wrapper and delta's link in `/usr/local/bin` pass over
([lazygit](roles/lazygit/README.md#limits)). Remove them in each such guest by
`apt-get purge lazygit git-delta`, after a setup that installed mise's pair.

### The tailnet

The maintainer takes these steps once for the tailnet, and 5 and 7 for each host
([tailscale](roles/tailscale/README.md)). Every host shares the client's secret.

1. Paste [policy.hujson](roles/tailscale/policy.hujson) into the console's access controls, before a
   host first advertises its slot and its exit node: the policy approves them only then
   ([Limits](roles/tailscale/README.md#limits)). Paste it again after each change of the file.
   Check in the editor, by Preview rules, that no host reaches anything. Keep a `tests` section
   out of the file: its test refuses one. A host that advertised its slot first waits: approve its
   route by hand on the console's Machines page.
2. Make an OAuth client that may create auth keys, tagged `tag:ws-host`. Its secret shows once.
3. On the Mac, run `ws macos secrets init` again: `fnox.toml` then declares `WS_TAILSCALE_AUTHKEY`.
4. In a clone of the secrets' repository, run `fnox set WS_TAILSCALE_AUTHKEY --provider age` with
   the secret on standard input, and land it by a pull request.
5. On the Mac, run `ws macos servers enroll --server NAME`, whose setup under the secrets joins
   the host to the tailnet. Its Caddy then writes the host's public record by itself. Once the host
   is renamed or retired, delete that record at Cloudflare
   ([The record](roles/caddy/README.md#the-record)), and its node on the console's Machines page.
6. On the console's DNS page, keep the global nameservers empty, and Override DNS servers off, so a
   device's other lookups stay its own. The one host that runs the VPN, whose values set
   `WS_VPN_ENABLED: true` ([The fleet's VPN](roles/ikeward/README.md#the-fleets-vpn)), takes two
   steps more ([The relay](roles/ikeward/README.md#the-relay)): approve its `WS_VPN_FLOORS`, and
   send its `WS_VPN_DOMAINS` to its `WS_VPN_DNS`. Mark that nameserver Use with exit node, so that
   a device on an exit node resolves them too.
7. Behind a home router, forward UDP 41641 to the host ([The router](bare-metal.md#the-router)).

### The DNS token

A host asks Let's Encrypt for its certificate by a DNS record, which Caddy writes by a Cloudflare
token ([caddy](roles/caddy/README.md#the-token)). Make it once, for every host:

1. Add the domain, `WS_DOMAIN`, to Cloudflare as a zone, and set the zone's nameservers at the
   domain's registrar. Keep it for ws alone ([The domain](roles/caddy/README.md#the-domain)).
2. On the profile's API Tokens page, create a custom token with the permissions Zone.DNS:Edit and
   Zone.Zone:Read, on that one zone. It shows once.
3. On the Mac, run `ws macos secrets init` again, so that `fnox.toml` declares `WS_DNS_TOKEN`.
4. Set the token as `WS_DNS_TOKEN`, by steps 4 to 6 of
   [The secrets](../macos/runbook.md#the-secrets). A host's run then seals it and starts Caddy.

To rotate it, take steps 2 and 4 anew, and delete the old token once each host took the new one.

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
unverified, and the ruleset on `main` refuses them.

1. After a guest's first run, run `ws macos servers enroll --server NAME` on the Mac. It adds each
   guest's `/var/lib/ws/keys/guests/GUEST/sign.pub` the account lacks, titled `GUEST@NAME`, by gh.
2. To revoke it, delete the key on GitHub, then the host's `sign.tpm` or `sign.cred`, and
   `sign.pub`, in that directory. Run `ws ubuntu host setup`, which makes a new key. Enroll again.

### A guest's key for GitHub

A guest holds no ssh key for GitHub: its git leads ssh's URLs of GitHub to the host's git proxy
([Git credentials](roles/git/README.md#git-credentials)). A key made there by hand would push by
its account's rights, not the App's token's. To remove one:

1. Find it in `ws ubuntu ssh list` in the guest. `ws-sign` is the host's, not such a key.
2. Run `ws ubuntu ssh remove NAME` there.
3. Delete its `.pub` from the settings on GitHub that hold it, as an authentication or deploy key.

### The author

A guest's git proxy acts on GitHub as the App `ws-author`: its pushes, its pull requests and its gh
([The App's token](roles/gitproxy/README.md#the-apps-token)). The maintainer takes these steps once:

1. Register the GitHub App `ws-author` under `@zadykian`'s account, with no webhook. Give it these
   repository permissions, and no other:
   - read: Administration, Checks, Commit statuses, Discussions and Metadata;
   - read and write: Actions, Contents, Issues, Pull requests, Repository creation and Workflows.

   ws pins the App's client ID, in [app.go](roles/gitproxy/daemon/app.go). An App registered anew has
   another: change it there, by a release.
2. Install it, once, on the repositories that a guest may reach, by Only select repositories, and
   never on the secrets' repository, which a guest could then change.
3. Make its private key, and set it as `WS_GITHUB_APP_PRIVATE_KEY`, a shared value, by steps 3 to 6
   of [The secrets](../macos/runbook.md#the-secrets). Then delete the downloaded file.
4. On each host, run the setup under the secrets, as an enroll does. In a guest,
   `gh api installation/repositories --jq '.repositories[].full_name'` must then list those
   repositories and no other.

### The reviewer

The reviewer guest's git proxy acts on GitHub as the App `ws-review`, apart from
[the author's](#the-author), whose approval GitHub refuses on its own pull request
([The reviewer's token](roles/gitproxy/README.md#the-reviewers-token)). The maintainer takes these
steps once:

1. Register the GitHub App `ws-review` under `@zadykian`'s account, with no webhook. Give it
   Contents read, Pull requests write, and Issues, Checks and Actions read. Note its client ID.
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
6. On the Mac, for a host that already runs, run `ws macos servers enroll --server NAME`, whose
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

4. Run `ws macos secrets init` again, which declares the inputs of the release that brought the
   bot ([The secrets](../macos/runbook.md#the-secrets)).
5. Set the token as `WS_TELEGRAM_TOKEN` and the id as `WS_TELEGRAM_CHAT`, by steps 4 to 6 of
   [The secrets](../macos/runbook.md#the-secrets). Shared values give every host one bot, as each
   message starts with the host's name, and a host's own values give it a bot of its own.
6. On the host, `ws ubuntu host notify test` sends a message.

### The TPM's lockout

Until lockoutAuth is set, any root may clear the TPM and its keys. Set it once, on a TPM host. A
reinstall leaves it set, and step 3 then passes with no other step:

1. Make a random value on the Mac, and keep it there, as in its password manager.
2. Pass it on stdin, never as an argument, which `ps` would show:

   ```sh
   ssh host.NAME 'tpm2_changeauth -c lockout file:-' <<<"$VALUE"
   ```

3. As root on the host, `ws ubuntu host tpm lockout` must print nothing. Until the value is set, it
   prints this step's page.

### The keys' reset

After a TPM is turned on, off or cleared, or the host has a new board, the host's keys fail to
open, and setup fails on them. Then make every key anew:

1. Remove `/var/lib/ws/keys`, `/var/lib/ws/secrets-key`, `/var/lib/ws/secrets`
   and `/etc/credstore.encrypted/ws-*`. Caddy stays up on the token it holds until it restarts.
2. Run `ws ubuntu host setup`, which makes each key and the secrets key again.
3. On the Mac, run `ws macos secrets add NAME` where the host has a profile, which takes its new
   secrets key. Then run `ws macos servers enroll --server NAME`, which sends the fleet key that
   `/var/lib/ws/secrets-key` held, takes the new deploy key, and runs the setup with the secrets.
4. Step 3's enroll added each guest's new signing key beside the old one: delete each old
   `GUEST@NAME` at <https://github.com/settings/keys>.
5. On a host with a TPM, set lockoutAuth again ([The TPM's lockout](#the-tpms-lockout)): a clear
   or a new board leaves it unset.

### SigNoz's volume

ClickHouse's data sits on a volume of fixed size ([The volume](roles/signoz/README.md#the-volume)).
Take each step as root, on the host.

- **To grow it**, raise the smaller of `WS_SIGNOZ_STORAGE_CAP_GIB` and the share in
  `/etc/ws/values.yml`, and run `ws ubuntu host setup`. With no
  `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT`, the share is an eighth of the drive up to 256 GiB, or 25%
  of root where `WS_INCUS_POOL_SOURCE` is set, which a set percent of root alone raises.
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
