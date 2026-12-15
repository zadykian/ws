#!/bin/bash
# The secrets' tools that mise bootstrap copied into /usr/local/bin. A stand-in in place of each
# must give way to mise's at the next bootstrap. fnox must encrypt to the Nano's recipient with no
# YubiKey. An SSH key that is a recipient too must read it back, as a server's host key does.

set -eo pipefail
# shellcheck source=.github/client-mise.sh
. .github/client-mise.sh

fail=0
# error MESSAGE... prints an ::error:: line, and fails the case at its end.
error() {
    echo "::error::$*"
    fail=1
}

dir=$(mktemp -d "${RUNNER_TEMP:-/tmp}/secrets.XXXXXXXX")
trap 'rm -rf "$dir"' EXIT

# copies checks that each tool in /usr/local/bin is mise's, root's and 0755.
copies() {
    for tool in fnox age-plugin-yubikey; do
        from=$(cd / && mise -C /opt/ws/macos which "$tool") ||
            error "mise has no $tool for /opt/ws"
        cmp -s "/usr/local/bin/$tool" "$from" || error "/usr/local/bin/$tool is not mise's $from"
        owner=$(stat -f '%Su:%Sg %Lp' "/usr/local/bin/$tool")
        [ "$owner" = "root:wheel 755" ] || error "/usr/local/bin/$tool is $owner, not root:wheel 755"
    done
}
copies
# A stand-in of root's in place of each, as a copy there that differs.
for tool in fnox age-plugin-yubikey; do
    printf '#!/bin/sh\n' | sudo tee "/usr/local/bin/$tool" >/dev/null
done
client_bootstrap || error "mise bootstrap over the stand-ins of fnox and age-plugin-yubikey failed"
client_bootstrap plan --detailed-exitcode || error "the plan after the stand-ins gave way exited $?, not 0"
copies
for tool in github:jdx/fnox age-plugin-yubikey; do
    name=${tool##*/}
    pin=$(locked "$tool") || error "the Mac's lock holds no $tool"
    got=$("/usr/local/bin/$name" --version) || true
    [ "$got" = "$name $pin" ] || error "$name --version prints '$got', not '$name $pin'"
done

# A repository of one value. fnox reads fnox.toml from the directory it runs in, and its key from
# FNOX_CONFIG_DIR where no FNOX_AGE_KEY_FILE names one: both stay in the case's own directory.
ssh-keygen -q -t ed25519 -N '' -C ws-ci -f "$dir/host"
cat >"$dir/fnox.toml" <<EOF
root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "age1yubikey1qwla8v7cu3mx6mp79asgrh5ad2h52flwln7c66ydcyy50lg5uh0gxh4kmaz"
ws-ci = "$(cut -d ' ' -f 1,2 "$dir/host.pub")"
EOF
(
    cd "$dir" &&
        export FNOX_CONFIG_DIR="$dir/config" PATH="/usr/local/bin:$PATH" &&
        unset FNOX_AGE_KEY &&
        printf v | fnox set A --provider age &&
        [ "$(FNOX_AGE_KEY_FILE="$dir/host" fnox get A)" = v ]
) || error "fnox cannot encrypt a value to the Nano's recipient and the SSH key, and read it back by the key"
exit "$fail"
