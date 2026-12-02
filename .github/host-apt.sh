#!/bin/bash
# The host job's apt packages, between the cache's entry in $RUNNER_TEMP/apt and the runner
# (.github/workflows/ci.yml), as bash .github/host-apt.sh give | keep. The entry holds two parts:
# archives, the host's own packages, and store, the store of its apt cache, which holds ci's.
#
# - give hands a restored entry's parts to apt and to acng.
# - keep copies both back for the save, and writes the entry's key to GITHUB_OUTPUT. autoclean
#   drops each version that no source lists now, and the cache's expiry drops what no index
#   names. The key hashes the packages' paths and sizes, so a run that downloaded nothing saves
#   nothing, and a change of the cache's indexes alone saves none. A failed or hung expiry, as
#   where acng is down, costs the save no more than a warning.

set -e
shopt -s nullglob

give() {
    debs=("$RUNNER_TEMP"/apt/archives/*.deb)
    if ((${#debs[@]})); then sudo cp -t /var/cache/apt/archives "${debs[@]}"; fi
    if [ -d "$RUNNER_TEMP/apt/store" ]; then
        # The store's user is made first, as a store restored as root stays root's. The
        # postinst's own flags, so that the package takes this user as its own.
        sudo adduser --quiet --system --group --no-create-home \
            --home /var/cache/apt-cacher-ng apt-cacher-ng
        sudo cp -a "$RUNNER_TEMP/apt/store" /var/cache/apt-cacher-ng
        sudo chown -R apt-cacher-ng:apt-cacher-ng /var/cache/apt-cacher-ng
        sudo find /var/cache/apt-cacher-ng -type d -exec chmod 2755 {} +
    fi
}

keep() {
    sudo apt-get autoclean
    if [ -f /etc/cron.daily/apt-cacher-ng ]; then
        sudo timeout 300 sh /etc/cron.daily/apt-cacher-ng ||
            echo "::warning::acng's expiry failed; the store is kept whole"
    fi
    rm -rf "$RUNNER_TEMP/apt"
    mkdir -p "$RUNNER_TEMP/apt/archives"
    debs=(/var/cache/apt/archives/*.deb)
    if ((${#debs[@]})); then cp -t "$RUNNER_TEMP/apt/archives" "${debs[@]}"; fi
    if [ -d /var/cache/apt-cacher-ng ]; then
        sudo cp -a /var/cache/apt-cacher-ng "$RUNNER_TEMP/apt/store"
    fi
    sudo chown -R "$(id -u):$(id -g)" "$RUNNER_TEMP/apt"
    cd "$RUNNER_TEMP/apt"
    if [ -z "$(find archives store -name '*.deb' -print -quit 2>/dev/null)" ]; then
        echo "::notice::apt kept no package, so no save"
        return
    fi
    sum=$(find archives store -name '*.deb' -printf '%p %s\n' 2>/dev/null | sort |
        sha256sum | cut -c 1-16)
    echo "key=host-apt-$sum" >>"$GITHUB_OUTPUT"
}

case ${1-} in
give) give ;;
keep) keep ;;
*)
    echo 'usage: bash .github/host-apt.sh give | keep' >&2
    exit 2
    ;;
esac
