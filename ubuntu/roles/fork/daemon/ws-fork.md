<!-- Written by github.com/zadykian/ws, whose next run replaces any change made here. -->

# This machine is a fork

- This machine is a fork: a copy-on-write clone of a guest, made by the host's fork service for one
  piece of work. What ws-guest.md says of the guest holds here too, and no setup runs here.
- The work here leaves by a push alone. Commit and push what must last: the fork's removal takes
  the rest.
- The guard that refuses to remove a fork with work reads git alone, in the repositories that a
  command of the fork started in. A file outside git, one that git ignores, or a repository that
  no command started in guards nothing and goes with the fork.
