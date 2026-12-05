# The trials of ikeward's switch

These are the five trials of ikeward's switch, 13 to 17, the last of [the Mac's](README.md). That
page says how a trial runs and what [ikeward.sh](ikeward.sh) prints.

Trials 13 to 17 need the release of ikeward that setup's pin names. They need a server whose
secrets hold [the VPN's keys](../values/README.md#the-vpns-keys), the Nano and an up tunnel.
[ikeward's own trials](https://github.com/zadykian/ikeward/issues/51) are apart. A trial of the five
that fails ends in [the role's page](../roles/ikeward/README.md).

**13. One certificate behind the server's router.**

- Where: the Mac and the real server, the tunnel up, and the server behind its router with the VPN
  profile's certificate. `ikeward.sh 13`, then `ws macos ikeward on`, then `on --force`.
- It checks: a daemon has a tier other than `none`, and `ws macos ikeward status` prints a guard
  that refuses. It prints the daemons' tiers and the status.
- Passes: every line is `ok`, `on` refuses and names the certificate, and `on --force` passes.
- By hand, note: what the server's `ikeward status`, `wg` and `journalctl -u strongswan.service`
  show, and what the Mac's pings do, after `--force`. The two take turns on one address. Then `ws
  macos ikeward off`.
- A failure changes: the guard of [ikeward](../roles/ikeward/README.md#the-guard).

**14. The server comes back while on.**

- Where: the Mac, on, started while the server's tunnel was down. Bring the server back, wait for
  a path, and run `ikeward.sh 14`. Take it down again, and run `ikeward.sh 14 down`.
- It checks: `status` exits 1 with a `warning:` that names `off`. Then, once the daemon's tier reads
  `none`, it exits 0 with none. The script waits up to 120 s for that tier, which outlives the
  server by about 45 s.
- Passes: every line is `ok`. Record what the Mac's pings do between: the page says
  that its VPN goes silent, and that `status` is the one way to learn it.
- A failure changes: the status of [ikeward](../roles/ikeward/README.md#the-status).

**15. A reboot while on.**

- Where: the Mac, on. Reboot, log in without a run of setup, and run `ikeward.sh 15 booted`. Run
  `ws macos ikeward off` and `ikeward.sh 15 off`.
- It checks: ikeward is not on. Status exits 1 where the names' files of ikeward stand, which a
  reboot leaves, and it prints them. After `off`, status exits 5 and none stands.
- Passes: every line is `ok`. By hand, `scutil --dns` lists no resolver for ikeward's domains.
- A failure changes: ikeward's `off`.

**16. `install` from the real secrets.**

- Where: the Mac, with a YubiKey for the Nano. Run `ws macos ikeward install`, and count the
  touches and the PIN's asks. Then `ikeward.sh 16`.
- It checks: `/var/run` holds no `ws-ikeward`, `.p12` or `.sswan`. `/etc/ikeward` is root's, and
  ikeward is installed and off. It prints what the directory holds.
- Passes: every line is `ok`. By hand, three PINs and three touches, one of each a read, no prompt
  of sudo beside the keys, and `sudo /usr/local/sbin/ikeward status` exits 5.
- A failure changes: [the install](../roles/ikeward/README.md#the-install).

**17. Setup's run while on changes nothing.**

- Where: the Mac, on by `ws macos ikeward on --force` with the tunnel up. Run
  `sudo -k` and `ws macos setup`, in one terminal, then `ikeward.sh 17`.
- It checks: ikeward is on, and status exits 1 with the guard's warning alone. Setup's plan exits
  0, mise finds nothing missing, and sudo asks for a password: the run called none.
- Passes: every line is `ok`, and the run asked no password.
- A failure changes: [the unit](../roles/ikeward/README.md#the-unit) of the copy.
