# A lost YubiKey

What to do once the YubiKey is lost or stolen. Its key logs in as root everywhere, signs commits and
opens the secrets. Its PINs block after three wrong tries. Where the Mac went with the card, do not
count on them: pinward keeps the PIN on the Mac where its box was checked
([The PIN's prompt](roles/devtools/README.md#the-pins-prompt)). Take the first part the same day, and
the others once a new card is at hand.

## Use

### Take the key out

You need no card for these steps. NAME is a server's name.

1. Log in to each host by the iPad's key ([The iPad](runbook.md#the-ipad)), or at the host's console
   as root, by the password that `ws macos servers add NAME` asked for.
2. In the host's `/etc/ws/values.yml`, name the keys that stay, and leave the card's out. The iPad's
   line is the one of `/root/.ssh/authorized_keys` that ends in `rex@iPad`:

   ```yaml
   WS_KEYS:
     - name: rex-ipad
       key: ecdsa-sha2-nistp256 AAAA... rex@iPad
   ```

3. Run `ws ubuntu host setup`, which writes root's keys whole on the host and in each guest. It names
   the card's key, by its fingerprint, as one that leaves. Then `ws ubuntu host setup --plan` must
   exit 0, and `ssh-keygen -lf /root/.ssh/authorized_keys`, there and in each guest, lists the
   fingerprints that are left. Where the run fails in a guest, its lines start with the guest's name:
   mend it and run setup again.
4. A fork keeps the keys that its parent held. In each guest, `ws ubuntu guest fork list` names its
   forks. Push their work, and end what still runs in each by
   `ws ubuntu guest fork stop --force FORK`. Then remove it by `ws ubuntu guest fork remove FORK`.
5. End the sessions that are open, as they outlive the key:
   - on the Mac, where you still have it, `ssh -O exit host.NAME` for each server, which takes its
     guests' along. It says `No such file or directory` where none is open. The path by the public
     address has a connection of its own
     ([One login to a machine](roles/ssh/README.md#one-login-to-a-machine));
   - on each host, `loginctl list-sessions`, then `loginctl terminate-session ID` for each session of
     class `user` or `user-early` but your own, which `echo $XDG_SESSION_ID` prints. The list must
     then hold no other of these classes. The one of class `manager-early` is systemd's own, no
     login, and stays;
   - in each guest, the same, or from its host by
     `incus exec GUEST -- loginctl list-sessions` and
     `incus exec GUEST -- loginctl terminate-session ID`.
6. At <https://github.com/settings/keys>, delete the card's signing key, titled by the card's name in
   `WS_KEYS`. Commits that GitHub verified by it stay verified.
7. ws's own list names the lost card until step 3 of [the next part](#let-a-new-card-in) takes it
   out by a release:
   - before step 3 there, run no `ws macos setup` on the Mac, no `ws update` and no `servers` command
     that adds, enrolls or removes a server. Each adds the lost card's signing key to GitHub again,
     but where `WS_KEYS` names the new card alone, as [that part](#let-a-new-card-in) says for a
     release that fails;
   - add no server and reinstall none before the Mac runs that release, even with its `WS_KEYS` set.
     A new host takes ws's own list, so the lost card would log in there as root.

### Let a new card in

1. Make the new card's keys and set its touch, by steps 1 and 2 of
   [The YubiKey](runbook.md#the-yubikey). Print its key by the command of step 3 there.
2. In a guest, logged in by the iPad, put the card in the lost one's place in ws's own list,
   [loginkeys](../internal/loginkeys/loginkeys.go), under the same name, `yubikey-5c-nano`. Put its
   fingerprint, which `ssh-keygen -lf FILE` prints, in `loginkeys_test.go` beside it. Land the pull
   request on GitHub, and tag a release from the guest, whose own key signs both
   ([Cutting a release](../.github/workflows/release.md#cutting-a-release)).
3. Once the release is out, run `ws update` on the Mac, in a terminal, and then on each host, by the
   iPad. The Mac then offers the new card to the servers, trusts it for commits and adds it to GitHub
   as a signing key. A host refuses while work runs there: run it again once that ended.
4. On each host that runs the new release, take the list of `WS_KEYS` out of `/etc/ws/values.yml`,
   and run `ws ubuntu host setup`. Then `ws ubuntu host setup --plan` must exit 0.
5. Run `ssh -o ControlPath=none host.NAME`, which must log in with the new card's PIN and a touch.
6. On the Mac, delete the lost card's line in `/etc/ws/allowed_signers` through sudo, so that git
   there trusts no new commit of its key ([The signing key](roles/git/README.md#the-signing-key)).
   Both lines end in the same name, and the new card's comes first. GitHub's page of keys must not
   list the lost card's key.

Keep this order: a host's own list, the iPad alone, must stay until that host runs the new release.
ws's own list there names the lost card until then. With the host's list out sooner, any setup, as
the hourly one after a change of the secrets, would let the lost card in again.

Where a release fails, log the new card in without one. Add its line beside the iPad's in each host's
list, and run `ws ubuntu host setup` there. On the Mac, set `WS_KEYS='[...]'` with its line for each
`ws macos` command until the release, `ws macos setup` first, as ws's own list still names the lost
card ([The cards' keys](roles/ssh/README.md#the-cards-keys)).

### Give the secrets a new card

The hosts keep their secrets meanwhile. The backup's secret line, which
`ws macos secrets init` printed once, opens each value in place of the lost card. No command of ws's
puts another card in a started repository, so this goes by hand, after
[the card is let in](#let-a-new-card-in), as the commits need its signature.

1. In an editor, add the backup's line to fnox's key file, `~/.config/fnox/age.txt` unless
   `FNOX_AGE_KEY_FILE` names another. Take the lost card's line out, which starts with
   `AGE-PLUGIN-YUBIKEY-1`. Never give the backup's line as an argument.
2. With the new card alone plugged in, make its age identity, which asks for its PIN and a touch.
   The second command must print a recipient that starts with `age1tag1`:

   ```sh
   age-plugin-yubikey --generate --type tag --name ws-secrets --pin-policy once --touch-policy always
   age-plugin-yubikey --list
   ```

3. Clone the secrets' repository and switch to a new branch, as step 1 of
   [A change by hand](runbook.md#a-change-by-hand) says. In `fnox.toml`, put the new recipient in place of
   `nano`'s, and delete the line `fleet`. `fleet.age` is sealed to the lost card, so step 5 seals a
   new one:

   ```toml
   [providers.age.recipients]
   nano = "age1tag1..."
   backup = "age1..."
   ```

4. Commit `fnox.toml`, signed by the new card, and land it by steps 3 and 4 of
   [A change by hand](runbook.md#a-change-by-hand).
5. Run `ws macos secrets init`. It makes a new fleet key, seals `fleet.age` to the new card and the
   backup, encrypts each value again and lands the change. Until step 7, each host's hourly
   fetch fails, as it opens no value, and the bot says so. The host runs on what it has.
6. Take the backup's line out of the key file, and keep it where no card is needed to read it.
7. For each server, run `ws macos servers enroll NAME`, which must exit 0. It opens `fleet.age`
   by the new card's PIN and touch, which proves the card, and sends the host the new fleet key.

## Limits

- Until a second YubiKey is bought, the iPad's key and a host's console are the only ways in once the
  card is lost. A second card in `WS_KEYS` logs in and signs beside the first, but the secrets take
  one card alone, `nano`.
- The repository's history keeps the old values sealed to the lost card. Where somebody may know its
  PIN, make each value anew at its source. Then enroll each server again. Steps 1 and 2 of
  [After remove](roles/secrets/README.md#after-remove) are the same.

## See also

- [The Mac's runbook](runbook.md)
- [SSH](../ubuntu/roles/security/README.md#ssh), for the keys that root takes
- [The recipients](../ubuntu/roles/secrets/README.md#the-recipients), for what opens each value
