#!/bin/bash
# mise bootstrap keeps a copy of the old ~/.ssh/config as it adds the Include, and
# /etc/ws/ssh_config is root's.

set -eo pipefail

ls ~/.ssh/config.*~ ||
    {
        echo '::error::mise bootstrap kept no copy of the old ~/.ssh/config'
        exit 1
    }
[ "$(stat -f '%Su:%Sg %Lp' /etc/ws/ssh_config)" = 'root:wheel 644' ] ||
    {
        echo '::error::/etc/ws/ssh_config is not root:wheel 644'
        exit 1
    }
