# The Mac's values

Each of the Mac's servers is a host, bare metal or a cloud VM, with a values file on the Mac.
The file names the Mac's ways to the server. A guest has no file: the Mac reaches it through its
host.

## Use

### The server's file

1. Run `ws macos servers add NAME --target metal --volume VOLUME --address PUBLIC --port PORT`,
   or `ws macos servers add NAME --target cloud --address ADDRESS --port 22 --pool-source DEV`. It
   writes the file with the server's slot, and its public address and port
   ([A new server](../../README.md#a-new-server)).
2. To change a key later, edit the file's `values.yml` as root. It holds these keys, as an example:

   ```yaml
   WS_SLOT: 0
   WS_PUBLIC_ADDRESS: 203.0.113.7
   WS_PUBLIC_SSH_PORT: 22022
   ```

   - `WS_SLOT`: the host's slot, the smallest that no other server held at the add, and 0 where
     the file sets none. The host's values hold it too. Where you change it there, set it here as
     well: the next add picks by these files alone.
   - `WS_PUBLIC_ADDRESS` and `WS_PUBLIC_SSH_PORT`: where ssh reaches the host when the tailnet does
     not answer. A home host's are its router's public IPv4 address and the TCP port it forwards
     to the host's 22. A cloud VM's are its name or address and SSH port. Every server names both,
     with no default.

3. Run `ws macos values check`, which names each bad or missing key with its file. Setup and its
   plan run it first too, and so does the bootstrap that ends `servers add`, `enroll` and `remove`.

`WS_SERVERS` names another directory for the files, the user's.

### A cloud VM

A cloud VM takes the cloud-config that `ws macos servers add NAME --target cloud` prints, as
[A new server](../../README.md#a-new-server) says. Its setup leaves root the keys of
`WS_KEYS` alone, so none that the provider's form adds. It leaves no user but root. A provider that
takes no cloud-config has no written path.

### A move to another machine

1. Set `WS_PUBLIC_ADDRESS` and `WS_PUBLIC_SSH_PORT` to the new machine's. At home, point the
   router's rules at the new machine's lease ([The router](../../ubuntu/bare-metal.md#the-router)).
2. Run `ws macos setup`, which writes that address to ssh's config, where enroll takes it from.
3. Push the branches of the old machine's guests and forks, turn it off, and delete its node on the
   Machines page of Tailscale's console. ssh tries the tailnet first, so enroll would pass on the
   old machine and ask nothing.
4. Set the machine up, as [the server's runbook](../../ubuntu/runbook.md) says.
5. Run `ws macos servers enroll NAME`, which asks about the new machine's host key and drops the old
   ones ([ws macos servers enroll](../roles/secrets/README.md#ws-macos-servers-enroll)).

### A server's removal

1. Run `ssh -O exit NAME`, and `ssh -O exit GUEST.NAME` for each other guest. A connection left open
   would answer for a new server of that name, and after step 2 ssh knows no name to end it by
   ([One login to a machine](../roles/ssh/README.md#one-login-to-a-machine)).
2. Run `ws macos servers remove NAME`. It changes nothing on the server. Where its bootstrap fails,
   run `ws macos setup` to end the removal.
3. Make anew what the host opened, and delete its node of the tailnet and its public record
   ([After remove](../roles/secrets/README.md#after-remove)).
4. At home, delete the router's rules for it ([The router](../../ubuntu/bare-metal.md#the-router)).

### The cloud VM's end

Once the home server stands, the cloud VM that came before it goes. Its provider's disk is trusted,
so no value that the VM opened is made anew. VM is the VM's name:

1. Add the home server and enroll it, by [the README's steps](../../README.md#a-new-server), its drill
   included. `ws macos servers remove VM` refuses the Mac's last server, so the add comes first.
2. On the VM, push the branches of each guest, and of each fork that `ws ubuntu guest fork list`
   names there. The volume's end deletes them.
3. Run `ssh -O exit VM`, and `ssh -O exit GUEST.VM` for each other guest, then
   `ws macos servers remove VM`, while the VM is still up. It must exit 0, and `ws macos values check`
   then names no fault. It prints what is left by hand.
4. At the provider, stop the VM, as its Caddy may write its record again while it runs.
5. In Tailscale's console, on the Machines page, delete the node called VM. A node under a tag never
   expires, so it would stay.
6. At Cloudflare, delete the record `*.VM` of the hosts' domain.
7. At the provider, delete the VM and its volume, and free its address.
8. In Rex on the iPad and on the Mac, delete the VM's entries.

## Limits

- ws reads the file as one YAML document that holds the keys above alone, each once and with one
  value. A key with an empty value counts as missing.
- No line starts with a tab, a blank line and a comment included: YAML refuses the whole file, and
  ws names no line.
- Two servers may not share:
  - `WS_SLOT`, as each host's guests are the subnet of its slot;
  - `WS_PUBLIC_SSH_PORT` behind one `WS_PUBLIC_ADDRESS`, as the router forwards a port to one
    server. Name the router by one spelling on every server, as the check compares the text: two
    spellings of one address pass it.

  A refused file fails every unit's read. Its error names `ws macos servers remove NAME` only where
  that runs: the Mac has another server, and none that stays is refused.

## See also

- [The Mac](../README.md).
