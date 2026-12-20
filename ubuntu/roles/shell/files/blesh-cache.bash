# Written by github.com/zadykian/ws, whose next run replaces any change made here.
# The rcfile of the shell that builds ble.sh's cache. It reads ws's lines, then attaches ble.sh at
# once, as the attach builds the rest of the cache, and exits: 1 where ble.sh did not load.
# shellcheck shell=bash

# shellcheck source=/dev/null # ws's bashrc, beside this file
. /etc/ws/bashrc
unset HISTFILE
[[ ${BLE_VERSION-} ]] && ble-attach
exit
