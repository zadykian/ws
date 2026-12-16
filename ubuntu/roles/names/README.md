# names

The `names` role gives a device of the tailnet the host's names. dnsmasq, as `ws-names.service`,
answers each name under `HOST.DOMAIN` with the host's own address in its slot, where the host
serves its sites, and refuses every other name. HOST is the host's name, `/etc/hostname`,
and DOMAIN is `WS_DOMAIN` ([caddy](../caddy/README.md#the-domain)).

## Use

### The address

The host's address in its slot, `10.99.H.B`, sits on the dummy link `ws-names`, which networkd
makes. H is the host's slot, `WS_SLOT`, and B the last byte of `WS_INCUS_BRIDGE_ADDRESS`'s
address: `10.99.0.1` by default. It lies in the slot's route to the tailnet
([the host's slot](../incus/README.md#the-hosts-slot)), off the bridge, whose addresses Incus sets
whole. So no guest takes B: the values refuse a guest whose address ends in `.B`, which only a
bridge wider than /24 allows, and never pick one.

ufw lets UDP and TCP 53 in from `tailscale0` to that address alone, so no guest asks it.

### The answers

- An A query of `HOST.DOMAIN` or a name under it gives `10.99.H.B`, for 300 seconds.
- AAAA and HTTPS queries of those names, which a browser sends beside each A, give an empty
  answer, not a refusal.
- Every other name is refused: dnsmasq forwards nothing.

dnsmasq binds the address by `--bind-dynamic` once the link holds it. Until then it runs with no
socket and logs nothing.

### The check

`ws ubuntu host names check` asks the service at the slot address, as a device of the tailnet
does. It wants the A of `HOST.DOMAIN` and of a name under it, no address for the AAAA, and none
for a name outside the zone. It prints a line for each that differs, and exits 1 where any does.
Go's resolver reads no TTL, and gives an empty answer as it gives a name not found, so the check
reads less than the list above. The doctor's check `names` runs it ([doctor](../doctor/README.md)).

### The tailnet's entry

A device asks the host through the tailnet's split DNS, which the console sets for each host
([The tailnet](../../runbook.md#the-tailnet)). ws never sends the tailnet's settings. The Mac
takes the tailnet's DNS ([Tailscale on the Mac](../../../macos/roles/tailscale/README.md)).

## Limits

- HOST must be one DNS label of lower case: letters, digits and dashes, with no dash at either
  end. The unit's plan fails another name, and an empty one, as the host's name reaches dnsmasq's
  flags and each name under it. Rename such a host by `hostnamectl hostname NAME`. The host's
  secrets' profile, `fnox.HOSTNAME.toml`, goes by the name too, so rename it in the secrets'
  repository, and change the tailnet's entry.
- A guest at byte B, on a bridge wider than /24, fails the values until it moves: give it another
  address in `WS_INCUS_GUESTS`.
- The role takes the package `dnsmasq-base`, the binary alone. The package `dnsmasq` would run a
  service of its own on every address.
- Incus's own dnsmasq stays the bridge's: `raw.dnsmasq` there turns its AppArmor profile off, and a
  missing listen address would stop the guests' DHCP too.

## See also

- [The runbook](../../runbook.md#the-tailnet), for the tailnet's entry.
- [tailscale](../tailscale/README.md), for the slot's route.
