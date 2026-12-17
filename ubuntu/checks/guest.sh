#!/bin/bash
# The real machine's check that runs inside a guest, as root: ubuntu/checks/README.md. Run as
#
#   guest.sh image=IMAGE 9 [token=TOKEN]
#
# IMAGE is .github/alpine.sh's. Check 9 is OTLP from a container, whose record carries TOKEN. It
# prints a line a check, ok or FAIL, and exits 1 where any fails. guests.sh pushes it to a guest,
# runs it with the image and removes it. It changes nothing.
set -uo pipefail

image=
fails=0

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

# hex turns the hex digits of $1 into the text of printf's \x escapes.
hex() {
    local s=$1 i
    for ((i = 0; i < ${#s}; i += 2)); do printf '\\x%s' "${s:i:2}"; done
}

# otlp_export sends one log record by OTLP/gRPC from a container to Docker's bridge address, the
# collector's socket there, with the token as its body. The frame is built by hand: a flag byte, the
# length, and the request's protobuf, whose every length is under 128 and takes one byte.
otlp_export() {
    local bridge text body time le="" i n any record scope resource request
    bridge=$(docker network inspect -f '{{(index .IPAM.Config 0).Gateway}}' bridge) || return 1
    text="ws-check-$1"
    body=$(printf '%s' "$text" | od -An -v -tx1 | tr -d ' \n')
    n=${#text}
    time=$(date +%s%N)
    for ((i = 0; i < 8; i++)); do le+=$(printf '%02x' $(((time >> (8 * i)) & 255))); done
    any=$(printf '0a%02x%s' "$n" "$body")
    record=$(printf '09%s2a%02x%s' "$le" $((n + 2)) "$any")
    scope=$(printf '12%02x%s' $((${#record} / 2)) "$record")
    resource=$(printf '12%02x%s' $((${#scope} / 2)) "$scope")
    request=$(printf '0a%02x%s' $((${#resource} / 2)) "$resource")
    printf '%b' "$(hex "00000000$(printf '%02x' $((${#request} / 2)))$request")" |
        docker run --rm -i "$image" sh -ec '
            apk add -q --no-cache curl
            curl --silent --show-error --max-time 10 --http2-prior-knowledge \
                --header "content-type: application/grpc" --header "te: trailers" --data-binary @- \
                --dump-header - --output /dev/null \
                "http://$1:4317/opentelemetry.proto.collector.logs.v1.LogsService/Export" |
                grep -qiE "^grpc-status: 0[[:space:]]*$"' sh "$bridge"
}

no_intake() { ! ss -Hltn | awk '{ print $4 }' | grep -q ':14317$'; }

socket_owner() { [ "$(stat -c '%U %a' /var/lib/ws/handles/otlp.sock)" = 'otelcol-contrib 600' ]; }

check9() {
    local arg token=
    for arg in "$@"; do
        case $arg in token=*) token=${arg#*=} ;; esac
    done
    [ -n "$token" ] || token=$(cut -c 1-8 /proc/sys/kernel/random/uuid)
    check "9 a container's log record is taken at the bridge address on 4317" otlp_export "$token"
    check "9 nothing in this guest listens on 14317" no_intake
    check "9 the collector's socket is its own, mode 600" socket_owner
}

main() {
    local arg
    [ $# -gt 0 ] || {
        echo "usage: guest.sh image=IMAGE 9 [token=TOKEN]" >&2
        exit 2
    }
    for arg in "$@"; do
        case $arg in image=*) image=${arg#*=} ;; esac
    done
    [ -n "$image" ] || {
        echo "guest.sh: no image=IMAGE, which guests.sh passes from .github/alpine.sh" >&2
        exit 2
    }
    for arg in "$@"; do
        case $arg in
        9) check9 "$@" ;;
        *=*) ;;
        *)
            echo "guest.sh: no check $arg" >&2
            exit 2
            ;;
        esac
    done
    [ "$fails" -eq 0 ]
}

# checks-test.sh sources the file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
