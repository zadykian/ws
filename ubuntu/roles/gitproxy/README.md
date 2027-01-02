# gitproxy

The `gitproxy` role gives each guest its way to GitHub, and to git's other servers, with the
host's tokens. A guest's gh and git hold no token: each call goes to the host's git proxy, which
adds the token and passes the call on. One service answers every guest. So a guest's root never
holds a token it could take elsewhere.

## Use

### Git's other servers

1. On the Mac, run `ws macos secrets set WS_GIT_TOKENS`. Give it the whole table, the new server's
   URL and token among the others, as it replaces the old one.
2. Run the host's [secrets task](../secrets/README.md#the-task), which writes the servers, with no
   token, and pushes them to every guest.
3. In a guest, use the server's own URL: git's routes lead it to the git proxy
   ([Git credentials](../git/README.md#git-credentials)).

Every guest's calls take the tokens, the reviewer's too. A server behind the VPN is in reach on a
host whose VPN is on, as its git proxy dials the VPN's floors
([The guests](../ikeward/README.md#the-guests)). An empty `WS_GIT_TOKENS` removes the host's list
of servers. The guests' copies stay, and the git proxy answers their routes with 404.

## Limits

### The sockets

Each guest has two sockets of its own in its directory of sockets, which admits that guest alone
([A guest's directory](../incus/README.md#a-guests-directory)). The git proxy knows the caller by
the socket's path, and a name in a call counts for nothing. Any process of the guest can open git's
port, so git's socket takes git's routes alone.

- A change of the list of guests restarts every socket, and cuts the calls under way of all guests.
- A fork calls by its parent's sockets, so it counts as its parent.

### The git proxy

- The git proxy passes a call to GitHub's own hosts and to the servers of `WS_GIT_TOKENS` alone,
  and answers any other with 403. A redirect goes back to the guest as GitHub sent it.
- It replaces a guest's own `Authorization`.
- It holds no policy of its own: no list of repositories, routes or GraphQL calls, no rule for
  `main` and no log-only mode. A call may do what the token's permissions and GitHub's rulesets
  allow. Its guards keep the mechanism alone: where the token goes, and what it dials.
- It dials no loopback, private, link-local or multicast address, so a name that resolves to one
  gets 502. On a host whose VPN is on, it dials the ranges of `WS_VPN_FLOORS` all the same.
- Behind NAT64, a network's own prefix is unknown, so its forms of the refused ranges pass.
- The journal holds a line a call, with no header, body or query, so no token.
- One process answers every guest. Its crash stops git for all until it starts again, each 5 s, and
  a call waits until then. Thousands of calls at once from one guest slow the others'.
- A guest's root can still call GitHub with the tokens while the guest runs, through its own
  sockets. Only a real host shows the sandbox and GitHub's answer to the token.

### The App's token

The git proxy mints an installation token of the GitHub App `ws-author` from the App's key, the
host's secret input `WS_GITHUB_APP_PRIVATE_KEY`. The token stays in memory, never on disk or in the
journal. [The runbook](../../runbook.md#the-author) gives the App's permissions and its steps.

- The App must have one installation, whose repositories are those a guest reaches.
- While a mint fails, a call takes the held token until a minute before it ends, then gets 502,
  with the cause in the journal. So a dead key shows within about two hours.
- The doctor's check `git-proxy` asks GitHub each hour through each guest's socket, the reviewer's
  too ([The checks](../doctor/README.md#the-checks)). It retries for a minute, so a longer fault of
  GitHub's sends a message, which the next good hour takes back. It reads neither the tokens of
  `WS_GIT_TOKENS` nor a socket that is missing, which `ws ubuntu host setup --plan` shows.
- An empty key leaves the git proxy with no App, so its calls go with no token.

### The reviewer's token

The guest whose own values on the host take `WS_REVIEW` is the reviewer's, one of a host at most
([The reviewer](../../runbook.md#the-reviewer)). For its calls, the git proxy mints as the GitHub
App `ws-review` from that App's key, the host's secret input `WS_GITHUB_REVIEW_APP_PRIVATE_KEY`.
So they act as `ws-review[bot]`, never as the author it reviews.

- No other guest's calls take the reviewer App's token.
- `WS_GIT_PROXY_REVIEWER` in the service names the reviewer guest, and the name picks the App, not
  the key's presence. With an empty input its calls go with no token, never with the author's.
- A guest whose own values on the host do not read fails the run, and the service stays unchanged. So
  a reviewer never falls back to the author App.
- A move of `WS_REVIEW` to another guest restarts the service.

### The credentials

- A missing credential is no failure: its part stays empty.
- One that does not parse fails its own calls alone: a key gives them 502, and `WS_GIT_TOKENS`
  404. The journal names the credential and the fault.
- A run restarts the service where a credential or ws's binary changed, or where a credential left
  the store, so it drops the token. Calls under way get ten seconds to end, and new ones wait.
  The journal says where it cuts a call, and the unit does not count as failed.

## See also

- `ws ubuntu host gitproxy --help`: the commands that the role's units run.
- [The links to the git proxy](../incus/README.md#the-links-to-the-git-proxy): the guest's side.
- [The credentials](../secrets/README.md#the-credentials): how the host seals the tokens.
