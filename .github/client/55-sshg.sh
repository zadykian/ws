#!/bin/bash
# ssh -G gives host.ws its fallback, port, user, alias and key with no jump, ws its guest main
# through host.ws, and a guest of ws its jump.

set -eo pipefail

fail=0
# expect HOST KEY VALUE: ssh -G HOST must give KEY the value VALUE, or no line where VALUE is empty.
expect() {
    got=$(ssh -T -G "$1" | awk -v k="$2" '$1 == k { print $2; exit }')
    if [ "$got" != "$3" ]; then
        echo "::error::ssh -G $1 gives $2 '$got', not '$3'"
        fail=1
    fi
}
expect host.ws hostname ws.local
expect host.ws port 22
expect host.ws user root
expect host.ws hostkeyalias host.ws
expect host.ws proxyjump ''
expect host.ws serveraliveinterval 30
expect host.ws identitiesonly yes
expect ws hostname main.ws
expect ws proxyjump host.ws
expect ws port 22
expect ws user root
expect ws identitiesonly yes
expect db.ws proxyjump host.ws
expect db.ws user root
expect db.ws hostname db.ws
exit "$fail"
