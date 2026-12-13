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
run without the task keeps the file as the last run with it wrote it.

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

## See also

- [The secrets](../secrets/README.md#the-inputs), for where the inputs' values live.
- [doctor](../doctor/README.md), the checks whose verdict the bot hears.
