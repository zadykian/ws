# The Mac's values

Each of the Mac's servers is a host, a machine on the LAN or a cloud VM, with a values file on the
Mac. The file names the Mac's ways to the server. A guest has no file: the Mac reaches it through
its host. The Mac's own file, `/etc/ws/values.yml`, holds the keys of the Mac itself.

## Use

### The server's file

1. Run `ws macos servers add NAME`, which writes the file with the server's slot, and a cloud VM's
   way ([A new server](../../README.md#a-new-server)).
2. Add the rest to its `values.yml`, as root, as for ws, the first server:

   ```yaml
   WS_SLOT: 0
   WS_CABLE_SERVICE: USB 10/100/1G/2.5G LAN
   ```

   - `WS_TARGET`: `lan` by default, a machine on the router's LAN, or `cloud`, a VM at a provider.
   - `WS_SLOT`: the host's slot, the smallest that no other server held at the add, and 0 where
     the file sets none.
   - `WS_REMOTE` and `WS_REMOTE_SSH_PORT`: a cloud VM's name or address, which only its provider
     knows, and its SSH port, 22 by default.
   - `WS_CABLE_SERVICE` and `WS_CABLE_INTERFACE`: the cable of a machine on the LAN, none by
     default ([The cable](../README.md#the-cable)).

3. Run `ws macos values check`, which names each bad or missing key with its file. Setup and each
   plan run it first too.

`WS_SERVERS` names another directory for the files, the user's.

### The Mac's own file

`/etc/ws/values.yml` is root's, of the same form, and may be missing:

- `WS_VPN`: `true` by default, or `false`, where the Mac takes no VPN's profile.
  `ws macos vpn install` refuses then, and a profile that stands stays until
  `ws macos vpn uninstall` ([vpn](../roles/vpn/README.md)).

`ws macos values check` reads it beside the servers' files.

### A cloud VM

A cloud VM takes the cloud-config that `ws macos servers add NAME --target cloud` prints, as
[A new server](../../README.md#a-new-server) says. Its root takes the Mac's key alone, and it
leaves no user but root. A provider that takes no cloud-config has no written path.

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
  - `WS_CABLE_SERVICE`, as the cable reaches one server;
  - `WS_SLOT`, as each host's guests are the subnet of its slot;
  - `WS_REMOTE_SSH_PORT` behind one `WS_REMOTE`, as the router forwards a port to one server.

  A refused file fails every unit's read, and its error names `ws macos servers remove NAME`.

## See also

- [The Mac](../README.md).
- [The VPN by macOS's own client](../roles/vpn/README.md).
