# tailscale

The `tailscale` role puts a host on a tailnet, Tailscale's network of nodes under one policy. A
host is a node, tagged `tag:ws-host`, which a device of the tailnet reaches from any network, and
which offers its guests' addresses as a route. A guest runs no tailscaled.

## Use

The runbook gives the steps by hand ([The tailnet](../../runbook.md#the-tailnet)): paste the
policy into the console, make the OAuth client, and store its secret.

### The input

The OAuth client's secret, `tskey-client-...`, is the host's secret input `WS_TAILSCALE_AUTHKEY`
([Secret inputs](../frame/README.md#secret-inputs)), a value that every host shares, set by
`fnox set WS_TAILSCALE_AUTHKEY --provider age`. A host's profile may hold its own, which wins. Run
the secrets task to join the node. The secret never expires, and a node under a tag holds no key
that expires, where an auth key would last 90 days at most.

### The policy

[policy.hujson](policy.hujson) is the tailnet's policy, which you paste into the console's access
controls. ws never sends it.

- A member's device reaches each port of any node and of any route that the console approved.
  Those are the hosts, their slots in `10.99.0.0/20`, and the VPN's floors that a host relays
  ([The relay](../ikeward/README.md#the-relay)). Members reach one another too, which the
  maintainer accepts. SSH stays sshd's, by key.
- The policy approves each slot's route by itself, and no exit node. A floor waits for the
  console, as a VPN's range never enters the file.
- A host reaches nothing.
- A host keeps its network map while the control server is down, where the tailnet's plan grants
  it.

### The routes

A host advertises its slot's `10.99.H.0/24`, H its `WS_SLOT`, and a device of the tailnet reaches a
guest at its address in it ([the guests' addresses](../incus/README.md#the-hosts-slot)). The node
masquerades nothing, so a guest sees the device's own address
([what reaches it](../incus/README.md#what-reaches-it)).

A host with `WS_IKEWARD_PROFILE` advertises its `WS_IKEWARD_FLOORS` too, and relays the VPN to the
tailnet's members ([The relay](../ikeward/README.md#the-relay)). The tailnet serves a floor once
the console approves it by hand. A change of floors advertises again at the next run.

### The check

`ws ubuntu host tailscale check` prints a line for each problem, and exits 1 where any stands.
The node may not be `Running`, or the tailnet may not serve one of the host's routes, its slot or
a floor, as the admin has not approved it. A host that no run joined with a key, as CI's, passes
with a note. The doctor's check `tailnet` runs it ([doctor](../doctor/README.md)).

## Limits

### The command

- A run without the secrets task, as CI's, joins no node and says so. So does a host with no
  client.
- A run that holds the key writes `/var/lib/ws/tailscale-up`, before it joins, and nothing removes
  it: the check reads the node from then on.
- The role's settings win over the node's. They give no rule of tailscaled's in the host's
  netfilter, no DNS and no route from the tailnet, and no auto-update. A change made by
  `tailscale set` goes at the next run.
- A host that advertised its route before the policy approved it waits for the console's click,
  or advertises again.

### The package

The package comes from Tailscale's own repository, and the role pins no version. Unattended
upgrades install each release within a day, as Tailscale's own updater is off.

The package's unit holds no OOM score, so a drop-in gives tailscaled -500, under the guests'
([incus](../incus/README.md#the-host-before-the-guests)). The run that first writes it restarts
tailscaled once, which drops the tailnet for seconds.

### The port

tailscaled's UDP port, 41641, comes in from any address, so that a device reaches the host directly
where a NAT allows it. A device behind a NAT that blocks it goes through Tailscale's relays. Where a
home router sends the port on to the host, such a device reaches it directly too, and
`ws macos servers list` on the Mac shows the link as `direct`. mise keeps a rule that leaves its
config, so removing this one takes `state = "absent"` first.

## See also

- [incus](../incus/README.md#the-hosts-slot), for the slots and the guests' addresses.
- [The Mac's Tailscale](../../../macos/roles/tailscale/README.md).
