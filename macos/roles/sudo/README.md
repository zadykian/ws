# sudo on the Mac

The `sudo` role lets Touch ID answer sudo, so that a first setup, an upgrade and the VPN's uninstall
take a fingerprint in place of the password. It writes `/etc/pam.d/sudo_local`, root's and readable
by all, with ws's header and the line `auth sufficient pam_tid.so`.

## Use

After setup, run `sudo -k` and then `sudo true` in Terminal.app, at the Mac: Touch ID asks for a
finger. Where no sensor answers, sudo asks for the password, as before.

## Limits

- ws owns `sudo_local` whole: each run replaces a change made there, and a file of a person's too.
  The Mac is reset to a clean macOS before ws sets it up, and a clean macOS holds
  `sudo_local.template` alone.
- macOS's `/etc/pam.d/sudo` includes `sudo_local`, and an update of macOS keeps it but replaces
  `sudo` itself. So the line goes in `sudo_local`, never in `sudo`.
- pam_tid answers in the person's GUI session alone. Over ssh, with the lid shut, or under tmux,
  sudo asks for the password.
- In Rex, sudo may ask for the password, which stands. Terminal.app is the place where a
  fingerprint answers ([rex](../rex/README.md)).
- Not pam_reattach: Homebrew's module, which would let tmux take a fingerprint, is a file of the
  user's that root would run, which [the frame](../frame/README.md#roots-paths) bars.

## See also

- [The Mac's checks](../../checks/README.md): trial 19 reads the file, and tries sudo in
  Terminal.app and in Rex.
