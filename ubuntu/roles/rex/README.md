# rex

The `rex` role installs Rex, by Superlogical, on a guest, from Superlogical's apt repository. Its
lines sit in [`mise.guest.toml`](mise.guest.toml) alone, as a host runs no Rex
([The frame](../frame/README.md)). The package starts no server as it installs.

## The source

mise writes the source as `/etc/apt/sources.list.d/mise-rex.sources`, with the key inline:
`https://pkgs.superlogical.com/rex/apt`, suite `stable`, component `main`, as Rex's installer
writes it. mise takes the key, the binary keyring that the installer fetches, only where its primary
fingerprint is `E286 36AC 7190 5C6D DE40 C1ED FAA6 B80F 6413 07A7`, "Superlogical Package Signing":
a changed key fails the run. Its signing subkey expires on 2028-09-17. An HTTPS source never
passes through the host's apt cache ([aptcache](../aptcache/README.md#what-it-serves)).

ws runs no installer of Superlogical's, a script piped to root's shell, nor a `.deb` pinned by its
SHA-256, which would hold each release back until ws changes. apt checks the repository's signature
at every update.

## The pin

Ubuntu's `universe` holds another `rex`, a Perl tool of a higher version, which apt would take.
[`files/preferences`](files/preferences), as `/etc/apt/preferences.d/rex`, holds the installer's two
records: `rex` at 1001 from the origin `pkgs.superlogical.com`, and at -1 from any other. mise
writes it in the files' `pre-packages` phase, before it adds the source and installs the packages.
So a run installs Superlogical's `rex` or fails. The package's own scripts rewrite the file only
where it holds the first record alone, so they leave ws's.

A later release of Rex waits for `mise bootstrap packages upgrade`, as for any `latest` package of
mise's. unattended-upgrades takes none: its origins are Ubuntu's, and the second record keeps
Ubuntu's `rex` out.

## The package's own

The package adds the system account `rex`, with its home `/var/lib/rex`, mode 0700, and leaves
its four system units disabled. Its conffile `/etc/ssh/ssh_config.d/50-rex.conf` acts on every
account's ssh client on the guest: where `TERM` is `xterm-rex` and no `~/.config/rex/ssh_config`
exists, ssh sends `TERM=xterm-256color`. ws leaves each as the package made it.

## Lingering

`state/rex-linger` turns lingering on for root, so that root's systemd starts at boot rather than
at the first login, and the unit starts it now. Without it, root's systemd would end Rex's server
and its sessions at the last logout. claude's restore waits on it too
([Sessions after a reboot](../claude/README.md#sessions-after-a-reboot)).
