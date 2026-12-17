#!/bin/bash
# The real machine's checks of the secrets that a host keeps for its guests, as root on the host:
# ubuntu/checks/README.md. Run as
#
#   host-secrets.sh [CHECK...]
#
# CHECK is a check's number on the page. 12 is the TPM's seals. 13 is a cloud VM's seals by the
# host's key and its swap. 14 is the host's deploy key. 15 is where no secret stays. Without one,
# it runs 12 or 13 by the host's TPM, then 14 and 15. It prints a line a check, ok or FAIL, and
# exits 1 where any fails. It changes nothing.
set -uo pipefail

fails=0
ws=/usr/local/bin/ws
tpm=/dev/tpmrm0
keys=/var/lib/ws/keys
store=/etc/credstore.encrypted
secrets_key=/var/lib/ws/secrets-key/secrets-key.cred

pass() { printf 'ok   %s\n' "$1"; }
fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    fails=$((fails + 1))
}

# check runs the command and prints ok where it succeeds, else FAIL with the last line it printed.
check() {
    local name=$1 out
    shift
    if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | tail -n 1)"; fi
}

guests() { "$ws" ubuntu host guests list | awk -F'\t' 'NF == 3 { print $1 }'; }

# seal_of prints the key that sealed a credential of systemd-creds: host, host+tpm2, or the ID of
# its header for any other. The file is Base64, and its header starts with the ID of the key's kind,
# as systemd's source defines each.
seal_of() {
    local id
    id=$(base64 -d <"$1" 2>/dev/null | od -An -v -tx1 -N16 | tr -d ' \n')
    case $id in
    5a1c6a86df9d4096b1d5a65e0862f19a) echo host ;;
    93a894094874449090caf2fc93cab553 | af4950a849134eb1a73846304ff30c05 | \
        1414258818a240cd900bce862db5c7b9 | afbfeaaceb6a4a3795419d135c47f37b) echo host+tpm2 ;;
    *) echo "${id:-no header}" ;;
    esac
}

# sealed_by succeeds where the file is sealed by the key KEY.
sealed_by() {
    local got
    [ -f "$1" ] || {
        echo "no $1"
        return 1
    }
    got=$(seal_of "$1")
    [ "$got" = "$2" ] || {
        echo "$1 is sealed by $got, not $2"
        return 1
    }
}

# seals checks that the secrets key and each sealed input are sealed by KEY.
seals() {
    local key=$1 n=$2 name
    check "$n the secrets key is sealed by $key" sealed_by "$secrets_key" "$key"
    for name in ws-github-app-private-key ws-git-tokens ws-github-review-app-private-key ws-review-claude-token ws-dns-token; do
        # An empty input has no credential: a host with no server besides GitHub has no
        # ws-git-tokens. One with no reviewer has neither of the reviewer's two.
        [ -e "$store/$name" ] || continue
        check "$n $name is sealed by $key" sealed_by "$store/$name" "$key"
    done
}

check12() { seals host+tpm2 12; }

# no_waagent_swap succeeds where the provider's agent swaps to no file: its last EnableSwap is n.
no_waagent_swap() {
    [ -e /etc/waagent.conf ] || return 0
    [ "$(awk -F= '$1 ~ /^ResourceDisk.EnableSwap/ { v = $2 } END { print v }' /etc/waagent.conf)" = n ] &&
        [ ! -e /mnt/swapfile ]
}

check13() {
    local g
    seals host 13
    check "13 the host's deploy key is sealed by the host's key" sealed_by "$keys/host/deploy.cred" host
    check "13 waagent swaps to no file" no_waagent_swap
    for g in $(guests); do
        check "13 the key of $g is sealed by the host's key" sealed_by "$keys/guests/$g/sign.cred" host
    done
}

p256() { ssh-keygen -lf "$1" | grep -qE '^256 SHA256:.*\(ECDSA\)$'; }

check14() {
    check "14 the host's deploy key is P-256" p256 "$keys/host/deploy.pub"
}

# Check 15, where no secret stays, with scan.sh's seek of the sealed values.
# shellcheck source=ubuntu/checks/held.sh
. "$(dirname "${BASH_SOURCE[0]}")/held.sh"

main() {
    local arg first=13
    [ ! -e "$tpm" ] || first=12
    [ $# -gt 0 ] || set -- "$first" 14 15
    for arg in "$@"; do
        case $arg in
        12) check12 ;;
        13) check13 ;;
        14) check14 ;;
        15) check15 ;;
        *)
            echo "host-secrets.sh: no check $arg here" >&2
            exit 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
