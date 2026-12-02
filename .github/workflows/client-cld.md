# Ghostty and cld on the Mac

The `client` job's last cases, 97 to 99, run cld from its release, as [Ghostty
and cld on the Mac](../../macos/roles/ghostty/README.md) says. The cases before them run under a
stand-in cld, which cld's unit leaves alone: each run and each plan of a release reads its latest
from GitHub. `release.yml` runs these cases too, so a release needs cld's latest release there.

- Case 97 removes the stand-in. Two runs must install cld from its release. The facts read
  Ghostty's app and cld as a run starts, so the second adds ssh's lines. A third run must call no
  sudo, and its plan exit 0.
- `ssh -G ws` must give the watcher's lines where Ghostty's app is there and cld is a release or
  has `restore tabs`. With Ghostty's app moved aside, ssh's unit alone, by `ws unit write`, must
  drop the lines, and add them again once the app is back.
- Case 98 puts a stub of an older release in place. Its unit must update it and keep the lines,
  and its line must start the watcher in a Ghostty pane alone.
- Case 99 puts a stub built from a clone without `restore tabs` in place. A run must drop the
  lines. The job ends under that stub, which asks GitHub for nothing.

Cases 46 and 47 check Ghostty, its font and Zed themselves, as [CI's page](README.md#the-mac)
says. [client-cld-checks.sh](../client-cld-checks.sh) holds the checks of cases 97 to 99.
