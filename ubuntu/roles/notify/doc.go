// Package notify sends the host's failures to a Telegram bot. See ubuntu/roles/notify/README.md.
package notify

const (
	// EnvFile holds the bot's token and chat, and the API's base, root's alone. No file stands where
	// the host has no token.
	EnvFile = "/etc/ws/notify.env"
	// TokenVar is the input that holds the bot's token, which the host's secrets task alone sets.
	TokenVar = "WS_TELEGRAM_TOKEN" //nolint:gosec // G101: the input's name, not its value
	// ChatVar is the input that holds the chat's numeric id.
	ChatVar = "WS_TELEGRAM_CHAT"
)
