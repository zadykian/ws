# The Mac's firewall

The `firewall` role turns macOS's Application Firewall on and has it block all incoming
connections. A guest holds no filter of its own
([No filter](../../../ubuntu/roles/security/README.md#no-filter)), and a host's ufw lets every
outgoing packet out. So root on a server could open a connection to the Mac over the cable, the
LAN or the tailnet, and the Mac's own firewall keeps it from that.

## Use

To see both states, run:

```sh
/usr/libexec/ApplicationFirewall/socketfilterfw --getglobalstate
/usr/libexec/ApplicationFirewall/socketfilterfw --getblockall
```

## Limits

- A firewall turned off by hand comes back at the next `mise bootstrap`.
- Block-all ignores the allow list of programs. The Mac's sharing services, Screen Sharing, File
  Sharing and AirPlay among them, get no connection in. The basic services, such as DHCP, Bonjour
  and IPsec, still do.
- The tailnet and the cable keep working, as the Mac speaks first and a reply passes. Bonjour
  passes, so the Mac still resolves a host's `NAME.local`.

## See also

- [The Mac's checks](../../checks/README.md): trial 8 runs under the firewall.
