#!/bin/bash
# The Rex cases of ws's Lua module in ci, run as root after the setup
# (ubuntu/roles/rex/README.md#forked-sessions). rex config check loads root's init.lua, whose first
# line loads the module, and the server that the config's reload reached lists the action.
set -euo pipefail

rex config check
rex actions | grep -w ws_forked_claude >/dev/null
