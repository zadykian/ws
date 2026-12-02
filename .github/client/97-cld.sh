#!/bin/bash
# cld from its release, in place of the stand-in that the cases before ran under
# (client-standins.sh). The facts read cld as a run starts, so the first run installs it and the
# second adds ssh's lines. A third must call no sudo, and its plan exit 0. Then, with Ghostty's app
# moved aside, ssh's unit alone, by ws unit write, must drop the lines, as a bootstrap would
# install the cask again. With the app back, it must add them again.

set -eo pipefail

checks=.github/client-cld-checks.sh
rm ~/.local/bin/cld
bash "$checks" bootstrap 2
bash "$checks" release
bash "$checks" quiet

fail=0
sudo mv /Applications/Ghostty.app "$RUNNER_TEMP/Ghostty.app"
bash "$checks" ssh || fail=1
bash "$checks" lines no || fail=1
sudo mv "$RUNNER_TEMP/Ghostty.app" /Applications/Ghostty.app
bash "$checks" ssh || fail=1
bash "$checks" lines yes || fail=1
exit "$fail"
