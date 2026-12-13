#!/bin/bash
# The host job's cases of the Telegram notifier, as root on the host. secrets-key-checks.sh runs
# them with its work, which holds the made-up token and chat. The first secrets run wrote notify.env
# before them. A fake Bot API on loopback, WS_NOTIFY_API's, stands in for Telegram's. See
# .github/workflows/README.md#the-host-job and ubuntu/roles/notify/README.md.
set -euo pipefail

work=$1
start=$2
host=$(hostname)
records=$work/bot
env_file=/etc/ws/notify.env
unit=ci-notify-fail.service
instance=ws-notify@$unit.service
local=/opt/ws/ubuntu/host/mise.local.toml
down=/run/ci-notify-down
# shellcheck source=.github/case-checks.sh
. "$(dirname "$0")/case-checks.sh"

[ ! -e "$local" ] || fail "$local stands before the cases"
# The doctor's timer would send verdicts of its own amid the cases', so it stops till their end,
# and a run under way ends first. The cases' mise file skips the check units, which wants it.
cleanup() {
    [ -z "${api:-}" ] || kill "$api" 2>/dev/null || true
    rm -f -- "/run/systemd/system/$unit" "$local" "$down" /var/lib/ws/notify/verdict
    systemctl daemon-reload
    systemctl reset-failed "$unit" 'ws-notify@*' 2>/dev/null || true
    systemctl start ws-doctor.timer
}
trap cleanup EXIT
systemctl stop ws-doctor.timer ws-doctor.service

# The fake API keeps each request's path and body, a JSON line each, in a file of root's alone, and
# logs nothing, as a path holds the token.
umask 077
: >"$records"
python3 -I - 127.0.0.1 18080 "$records" <<'EOF' &
import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

host, port, records = sys.argv[1], int(sys.argv[2]), sys.argv[3]


class Bot(BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        with open(records, "a", encoding="utf-8") as f:
            f.write(json.dumps({"path": self.path, "body": json.loads(body)}) + "\n")
        reply = b'{"ok":true,"result":{}}'
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(reply)))
        self.end_headers()
        self.wfile.write(reply)

    def log_message(self, *args):
        pass


HTTPServer((host, port), Bot).serve_forever()
EOF
api=$!
umask 022
must "the fake Bot API listens" waits 10 curl -s -o /dev/null http://127.0.0.1:18080/

# sent N TEXT: the fake took N messages of the text. verdicts counts the doctor's messages.
sent() { [ "$(jq -s --arg t "$2" '[.[] | select(.body.text == $t)] | length' "$records")" = "$1" ]; }
verdicts() { jq -s --arg t "$host: the doctor " '[.[] | select(.body.text | startswith($t))] | length' "$records"; }
# addressed: each request went to the token's path, for the chat. Neither enters an argument.
addressed() {
    cmp -s <(jq -r '.path' "$records" | sort -u) <(sed 's|.*|/bot&/sendMessage|' "$work/telegram") &&
        cmp -s <(jq -r '.body.chat_id' "$records" | sort -u) "$work/chat"
}

must "notify.env is root's 600" test "$(stat -c '%a %U %G' "$env_file")" = '600 root root'
must "notify.env holds the token" grep -qxF -f <(sed 's/^/WS_TELEGRAM_TOKEN=/' "$work/telegram") "$env_file"
must "main holds no notify.env" incus exec main -- test ! -e "$env_file"
must "notify test sends one message" /usr/local/bin/ws ubuntu host notify test
must "the test arrives" sent 1 "$host: a test of ws's notifier"
must "the test went to the token's path and the chat" addressed

must "ssh.service fails to the notifier" test "$(systemctl show -P OnFailure ssh.service)" = 'ws-notify@ssh.service.service'
must "the doctor's unit hides the drop-in" test -z "$(systemctl show -P OnFailure ws-doctor.service)"
must "the notifier's unit hides the drop-in" test -z "$(systemctl show -P OnFailure ws-notify@x.service.service)"

# A unit that fails sends one message, with systemd's result. Its own start limit stays out of the
# count, and each start waits for the last instance to end, as a start of one that runs merges.
printf '%s\n' '[Unit]' 'StartLimitIntervalSec=0' '[Service]' 'Type=oneshot' 'ExecStart=/bin/false' \
    >"/run/systemd/system/$unit"
systemctl daemon-reload
settled() {
    local state
    state=$(systemctl show -P ActiveState "$instance")
    [ -z "$(systemctl list-jobs --no-legend "$instance")" ] && { [ "$state" = inactive ] || [ "$state" = failed ]; }
}
fails_once() { ! systemctl start "$unit" && waits 30 settled; }
failure="$host: $unit failed (exit-code)"
must "a failed unit starts the notifier" fails_once
must "it sends one message" waits 30 sent 1 "$failure"
must "the failure went to the token's path and the chat" addressed
for _ in 1 2 3 4; do
    must "the unit fails again" fails_once
done
must "a unit in a loop sends 3 messages an hour" sent 3 "$failure"
must "the notifier stops at its start limit" test "$(systemctl show -P Result "$instance")" = start-limit-hit

# The doctor's verdict, by a check of the cases' own that fails while the file stands. The runner's
# reboot check skips, as in doctor-checks.sh, and so does units, as the timer stands stopped. The
# units that the cases failed are reset first.
systemctl reset-failed "$unit" 'ws-notify@*'
{
    printf '%s\n' '[doctor.checks.ci-notify]' 'description = "the cases hold the check up"' \
        "run = \"test ! -e $down\"" 'hint = "ci"' 'timeout = "5s"'
    printf '%s\n' '[doctor.checks.units]' 'description = "skipped while the timer stands stopped"' \
        'run = "true"' 'timeout = "5s"' 'os = ["macos"]'
    if [ -e /run/reboot-required ]; then
        printf '%s\n' '[doctor.checks.reboot]' 'description = "skipped on the runner"' 'run = "true"' \
            'timeout = "5s"' 'os = ["macos"]'
    fi
} | install -m 0644 /dev/stdin "$local"
# doctor VERDICT: the doctor runs, and its line of the verdict is VERDICT.
doctor() { /usr/local/bin/ws ubuntu host notify doctor 2>&1 >/dev/null | grep -xF -- "$1" >/dev/null; }
fail_text=$(printf '%s\n%s' "$host: the doctor fails:" '- ci-notify: ci')
must "the doctor passes" doctor 'the doctor passes'
must "a host that passes sends nothing" test "$(verdicts)" = 0
touch "$down"
must "the doctor fails on the cases' check" doctor 'the doctor fails: ci-notify'
must "a fail sends one message, naming the check" sent 1 "$fail_text"
must "the same fail stands" doctor 'the doctor fails: ci-notify'
must "the same fail sends nothing more" test "$(verdicts)" = 1
rm "$down"
must "the doctor passes again" doctor 'the doctor passes'
must "the pass sends one message" sent 1 "$host: the doctor passes again"

# The journal is read whole first, so that a failed read fails the case.
journal_clean() {
    local log
    log=$(journalctl --no-pager -q --since "@$start") && ! grep -qF -f "$work/telegram" <<<"$log"
}
must "the journal since the cases' start holds no token" journal_clean
