# shellcheck shell=bash disable=SC2154 # checks-test.sh sets tmp and dir.
# The cases of host-secrets.sh's checks and of scan.sh. checks-test.sh sources the file, with
# expect, the stand-ins and the wrappers.

# A credential's header names its key by the ID that systemd's source gives it, after Base64.
sealed() { { printf '%b' "$(printf '%s' "$1" | sed 's/../\\x&/g')" && head -c 48 /dev/zero; } | base64 >"$tmp/$2"; }
sealed 5a1c6a86df9d4096b1d5a65e0862f19a by-host
sealed 1414258818a240cd900bce862db5c7b9 by-host-tpm2
sealed 0c7cc07b117645919c4b0bea08bc20fe by-tpm2
expect "a seal by the host's key" ok host_secrets sealed_by "$tmp/by-host" host
expect "a seal by the host's key is no TPM's" fail host_secrets sealed_by "$tmp/by-host" host+tpm2
expect "a seal by the host's key and the TPM's" ok host_secrets sealed_by "$tmp/by-host-tpm2" host+tpm2
expect "a seal by the TPM's key alone" fail host_secrets sealed_by "$tmp/by-tpm2" host+tpm2
expect "no credential" fail host_secrets sealed_by "$tmp/none" host

# A key is of one form alone, beside its .pub.
mkdir "$tmp/keys" && : >"$tmp/keys/sign.pub" && : >"$tmp/keys/sign.tpm"
expect "a key in the TPM" ok host_secrets key_form "$tmp/keys" sign .tpm
expect "a key in the TPM is not sealed" fail host_secrets key_form "$tmp/keys" sign .cred
: >"$tmp/keys/sign.cred"
expect "a key of both forms" fail host_secrets key_form "$tmp/keys" sign .tpm

# A guest holds none of the secrets' files, where incus finds none of them.
expect "a fetch that never ran" fail host_secrets fetched
FETCH_RAN=7375761 expect "a fetch that ran and passed" ok host_secrets fetched
FETCH_RAN=7375761 FETCH_RESULT=exit-code expect "a fetch that failed" fail host_secrets fetched
expect "a guest with no secret of old" ok host_secrets holds_none g1
HELD=0 expect "a guest that holds one" fail host_secrets holds_none g1
REACH=1 expect "a guest that runs no command" fail host_secrets holds_none g1
expect "a guest whose gh holds no token" ok host_secrets no_token incus exec g1 --
HELD=0 expect "a guest whose gh holds a token" fail host_secrets no_token incus exec g1 --

# scan.sh names the place of a value, never the value, and fails where a reader misses its mark. The
# roots and proc are the test's, where process 1 is the scan's grep itself.
scan() { (
    # shellcheck disable=SC1091 # the path is the test's variable
    . "$dir/scan.sh"
    # shellcheck disable=SC2034 # scan.sh reads them
    roots=("$tmp/root") proc=$tmp/proc plant=$tmp/root
    "$@" <"$tmp/values"
); }
# held_at runs the scan and succeeds where it fails, names the place, and prints no value.
held_at() {
    ! main >"$tmp/scan-out" && grep -qxF "value: $1" "$tmp/scan-out" && ! grep -qF -f "$tmp/values" "$tmp/scan-out"
}
mkdir -p "$tmp/root/etc" "$tmp/proc/2" && ln -s /proc/self "$tmp/proc/1"
printf 'made-up-%s\n' first second >"$tmp/values"
printf 'plain\n' >"$tmp/root/etc/conf"
export LOGGED=$tmp/logged
expect "a guest that holds no value" ok scan main
LOGGED=/dev/null expect "a journal that misses the mark" fail scan main
cp "$tmp/values" "$tmp/root/etc/leak"
expect "a file that holds a value" ok scan held_at "$tmp/root/etc/leak"
rm "$tmp/root/etc/leak" && : >"$tmp/root/etc/made-up-first"
expect "a file whose name holds one" ok scan held_at "a file's name"
rm "$tmp/root/etc/made-up-first"
printf 'TOKEN=made-up-second\0' >"$tmp/proc/2/environ"
expect "an environment that holds a value" ok scan held_at "$tmp/proc/2/environ"
rm "$tmp/proc/2/environ"
printf 'MESSAGE=made-up-first\n' >>"$LOGGED"
expect "a journal that holds one" ok scan held_at journal

# The values that the host sealed reach scan.sh in a guest by its standard input alone, git's token
# out of its TOML. Its run's exit is the check's.
mkdir "$tmp/creds" && : >"$tmp/creds/ws-git-tokens"
export SCANNED=$tmp/scanned
in_store() {
    # shellcheck disable=SC2034 # held.sh reads it
    creds=$tmp/creds
    "$@"
}
expect "a guest whose scan finds no value" ok host_secrets in_store scanned g1
expect "the scan reads each sealed value" ok cmp "$SCANNED" <(printf 'made-up-%s\n' github git)
: >"$tmp/creds/ws-github-review-app-private-key"
expect "a guest whose scan finds not the reviewer's key" ok host_secrets in_store scanned g1
expect "the scan reads the reviewer App's key" ok cmp "$SCANNED" <(printf 'made-up-%s\n' github review git)
rm "$tmp/creds/ws-github-review-app-private-key"
: >"$tmp/creds/ws-review-claude-token"
expect "a guest whose scan finds not the rounds' claude token" ok host_secrets in_store scanned g1
expect "the scan reads the rounds' claude token" ok cmp "$SCANNED" <(printf 'made-up-%s\n' github claude git)
rm "$tmp/creds/ws-review-claude-token"
: >"$tmp/creds/ws-dns-token"
expect "a guest whose scan finds not Caddy's DNS token" ok host_secrets in_store scanned g1
expect "the scan reads Caddy's DNS token" ok cmp "$SCANNED" <(printf 'made-up-%s\n' github dns git)
rm "$tmp/creds/ws-dns-token"
RUN=1 expect "a guest whose scan finds one" fail host_secrets in_store scanned g1
PUSH=1 expect "a guest that takes no scan" fail host_secrets in_store scanned g1
