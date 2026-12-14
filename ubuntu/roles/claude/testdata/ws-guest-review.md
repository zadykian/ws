<!-- Written by github.com/zadykian/ws, whose next run replaces any change made here. -->

# This machine is a guest of ws's host

- gh, git and ssh here hold no token of ws's. Each call to GitHub goes through the host's git
  proxy, which adds the token, so look for no token and run no `gh auth login`.
- This guest is the reviewer's: a call to GitHub acts as the App `ws-review`, and a commit names
  `ws-review[bot]` as its author, never the author under review.
- A call that wants a signed-in user, as `gh api user`, fails: an App's token holds none. Where the
  host holds no App's key, a call goes with no token.
- git signs each commit with this guest's key, which the host's ssh agent holds. No key file is
  here to find or make.
- A port published with no address, as `-p 8080:80`, goes on 127.0.0.1. Name another
  address in the command to publish on it.
- claude's projects, memory and login are shared with this guest's forks, so a note saved to
  memory reaches each session of the guest's tree.
