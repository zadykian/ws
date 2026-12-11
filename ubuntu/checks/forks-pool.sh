# shellcheck shell=bash disable=SC2154 # forks.sh sets count and work.
# Check 26 of forks.sh (ubuntu/checks/forks.md): forks fill the pool, and a guest still writes.

# pool_refused succeeds where a write's error says that the pool is full. A fork's own quota may
# stop it first, which proves nothing of the pool.
pool_refused() {
    case $1 in
    *"No space left on device"*) ;;
    *"Disk quota exceeded"*)
        echo "the fork's own quota stopped it: raise count= so that the forks fill the pool"
        return 1
        ;;
    *)
        echo "no write failed: '$1'"
        return 1
        ;;
    esac
}

# fill writes 1 GiB files in the fork till a write fails, and prints that error.
fill() {
    # shellcheck disable=SC2016 # the fork's shell expands them
    forkrun 3300 "$1" "$2" sh -c 'i=0; while dd if=/dev/urandom of=/root/fill-$i bs=1M count=1024 status=none 2>/root/dd.err; do i=$((i + 1)); done; grep -i error /root/dd.err | tail -n 1'
}

# written succeeds where the guest writes 1 GiB, which its reservation holds for it, and removes it.
written() {
    # shellcheck disable=SC2016 # the guest's shell expands it
    incus exec "$1" -- sh -c 'trap "rm -f /root/ws-check-26" EXIT; dd if=/dev/urandom of=/root/ws-check-26 bs=1M count=1024 status=none'
}

# pool_back succeeds where the pool's free bytes are those of before, less 2 GiB, within two
# minutes.
pool_back() {
    local want=$(($1 - 2147483648)) free _
    for _ in $(seq 40); do
        free=$(zpool list -Hp -o free ws)
        [ "$free" -ge "$want" ] && return 0
        sleep 3
    done
    echo "the pool holds $free bytes free, below $want"
    return 1
}

check26() {
    local g=$1 free k pids=()
    free=$(zpool list -Hp -o free ws)
    info "the pool has $free bytes free: $count forks write 1 GiB files into it"
    for k in $(seq "$count"); do
        fill "$g" "ws-check-26-f$k" >"$work/fill-$k" 2>/dev/null &
        pids+=($!)
    done
    wait "${pids[@]}"
    for k in $(seq "$count"); do
        info "ws-check-26-f$k: $(cat "$work/fill-$k")"
        check "26 the write of ws-check-26-f$k failed for the pool" pool_refused "$(cat "$work/fill-$k")"
    done
    info "the pool has $(zpool list -Hp -o free ws) bytes free"
    check "26 $g writes 1 GiB meanwhile" written "$g"
    sweep "$g" ws-check-26-
    check "26 the pool's space is back after the removal" pool_back "$free"
}
