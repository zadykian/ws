# shellcheck shell=bash
# Check 15 of host-secrets.sh, where no secret stays (ubuntu/checks/README.md).
# host-secrets.sh sources it, and gives it check, guests and the store of credentials.

# shellcheck disable=SC2154 # host-secrets.sh sets store before it sources the file
creds=$store
scan=$(dirname "${BASH_SOURCE[0]}")/scan.sh

# sealed_values prints the values that the host sealed, one a line, to scan.sh's standard input
# alone. They are each App's key, less its fences, the rounds' claude token, Caddy's DNS token, and
# each git server's. A minute bounds each decrypt. The claude and DNS tokens come with no newline,
# so one ends the line of each.
sealed_values() {
    timeout 60 systemd-creds decrypt --name=ws-github-app-private-key "$creds/ws-github-app-private-key" - </dev/null |
        grep -v -- '-----' || true
    [ ! -e "$creds/ws-github-review-app-private-key" ] ||
        timeout 60 systemd-creds decrypt --name=ws-github-review-app-private-key "$creds/ws-github-review-app-private-key" - </dev/null |
        grep -v -- '-----' || true
    [ ! -e "$creds/ws-review-claude-token" ] || {
        timeout 60 systemd-creds decrypt --name=ws-review-claude-token "$creds/ws-review-claude-token" - </dev/null && echo
    } || true
    [ ! -e "$creds/ws-dns-token" ] || {
        timeout 60 systemd-creds decrypt --name=ws-dns-token "$creds/ws-dns-token" - </dev/null && echo
    } || true
    [ ! -e "$creds/ws-git-tokens" ] ||
        timeout 60 systemd-creds decrypt --name=ws-git-tokens "$creds/ws-git-tokens" - </dev/null |
        sed -n 's/^[[:space:]]*token[[:space:]]*=[[:space:]]*"\(.*\)"[[:space:]]*$/\1/p'
}

# scanned pushes scan.sh into the guest, seeks the sealed values in all its files, its processes and
# its journal, and removes it. It joins scan.sh's lines into one, as check prints the last alone.
scanned() {
    local g=$1 out rc
    incus file push "$scan" "$g/root/ws-scan.sh" --mode 0700 || return 1
    out=$(sealed_values | incus exec "$g" -- bash /root/ws-scan.sh)
    rc=$?
    incus exec "$g" -- rm -f /root/ws-scan.sh
    printf '%s\n' "$out" | paste -sd ';' -
    return "$rc"
}

check15() {
    local g f
    for f in /etc/ws/git-tokens.toml /etc/ws/gh-token /etc/ws/env; do
        check "15 the host holds no $f" test ! -e "$f"
    done
    for g in $(guests); do
        check "15 the guest $g holds no value that the host sealed" scanned "$g"
    done
}
