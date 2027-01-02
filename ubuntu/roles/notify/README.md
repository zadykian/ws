# notify

The `notify` role sends a host's failures to a Telegram bot, so that a failure reaches its owner
with no one at SigNoz's dashboards. The bot only sends: it takes no command, so the host opens no
webhook and polls nothing. A guest sends nothing. The role stays off on a host with no token.

## Use

### The inputs

The bot's token, `123456:ABC-def...`, is the host's secret input `WS_TELEGRAM_TOKEN`, and the
chat's numeric id is `WS_TELEGRAM_CHAT` ([Secret inputs](../frame/README.md#secret-inputs)). A
run of the secrets task writes both to `/etc/ws/notify.env`, root's and 0600, and removes the file
where the token is empty. Its check refuses a token of another form, or a token with no chat. A
run without the task keeps the file as the last run with it wrote it. The runbook makes the bot
and sets both ([The bot](../../runbook.md#the-bot)).

The token takes no credential, as an alert must outlive a broken TPM seal: the file system alone
guards it, as it does three other inputs.

### The API's base

`WS_NOTIFY_API` names the Bot API's base, `https://api.telegram.org` by default. The token rides in
each request's path, so the value takes https, or http to `127.0.0.1`, `::1` or `localhost` alone,
as CI's stand-in for the API is. It takes no path, query or user. `notify.env` holds it too, so a
send reads no values file, and a change of it waits for a setup run.

### Sending

As root on the host:

- `ws ubuntu host notify test` sends one message, which proves the token and the chat.
- `ws ubuntu host notify send` sends its standard input, 4000 characters of it at most.

Each message starts with the host's name. Each command exits 1 where `notify.env` is missing, or
where the send fails within its 10 s. An error never holds the token: it names the API's host
alone, as the token sits in each request's path.

### Failed units

A drop-in for each service, socket and mount of the host, `ws-notify.conf` in
`/etc/systemd/system/service.d/`, `socket.d/` and `mount.d/`, sets
`OnFailure=ws-notify@%n.service`. So each failed unit, ws's or not, starts an instance of
`ws-notify@.service`, which runs `ws ubuntu host notify unit`. It sends `HOST: UNIT failed
(RESULT)`, the result as systemd gives it, such as `exit-code` or `signal`. The message holds no
line of the unit's log, as one may hold a secret, and the message passes a third party. A host with
no `notify.env` skips the instance.

The notifier's own unit and the doctor's, `ws-doctor.service`, hide the drop-in: each holds a link
of its name to `/dev/null` in its own `.d` directory. So a failed send starts no other.

### The doctor's verdict

The doctor's timer runs `ws ubuntu host notify doctor` ([The timer](../doctor/README.md#the-timer)).
It runs `ws ubuntu host doctor --json`, prints the report, and reads its verdict: the checks that
fail or time out, and mise's own errors. Output that does not parse, or names
neither a check nor an error, is the verdict `no report`. A check over several parts also gives
subjects, which name what failed ([A role's check](../doctor/README.md#a-roles-check)). The command
empties `/run/ws/doctor` first, so a subject there is this run's.

It sends only where a pair of check and subject is new or ended, against those of the last verdict
sent, in `/var/lib/ws/notify/verdict`:

```text
HOST: new: guests (lab: down)
ended: guests (main: docker.service failed)
the doctor fails:
- guests (lab: down): HINT
- units (ws-doctor.timer is not active): HINT
```

- `new:` and `ended:` stand only where the last verdict failed too. A first fail opens with
  `the doctor fails:`.
- A run in which no check ran ends no check's fault, as it read none.
- `HOST: the doctor passes again` comes where no fault is left.
- A message shows 64 characters of a subject, 3 subjects of a check and 3 pairs of each first line,
  and counts the rest. The file holds every pair whole, so a fault that goes unshown still sends.

A hint's change alone is no change, and a missing file is a verdict that passes, so a new host
that passes sends nothing. The file takes the new verdict once the send succeeds, so a failed send
waits for the next hour's run. A guest sends nothing of its own: the doctor's check `guests` names
a guest's failed unit. The command exits 0 on any verdict, and 1 where the doctor gave no report,
after it sends that.

## Limits

### A fault that comes and goes

Each change of the faults sends, so a guest that answers every other hour sends a message each hour.
A check that times out, or ends in an error, writes no subject. So its message ends the older ones,
as `ended: guests (lab: down)`, though `lab` may still be down. `reboot` makes a guest that does not
answer a note, so an upgrade that waits there ends too. `services` and `disks-pool` give no subject,
so a second fault of theirs sends nothing. A service that fails sends its own message.

### A unit in a loop

systemd starts the `OnFailure=` unit at each failure of a unit that restarts. ws-fans, ws-forks,
ws-git-proxy, ws-registry@ and ws-ssh-agent restart 5 s after one. Its own limit, 5 starts in 10 s,
bounds no such loop. So `ws-notify@.service` takes `StartLimitIntervalSec=1h` and `StartLimitBurst=3`:
3 messages an hour at most for each unit. The fourth start in the hour fails the instance, which the
doctor's check `failed` then lists. It stays failed until a start that the limit lets through, or
until `systemctl reset-failed`. The failing unit keeps its own restarts.

## See also

- [The secrets](../secrets/README.md#the-inputs), for where the inputs' values live.
- [doctor](../doctor/README.md), the checks whose verdict the bot hears.
