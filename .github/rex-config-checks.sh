#!/bin/bash
# The Rex cases of ws's Lua module in main, run as root after the setup
# (ubuntu/roles/rex/README.md#forked-sessions). main's server read both files at its start, so it
# lists the action whether the config's reload works or not.
set -euo pipefail

rex config check
rex actions | grep -w ws_forked_claude >/dev/null
