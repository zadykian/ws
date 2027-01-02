package secrets_test

// fakes stand in for the commands of the task that would reach the machine, GitHub or a key: each
// logs how the task called it under FAKE_LOG. fnox runs what follows its --, as fnox exec does.
// The task's exec of true exits FAKE_DECRYPT. mise prints FAKE_INPUTS as the state of the inputs.
// systemd-creds logs the deploy key's opens apart, as they come before ws judges the files.
var fakes = map[string]string{ //nolint:gosec // the fakes of commands, as systemd-creds, hold no secret
	"id": `echo "${FAKE_UID:-0}"`,
	"mise": `if [ "$*" = "-C $FAKE_SIDE -E ws,secrets settings get locked" ]; then
	echo "${FAKE_LOCKED-true}"
	exit 0
fi
if [ "$*" = "-C $FAKE_SIDE -E ws,secrets bootstrap secrets status --json" ]; then
	echo "$PWD" >>"$FAKE_LOG/mise-cwd"
	echo "${FAKE_INPUTS-[]}"
	exit "${FAKE_INPUTS_STATUS:-0}"
fi
echo "$*" >>"$FAKE_LOG/mise"
echo "$PWD" >>"$FAKE_LOG/mise-cwd"
echo "umask=$(umask) git=${GIT_SSH_COMMAND+s}${GIT_CONFIG_GLOBAL+g}${GIT_CONFIG_NOSYSTEM+n}${GIT_TERMINAL_PROMPT+p}" >>"$FAKE_LOG/mise-env"
exit "${FAKE_STATUS:-0}"`,
	"ssh": `echo "$*" >>"$FAKE_LOG/ssh"
echo "$(stat -c %a -- "$4") $(cat -- "$4")" >>"$FAKE_LOG/ssh-key"
echo 'git@github.com: Permission denied (publickey).' >&2
exit 255`,
	"fnox": `{
	echo "cwd=$PWD"
	echo "argv=$*"
	echo "key=${FNOX_AGE_KEY_FILE-}"
	echo "key_text=$(cat -- "$FNOX_AGE_KEY_FILE")"
	echo "age_key=${FNOX_AGE_KEY+set}"
	echo "age_identity=${FNOX_AGE_IDENTITY+set}"
	echo "profile=${FNOX_PROFILE+set}"
	echo "config_dir=${FNOX_CONFIG_DIR-}"
	echo "config=$(ls -A -- "$FNOX_CONFIG_DIR")"
	echo "daemon=${FNOX_DAEMON-}"
	echo "missing=${WS_C-unset},${WS_D-unset}"
} >>"$FAKE_LOG/fnox"
while [ "$1" != -- ]; do shift; done
shift
[ "$1" != true ] || exit "${FAKE_DECRYPT:-0}"
exec "$@"`,
	"systemd-creds": `if [ "$2" = --name=deploy ]; then
	echo "$*" >>"$FAKE_LOG/deploy-creds"
	echo THE-FAKE-DEPLOY-KEY
	exit "${FAKE_DEPLOY:-0}"
fi
echo "$*" >>"$FAKE_LOG/systemd-creds"
[ -z "${FAKE_OPEN:-}" ] || exit "$FAKE_OPEN"
echo IDENTITY-OF-THE-FAKE-FLEET-KEY`,
	"findmnt": `echo "$*" >>"$FAKE_LOG/findmnt"
echo "${FAKE_FSTYPE-tmpfs}"`,
}

// fakeWs stands in for /usr/local/bin/ws under the prefix. Its check of fnox.toml logs whether the
// fleet key opened before it, and how many files the tmpfs at FAKE_KEEP holds. It prints FAKE_NAMES
// and exits FAKE_CHECK. By default the file holds two inputs, and
// lacks none. Its list of the empty inputs prints FAKE_EMPTY and exits FAKE_EMPTY_STATUS. Any other
// call logs its arguments, and whether the bootstrap ran before it, and exits FAKE_WS.
const fakeWs = `if [ "$1 $2 $3 $4" = "ubuntu host secrets inputs" ]; then
	echo "${*:5} key=$([ -e "$FAKE_LOG/systemd-creds" ] && echo open || echo none) held=$(ls -A -- "$FAKE_KEEP" | wc -l)" >>"$FAKE_LOG/check"
	printf '%b' "${FAKE_NAMES-WS_A,WS_B\\n\\n}"
	exit "${FAKE_CHECK:-0}"
fi
if [ "$*" = "ubuntu host secrets empty" ]; then
	printf '%b' "${FAKE_EMPTY-}"
	exit "${FAKE_EMPTY_STATUS:-0}"
fi
echo "$* bootstrap=$([ -e "$FAKE_LOG/mise" ] && echo ran || echo none)" >>"$FAKE_LOG/ws"
exit "${FAKE_WS:-0}"`
