# The trials of ikeward's switch

These are the six trials of ikeward's switch, issue 1753, the last of [the Mac's](README.md). That
page says how a trial runs and what [ikeward.sh](ikeward.sh) prints.

Trials 12 to 17 need the release of ikeward that setup's pin names. They need a server whose
secrets hold [the VPN's keys](../values/README.md#the-vpns-keys), the Nano, an up tunnel and the
network that it reaches. NETWORK below is one of that server's `WS_IKEWARD_FLOORS` and of its
`WS_TUNNEL_NETWORKS`, as `10.0.0.0/16`.
[ikeward's own trials](https://github.com/zadykian/ikeward/issues/51) are apart. A trial of the six
that fails ends in
[the role's page](../roles/ikeward/README.md) or [the tunnel's](../roles/tunnel/README.md).

**12. The switch moves the networks, and none goes in clear.**

- Where: the Mac, and `ping NETWORK's host` in a loop in a second terminal. Run `ikeward.sh 12
  daemon NETWORK...`. Start `sudo tcpdump -i IFACE -w /tmp/uplink.pcap`, IFACE the uplink that
  `route -n get default` names. Run `ws macos ikeward on --force`, as the guard refuses an up
  tunnel (trial 13), and, after a minute, `ikeward.sh 12 on NETWORK...`. Then run `ws macos
  ikeward off`, stop the capture, and run `ikeward.sh 12 daemon NETWORK...` and `ikeward.sh 12 clear
  /tmp/uplink.pcap NETWORK...`. Remove the capture.
- It checks: before `on`, ikeward is off, no yield stands and a daemon's utun carries each network.
  While on, status exits 1, and its one warning is the guard's: the tunnel stays up, so the server
  answers by a path. The yield names each network, and its own route is a reject, its floor. A utun
  that no daemon owns carries it over the floor, by the grant or its halves. After `off`, a daemon
  carries them again. What carries a network is what carries its first host, as `10.0.0.1`. The
  capture holds packets, and none goes to a network: an encrypted packet goes to the server.
- Passes: every line is `ok`. By hand, the pings never stop for more than a few seconds.
- Record: the packets in clear, where the count is not 0, and the step that sent them. [The
  tunnel's yield](../roles/tunnel/README.md#a-yield) leaves one step in clear, between a network's
  delete and its reject. The script fails on any packet: one a network is that gap, more says that
  the reject did not hold.
- A failure changes: [tunnel](../roles/tunnel/README.md)'s yield or [ikeward](../roles/ikeward/README.md)'s order.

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
- Passes: every line is `ok`. Record what the Mac's pings to NETWORK do between: the page says
  that its VPN goes silent, and that `status` is the one way to learn it.
- A failure changes: the status of [ikeward](../roles/ikeward/README.md#the-status).

**15. A reboot while on.**

- Where: the Mac, on. Reboot, log in without a run of setup, and run `ikeward.sh 15 booted
  NETWORK...`. Run `ws macos ikeward off` and `ikeward.sh 15 off`.
- It checks: ikeward is not on, the yield file is gone and a daemon carries each network. Status
  exits 1 where the names' files of ikeward stand, which a reboot leaves, and it prints them. After
  `off`, status exits 5 and none stands.
- Passes: every line is `ok`. By hand, `scutil --dns` lists no resolver for ikeward's domains.
- A failure changes: ikeward's `off` or the tunnel's yield file, which `/var/run` should clear.

**16. `install` from the real secrets.**

- Where: the Mac, with a YubiKey for the Nano. Run `ws macos ikeward install`, and count the
  touches and the PIN's asks. Then `ikeward.sh 16`.
- It checks: `/var/run` holds no `ws-ikeward`, `.p12` or `.sswan`. `/etc/ikeward` is root's, and
  ikeward is installed and off. It prints what the directory holds.
- Passes: every line is `ok`. By hand, three PINs and three touches, one of each a read, no prompt
  of sudo beside the keys, and `sudo /usr/local/sbin/ikeward status` exits 5.
- A failure changes: [the install](../roles/ikeward/README.md#the-install).

**17. Setup's run while on changes nothing.**

- Where: the Mac, on by `ws macos ikeward on --force` with the tunnel up, as in trial 12. Run
  `sudo -k` and `ws macos setup`, in one terminal, then `ikeward.sh 17`.
- It checks: ikeward is on, and status exits 1 with the guard's warning alone, as in trial 12. The
  yield stands. Setup's plan exits 0, mise finds nothing missing, and sudo asks for a password: the
  run called none.
- Passes: every line is `ok`, and the run asked no password.
- A failure changes: [the unit](../roles/ikeward/README.md#the-unit) of the copy.
