package cli

import (
	"slices"
	"strings"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// The host lab, whose hostname is ws-a, and the lines that ws macos servers enroll --server lab runs
// to read it and to register its deploy key.
const (
	labKey         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILab"
	olderKey       = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOld"
	labRecipient   = "age1seckeywsaqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
	olderRecipient = "age1seckeywsaprevqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
	labDeploy      = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYLab"
	fnoxKeyFile    = "/h/.config/fnox/age.txt"
	knownHosts     = "/h/.ssh/known_hosts"
	findLab        = "ssh-keygen -F host.lab -f " + knownHosts
	hostnameLine   = "ssh host.lab hostname"
	deployLine     = "ssh host.lab cat /var/lib/ws/keys/host/deploy.pub"
	keysLine       = secrets.GH + " api --paginate repos/o/n/keys"
	postLine       = secrets.GH + " api -X POST repos/o/n/keys -f title=ws-a -f key=" + labDeploy + " -F read_only=true"
	sealed         = "fnox-age-batch-v1:c2VhbGVk"
	fingerprint    = "256 SHA256:Zm9yIHRoZSB0ZXN0 no comment (ED25519)"
)

// sharedText is fnox.toml as init leaves it, with one value.
const sharedText = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "age1tag1qnano"
backup = "age1qbackup"
fleet = "age1qfleet"

[secrets]
S1 = { provider = "age", value = "` + sealed + `" }
`

// noFleetText is sharedText once the recipient fleet is dropped by hand, before init makes a new one.
var noFleetText = strings.Replace(sharedText, "fleet = \"age1qfleet\"\n", "", 1)

// labFixture is lab on a Mac that ran init, with its fnox key file and lab's key in known_hosts, and
// lab's deploy key on lab. The command runs at a terminal. The secrets repository holds files.
func labFixture(files map[string]string) (enginecli.Env, *secretstest.Mac) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(slotted("1"))
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	m.Files[fnoxKeyFile] = []byte("AGE-PLUGIN-YUBIKEY-1QQQ\n")
	m.Files[knownHosts] = []byte("host.srv ssh-ed25519 AAAA\nhost.lab " + labKey + "\n")
	m.Results[findLab] = effecttest.Result{Out: []byte("# Host host.lab found: line 2\nhost.lab " + labKey + "\n")}
	m.Results[hostnameLine] = effecttest.Result{Out: []byte("ws-a\n")}
	m.Results[deployLine] = effecttest.Result{Out: []byte(labDeploy + " deploy\n")}
	mac := secretstest.New(m, files)
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = mac
	p.Console = &clitest.Console{Terminal: true}
	return p, mac
}

// heldBy is the repository's files once key is ws-a's recipient, ws-a's profile holding a value.
// key is a secrets key, or a guest's host key that the tables still hold.
func heldBy(key string) map[string]string {
	return map[string]string{secrets.SharedFile: sharedText, secrets.ProfileFile("ws-a"): `[providers.host]
type = "age"

[providers.host.recipients]
nano = "age1tag1qnano"
backup = "age1qbackup"
ws-a = "` + key + `"

[secrets]
A1 = { provider = "host", value = "` + sealed + `" }
`}
}

// callAt is the index of the first call that holds part, or -1.
func callAt(calls []string, part string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, part) })
}

func cloned(calls []string) bool { return callAt(calls, " git clone ") >= 0 }
