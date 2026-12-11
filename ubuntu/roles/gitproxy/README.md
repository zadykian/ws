# gitproxy

The `gitproxy` role gives each guest its way to GitHub, and to git's other servers, with the
host's tokens. A guest's gh and git hold no token: each call goes to the host's git proxy, which
adds the token and passes the call on. So a guest's root never holds a token it could take
elsewhere.

## Use

### Git's other servers

1. Add the server's URL and token to `WS_GIT_TOKENS` in the secrets' repository
   ([The repository](../secrets/README.md#the-repository)).
2. Run the host's [secrets task](../secrets/README.md#the-task), which writes the servers, with no
   token, and pushes them to the guest of `WS_IKEWARD_VIA_HOST`.
3. In that guest, use the server's own URL: git's routes lead it to the git proxy
   ([Git credentials](../git/README.md#git-credentials)).

Another guest's git proxy holds no such token, and answers the server's route with 404. An empty
`WS_GIT_TOKENS` removes the host's list of servers. The guest's copy stays, and the git proxy
answers its routes with 404.

## Limits

### The sockets

Each guest has its own git proxy, at two sockets in the guest's directory of sockets, which admits
that guest alone ([A guest's directory](../incus/handles.md#a-guests-directory)). Any process of
the guest can open git's port, so git's socket takes git's routes alone.

### The git proxy

- The git proxy passes a call to GitHub's own hosts and to the servers of `WS_GIT_TOKENS` alone,
  and answers any other with 403. A redirect goes back to the guest as GitHub sent it.
- It replaces a guest's own `Authorization`.
- It dials no loopback, private, link-local or multicast address, so a name that resolves to one
  gets 502. The git proxy of the VPN's guest dials the ranges of `WS_IKEWARD_FLOORS` all the same.
- Behind NAT64, a network's own prefix is unknown, so its forms of the refused ranges pass.
- The journal holds a line a call, with no header, body or query, so no token.
- A guest's root can still call GitHub with the tokens while the guest runs, through its own
  sockets. Only a real host shows the sandbox and GitHub's answer to the token.

### The App's token

The git proxy mints an installation token of the GitHub App `zadykian` from the App's key, the
host's secret input `WS_GITHUB_APP_PRIVATE_KEY`. The token stays in memory, never on disk or in the
journal.

- The App must have one installation, whose repositories are those a guest reaches.
- While a mint fails, a call takes the held token until a minute before it ends, then gets 502,
  with the cause in the journal.
- An empty key leaves the git proxy with no App, so its calls go with no token.

### The credentials

- A missing credential is no failure: its part stays empty.
- A running git proxy restarts where its credential, its drop-in, its unit or ws's binary changed.
  It restarts too where a credential left the store, so it drops the token.
- A changed socket unit takes effect when the socket next starts.

## See also

- `ws ubuntu host gitproxy --help`: the commands that the role's units run.
- [The links to the git proxy](../incus/handles.md#the-links-to-the-git-proxy): the guest's side.
- [The credentials](../secrets/README.md#the-credentials): how the host seals the tokens.
