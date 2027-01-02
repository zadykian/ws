<!-- Written by github.com/zadykian/ws, whose next run replaces any change made here. -->

# This machine is the Mac, ws's client

- This Mac is the client: a project's code and builds live on a server's guests. Go, Node and .NET
  are here for the editors' language servers, and Docker runs once the person starts it by
  `colima start`.
- `ssh NAME` reaches the guest `main` of the server NAME, `ssh GUEST.NAME` its guest GUEST, and
  `ssh host.NAME` the server's host. A guest is reached through its host.
- sudo here is the person's: it takes their fingerprint at the Mac, or else their password. Print
  a command that needs it for the person to run, and wait for them, not on sudo's prompt.
