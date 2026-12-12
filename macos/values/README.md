# The Mac's values

Each of the Mac's servers is a host, a machine on the LAN or a cloud VM, with a values file on the
Mac. The file names the Mac's ways to the server and the networks of the server's VPN. A guest has
no file: the Mac reaches it through its host.

## Use

### The server's file

1. Run `ws macos servers add NAME`, which writes the file with the server's slot, and a cloud VM's
   way ([Answers](../runbook.md#answers)).
2. Add the rest to its `values.yml`, as root, as for ws, the first server:

   ```yaml
   WS_SLOT: 0
   WS_CABLE_SERVICE: USB 10/100/1G/2.5G LAN
   WS_IKEWARD_DNS: 10.30.0.53
   WS_IKEWARD_DOMAINS: corp.example lab.corp.example
   WS_IKEWARD_FLOORS: 10.30.0.0/16 192.0.2.0/24
   ```

   - `WS_TARGET`: `lan` by default, a machine on the router's LAN, or `cloud`, a VM at a provider.
   - `WS_SLOT`: the host's slot, the smallest that no other server held at the add, and 0 where
     the file sets none.
   - `WS_REMOTE` and `WS_REMOTE_SSH_PORT`: a cloud VM's name or address, which only its provider
     knows, and its SSH port, 22 by default.
   - `WS_CABLE_SERVICE` and `WS_CABLE_INTERFACE`: the cable of a machine on the LAN, none by
     default ([The cable](../README.md#the-cable)).
   - `WS_IKEWARD_DNS`, `WS_IKEWARD_DOMAINS` and `WS_IKEWARD_FLOORS`:
     [the VPN's keys](#the-vpns-keys), none by default.

3. Run `ws macos values check`, which names each bad or missing key with its file. Setup and each
   plan run it first too.

`WS_SERVERS` names another directory for the files, the user's.

### A cloud VM

1. Give the provider the cloud-config that `ws macos servers add NAME --target cloud` prints. Its
   root takes the Mac's key alone, and it leaves no user but root.
2. Let TCP `WS_REMOTE_SSH_PORT` in at the provider's firewall.
3. Where the provider takes no cloud-config, set the VM up by hand, as
   [the server's runbook](../../ubuntu/runbook.md#the-steps-by-hand) says.

### The VPN's keys

The three keys name the networks that ikeward takes on the Mac, from the profile of the server
whose file holds them. They come together, each on one line.

- `WS_IKEWARD_DNS`: the VPN's resolver, an address inside a floor.
- `WS_IKEWARD_DOMAINS`: the domains whose names go to that resolver, split by blanks.
- `WS_IKEWARD_FLOORS`: the networks that ikeward holds while on, split by blanks, each a /8 to a
  /31. A floor must take every range that the VPN grants, as ikeward routes a grant inside a floor
  alone. For one address, give its /31: macOS's one table would let a grant's route replace a /32.

### A move to another target

1. Set `WS_TARGET`, remove the keys of the old target's ways, and name the new one's.
2. Run `ssh-keygen -R host.NAME`, and `ssh-keygen -R GUEST.NAME` for each guest, as the new
   machine offers other host keys.
3. Set the machine up, as [the server's runbook](../../ubuntu/runbook.md) says.
4. Run `ws macos setup`.

### A server's removal

Run `ws macos servers remove NAME`. It changes nothing on the server. Where its bootstrap fails, run
it again to end the removal. Where NAME held the cable, give the service DHCP again by hand
([The cable](../README.md#the-cable)). Then make anew what the host opened
([After remove](../roles/secrets/README.md#after-remove)).

## Limits

- ws reads one form of YAML: `KEY: value` on a line. A quoted key, a space before the colon, a flow
  map, a value wrapped over lines and a `---` marker are refused. A key with an empty value counts
  as missing.
- Two servers may not share:
  - `WS_IKEWARD_DNS`, as ikeward serves the profile of one server;
  - `WS_CABLE_SERVICE`, as the cable reaches one server;
  - `WS_SLOT`, as each host's guests are the subnet of its slot;
  - `WS_REMOTE_SSH_PORT` behind one `WS_REMOTE`, as the router forwards a port to one server.

  A refused file fails every unit's read, and its error names `ws macos servers remove NAME`.
- A floor wider than /8 would take the VPN server's own traffic. While the VPN is on, a floor over
  a server's address cuts the Mac's path to that server.

## See also

- [The Mac](../README.md).
- [ikeward on the Mac](../roles/ikeward/README.md).
