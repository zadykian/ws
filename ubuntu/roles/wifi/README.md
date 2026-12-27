# wifi

The `wifi` role keeps a host's wireless links out of the kernel's power save. With it on, the radio
idles between beacons and holds each packet that comes in, so ssh, the forwarded ports and
Tailscale lag. netplan has no key for it, and neither networkd nor wpa_supplicant sets it.

## Use

A host with a wireless link takes the role with no value: `ws ubuntu host setup` turns power save
off wherever it runs. It sets up:

- the package `iw`, which holds the kernel's switch;
- `/etc/udev/rules.d/90-ws-wifi.rules`, which turns power save off on each wireless link that the
  kernel adds, so that a boot and a new card get it;
- `ws ubuntu host wifi`, run by the unit `state/wifi-power-save`, which reads each link's power
  save by `iw dev LINK get power_save` and turns it off where on. A first run needs no boot,
  and a second changes nothing.

A wireless link is one of `/sys/class/net` that holds `wireless`, the when-fact `wireless`. A host
without one, as a cloud VM or CI's runner, takes neither the package nor the rule. Its setup prints
no line of the role, as mise writes no unit that reads in sync, and an off unit does. There,
`ws unit read state/wifi-power-save` in `/opt/ws/ubuntu/host` says why each unit is off. A guest
shares its host's kernel, and the host sets the power save: no guest loads a unit of the role, and
each unit stays off in a container.

## Limits

- The Wi-Fi's name and password stay the installer's
  ([The Wi-Fi](../../bare-metal.md#the-wi-fi)). No value of ws names them.
- The regulatory country is left to the driver, as the installer sets none.
- A link whose power save `iw` cannot read or set, such as one whose driver lacks the switch,
  fails the run and names the link.
- A driver that turns power save back on by itself, as at a resume, keeps it on until the next
  run.
- CI's `host` job has no wireless link, so it checks the skip alone, by `ws unit read`. The home
  server's `ws ubuntu host setup --plan` checks the rest.

## See also

- `ws ubuntu host wifi --help`: the step.
- [The kind's facts](../../../engine/core/kind/README.md#the-specs), `wireless` among them.
