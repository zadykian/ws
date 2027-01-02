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

The cloud VM that came before the home server goes so too, once that one stands, its drill included
([A new server](../../README.md#a-new-server)). Of a server that is lost already, leave out what you
cannot reach:

1. In each guest, push the branches, and in each fork that `ws ubuntu guest fork list` names there.
   The pool's end deletes them.
2. Run `ws macos servers remove NAME`, which must exit 0 and prints what is left by hand. It changes
   nothing on the server, but ends the Mac's ssh sessions there
   ([One login to a machine](../roles/ssh/README.md#one-login-to-a-machine)). Where its bootstrap
   fails, run `ws macos setup` to end the removal.
   - It drops the keys of the host and its guests from `~/.ssh/known_hosts`, but leaves a hashed line
     of a guest other than `main` and `review`. Drop that by `ssh-keygen -R GUEST.NAME`.
   - Once the Mac's last server is gone, `ws macos servers check` and the doctor's `servers` fail
     until you add a server and enroll it, as before the first one.
3. Make anew what the server opened ([After remove](../roles/secrets/README.md#after-remove)). Where
   its disk is trusted, as the cloud VM's at its provider, nothing is made anew.
4. Turn the server off, a cloud VM at its provider: while it runs, its Caddy may write its public
   record again. One out of your reach may do so until step 3 has revoked its DNS token.
5. In Tailscale's console, on the Machines page, delete the server's node. A node under a tag never
   expires, so it would stay on the tailnet.
6. Where no host takes the name again, delete the record `*.NAME` of the hosts' domain at Cloudflare
   ([The record](../../ubuntu/roles/caddy/README.md#the-record)).
7. At home, delete the router's rules for the server and its static lease
   ([The router](../../ubuntu/bare-metal.md#the-router)). At a provider, delete the VM and its
   volume, and free its address.
8. In Rex on the iPad and on the Mac, delete the server's entries.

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
  that runs: no server that stays is refused.

## See also

- [The Mac](../README.md).
