# gitproxy

The `gitproxy` role gives each guest its way to GitHub, and to git's other servers, with the
host's tokens. A guest's gh and git hold no token: each call goes to the host's git proxy, which
adds the token and passes the call on. The role is the units of [its spec](units.toml.tmpl), whose
lines sit in `mise.host.toml` ([The frame](../frame/README.md)). Its Go is in this directory and
[daemon](daemon), and its commands are `ws ubuntu host git-proxy`.

| Unit | What it does |
| --- | --- |
| `file/git-proxy-socket` | Writes `ws-git-proxy@.socket`, a socket a guest. |
| `file/git-proxy-service` | Writes `ws-git-proxy@.service`, which runs `ws ubuntu host git-proxy serve GUEST`. |
| `state/git-proxy-guests` | Starts [the sockets](#the-sockets). |
| `state/git-proxy-credentials` | Writes the drop-ins of [the credentials](#the-credentials). |
| `state/git-proxy-servers` | Writes [git's other servers](#gits-other-servers). |

The units wait on the secrets role's `credential/ws-git-tokens`, which seals the credentials, and
incus's `state/incus-guests` waits on them: a guest's setup clones through its git proxy. The
socket makes the guest's directory of sockets first, and incus's tmpfiles line then sets it, as the
agent's socket does ([A guest's directory](../incus/handles.md#a-guests-directory)).

## The sockets

`ws-git-proxy@GUEST.socket` listens at `/run/ws/guests/GUEST/git-proxy-gh.sock` for gh and at
`git-proxy-git.sock` for git, root's and `0666`, in the guest's directory of sockets
([A guest's directory](../incus/handles.md#a-guests-directory)). That directory admits the guest's
id alone. The socket starts its service at the first connection. A guest reaches them by two
devices of incus's, gh's socket and git's port on its loopback
([The links to the git proxy](../incus/handles.md#the-links-to-the-git-proxy)). Any process of the
guest opens the port, so it has a socket of its own, which takes git's routes alone.

`ws ubuntu host git-proxy guests`, the unit `state/git-proxy-guests`, enables and starts each
socket of `WS_INCUS_GUESTS`. A guest gone from the list has its socket stopped and disabled, and its
git proxy stopped. `ws ubuntu host guests remove` does the same before the guest's directory goes.

## The git proxy

`ws ubuntu host git-proxy serve GUEST` takes the two sockets that systemd passes, in the order of
the socket unit, and serves HTTP on them until SIGTERM. It routes a call by its Host, on
`git-proxy-gh.sock` as the first three lines say, and on `git-proxy-git.sock` by the fourth alone:

| Host | Where it goes |
| --- | --- |
| `api.github.com`, `github.com`, `gist.github.com`, `uploads.github.com` | There, with the App's token. |
| `codeload.github.com`, a name under `githubusercontent.com`, Actions' results | There, with no token. |
| `127.0.0.1:14380`, git's | By the path's first part: `/github.com/` and `/gist.github.com/` to GitHub with the token, `/KEY/` to the server of `ws-git-tokens` that the key names, and another to 404. |
| Any other, and a Host of the wrong socket | 403. |

The token goes as Basic `x-access-token`, and a guest's own `Authorization` is dropped. The token
is an installation token of the GitHub App `zadykian`, which the git proxy mints from the key of
`ws-github-app-private-key` ([The App's token](#the-apps-token)). A redirect
goes back to the guest as GitHub sent it. Actions' results are the stores
`productionresultssaN.blob.core.windows.net` that GitHub's meta lists under `actions_inbound`.

Each call goes over TLS to the name's address. The git proxy's dialer refuses a loopback, private,
link-local or multicast address, so a name that resolves to one gets 502. It refuses the
deprecated ranges that hold an IPv4 address, IPv4-compatible `::/96` and 6to4's `2002::/16`, whole.
Under NAT64's `64:ff9b::/96` and `64:ff9b:1::/96` it refuses the forms of the IPv4 ranges it
refuses, so a host behind NAT64 still reaches GitHub. A network's own NAT64 prefix is not known,
so its forms pass. `WS_GIT_PROXY_ALLOW`, a drop-in's, names ranges that it dials all the same. The
service's `IPAddressDeny=` lists the same ranges but resolved's stub, and a test holds the two
equal.

The journal gets a line a call: the guest, the method, the Host, the path, the status and an
error. It holds no header, body or query, so no token.

## The credentials

`ws ubuntu host git-proxy credentials`, the unit `state/git-proxy-credentials`, writes the
drop-ins by which systemd gives the git proxy its tokens ([The credentials](../secrets/README.md#the-credentials)):

| Drop-in | Lines |
| --- | --- |
| `ws-git-proxy@.service.d/ws-github-app-private-key.conf`, every guest's | `LoadCredentialEncrypted=ws-github-app-private-key` |
| `ws-git-proxy@GUEST.service.d/ws-git-tokens.conf`, the VPN's guest's alone | `LoadCredentialEncrypted=ws-git-tokens`, and `IPAddressAllow=` and `WS_GIT_PROXY_ALLOW` of `WS_IKEWARD_FLOORS` |

Another guest's `ws-git-tokens.conf` goes, so it answers 404 on a `/KEY/`. A missing credential is
no failure: its part stays empty. systemd reloads where a drop-in changed. A running git proxy
reads each file once. So it restarts where its credential, its drop-in, its service's unit or
ws's binary changed since it started, by their mtimes. It restarts too where a credential went
from the store while systemd's copy of it, in `/run/credentials/`, stays: so it drops the token
and the removed servers' routes. A changed socket unit takes effect when the socket next starts.

## The App's token

The key of `ws-github-app-private-key` is the App's PEM, PKCS#1 as GitHub issues it. The git proxy
signs a JWT with it, RS256, for the App's client ID `Iv23liHASZhbmjysUNK4`, a constant of ws. The JWT
starts a minute before the host's clock and ends within ten minutes. With it the git proxy asks
`GET /app/installations` for the App's installation, which must be one, and
`POST /app/installations/ID/access_tokens` for its token. Both calls go by the dialer's rules, as
a guest's do. The token lasts an hour, and stays in memory, never on disk or in the journal. The
git proxy mints the next five minutes before the hour ends, and a call that comes while it mints
waits. A failed mint, but for one whose guest dropped the call, holds the next back for two
seconds, doubled at each failure in a row up to a minute. While the mint fails, a call takes the
held token until a minute before it ends, and gets 502 past that, with the cause in the journal.
An empty credential leaves the git proxy with no App, and its calls go with no token.

## Git's other servers

`ws ubuntu host git-proxy servers`, the unit `state/git-proxy-servers`, writes
`/etc/ws/git-proxy/git-servers.toml`, root's and `0644`, in the secrets task's run alone. It names
each server of `WS_GIT_TOKENS`, with no token:

```toml
[[server]]
url = 'https://git.example.org/group'
key = 'git.example.org_group'
username = 'token'
```

A guest's git reaches the server at `http://127.0.0.1:14380/KEY/`. An empty `WS_GIT_TOKENS`
removes the file, and a run without the task keeps it. The host pushes the file to the guest of
`WS_IKEWARD_VIA_HOST` alone, at the same path, before
[its setup](../incus/README.md#a-guests-setup). Once the host's file goes, the guest's copy stays,
and the git proxy answers its routes with 404.

## What it stops

A guest's root never holds the host's tokens, so it cannot take them elsewhere. It can still call
GitHub with them while the guest runs, through its own socket alone. Only a real host shows the
sandbox and GitHub's answer to the token.
