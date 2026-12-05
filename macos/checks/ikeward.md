# The trials of ikeward's switch

These are the three trials of ikeward's switch, 12 to 14, the last of [the Mac's](README.md). That
page says how a trial runs and what [ikeward.sh](ikeward.sh) prints.

Trials 12 to 14 need the release of ikeward that setup's pin names. They need a server whose
secrets hold [the VPN's keys](../values/README.md#the-vpns-keys) and the Nano.
[ikeward's own trials](https://github.com/zadykian/ikeward/issues/51) are apart. A trial of the
three that fails ends in [the role's page](../roles/ikeward/README.md).

**12. A reboot while on.**

- Where: the Mac, on. Reboot, log in without a run of setup, and run `ikeward.sh 12 booted`. Run
  `ws macos ikeward off` and `ikeward.sh 12 off`.
- It checks: ikeward is not on. Status exits 1 where the names' files of ikeward stand, which a
  reboot leaves, and it prints them. After `off`, status exits 5 and none stands.
- Passes: every line is `ok`. By hand, `scutil --dns` lists no resolver for ikeward's domains.
- A failure changes: ikeward's `off`.

**13. `install` from the real secrets.**

- Where: the Mac, with a YubiKey for the Nano. Run `ws macos ikeward install`, and count the
  touches and the PIN's asks. Then `ikeward.sh 13`.
- It checks: `/var/run` holds no `ws-ikeward`, `.p12` or `.sswan`. `/etc/ikeward` is root's, and
  ikeward is installed and off. It prints what the directory holds.
- Passes: every line is `ok`. By hand, three PINs and three touches, one of each a read, no prompt
  of sudo beside the keys, and `sudo /usr/local/sbin/ikeward status` exits 5.
- A failure changes: [the install](../roles/ikeward/README.md#the-install).

**14. Setup's run while on changes nothing.**

- Where: the Mac, on by `ws macos ikeward on`. Run `sudo -k` and `ws macos setup`, in one terminal,
  then `ikeward.sh 14`.
- It checks: ikeward is on, and status exits 0. Setup's plan exits 0, mise finds nothing missing,
  and sudo asks for a password: the run called none.
- Passes: every line is `ok`, and the run asked no password.
- A failure changes: [the unit](../roles/ikeward/README.md#the-unit) of the copy.
