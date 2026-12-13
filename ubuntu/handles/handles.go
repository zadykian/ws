// Package handles lists what a host gives each guest: a way to a service of the host's, which
// holds the secret that the guest never does. The roles, the checks and the pages that name a
// handle read this list (ubuntu/roles/incus/README.md#the-handles).
package handles

import (
	"path"
	"regexp"
	"strconv"
)

// Dir is the one directory of a guest's sockets. A guest's proxy device makes its socket, never its
// directory, so the image holds it. It sits outside /run and /tmp, which a guest mounts after its
// devices start. Each socket there is named as the host's end is, where that is a socket.
const Dir = "/var/lib/ws/handles"

const (
	// GuestsDir holds a directory for each guest on the host, for the sockets that one guest alone
	// opens.
	GuestsDir = "/run/ws/guests"
	// IDKey is the instance's key that holds the guest's id on the host, as its uid and its gid.
	IDKey = "user.ws.uid"
	// GuestsIntake is the host's collector's OTLP/gRPC receiver of its guests, on its loopback, which
	// each guest's device connects to. Their data passes the collector on its way to SigNoz.
	GuestsIntake = "127.0.0.1:4319"
	// OtelcolID is the user ID and the group ID of otelcol-contrib in every guest. A guest's device
	// names them by number for the socket's owner, so ws makes the account before the .deb does.
	OtelcolID = 800
)

// The names that the incus role and the fork service share, as neither imports the other.
const (
	// IDBase and IDTop bound the ids of guests and forks, IDBase + n with n from 1. Root's
	// subordinate range starts at IDTop, so no id that a guest maps meets one.
	IDBase = 900000
	IDTop  = 1000000
	// PortPrefix starts the host's name of a guest's or a fork's NIC, 15 bytes at most.
	PortPrefix = "ws-"
	// ForkProfile is the profile that each fork takes: a guest's, less its autostart and snapshots.
	ForkProfile = "ws-fork"
	// Pool is the storage pool of every instance's disk and volume.
	Pool = "ws"
	// DockerDevice is the instance's device that mounts its volume of Docker's data.
	DockerDevice = "docker"
	// ParentKey is a fork's key that names its parent, the instance of its copy. A listed guest has
	// none.
	ParentKey = "user.ws.parent"
	// ForkMark is the file that a fork's create leaves in the fork, holding the fork's own name. A
	// listed guest holds none, so a guest's roles tell a fork by it.
	ForkMark = "/etc/ws/fork"
	// ForkRules is the file of claude's rules that a fork's create leaves in the fork, beside the
	// guest's own, which the clone holds.
	ForkRules = "/root/.claude/rules/ws-fork.md"
	// ForkSets is the fork service's file of the running forks' elements in the host's sets. The
	// table of sources includes it, so that a reload of the table keeps them.
	ForkSets = "/run/ws/forks/sets/forks.nft"
	// VPNACL is the egress ACL of the NIC of the guest that takes WS_IKEWARD_VIA_HOST. It leaves the
	// VPN's floors out of its drop. A fork takes its root guest's ACLs, and is in the VPN's set by
	// this one.
	VPNACL = "ws-egress-vpn"
)

// ForkPort is the host's name of the NIC of the fork whose id is id: ws-fN, N its id less IDBase.
// A guest's name never takes the form fN, so no fork's port meets a guest's.
func ForkPort(id int) string { return PortPrefix + "f" + strconv.Itoa(id-IDBase) }

// forkPort and forkSuffix match the forms that ForkPort and ForkName build.
var (
	forkPort   = regexp.MustCompile(`^` + PortPrefix + `f[0-9]+$`)
	forkSuffix = regexp.MustCompile(`-[0-9]+$`)
)

// IsForkPort reports whether port has the form that ForkPort builds.
func IsForkPort(port string) bool { return forkPort.MatchString(port) }

// ForkName is the name of the fork that the instance parent gives as its n-th: PARENT-N.
func ForkName(parent string, n int) string { return parent + "-" + strconv.Itoa(n) }

// IsForkName reports whether name ends as a fork's name does: a dash and digits.
func IsForkName(name string) bool { return forkSuffix.MatchString(name) }

// DockerVolume is the name of the volume that holds the Docker data of the instance name.
func DockerVolume(name string) string { return name + "-docker" }

// Handle is one proxy device of a guest's instance. Its guest end is a socket, or a port on the
// guest's loopback where the program takes no socket. Its host end is a file in the guest's own
// directory on the host, or an address on the host's loopback.
type Handle struct {
	// Device is the device's name in the instance.
	Device string
	// Socket is the guest end's path, empty where the program takes a port.
	Socket string
	// Port is the guest end's address on the guest's loopback, where Socket is empty.
	Port string
	// HostFile is the host end's file name in the guest's directory, empty where HostAddr is set.
	HostFile string
	// HostAddr is the host end's address on the host's loopback, empty where HostFile is set.
	HostAddr string
	// Owner is the number of the socket's user and group in the guest, and Mode its mode.
	Owner int
	Mode  string
}

// The handles of a guest. Each guest socket sits outside /run, which a guest mounts over what
// Incus binds there.
var (
	// OTLP leads a guest's collector to the host's collector, by a socket that otelcol-contrib alone
	// opens.
	OTLP = Handle{Device: "otlp", Socket: Dir + "/otlp.sock", HostAddr: GuestsIntake, Owner: OtelcolID, Mode: "0600"}
	// SSHAgent leads a guest's ssh to the host's agent of its key, by a socket that root alone opens.
	SSHAgent = Handle{Device: "ssh-agent", Socket: Dir + "/ssh-agent.sock", HostFile: "ssh-agent.sock", Mode: "0600"}
	// GitProxyGH leads a guest's gh to its git proxy on the host, by a socket that root alone opens.
	GitProxyGH = Handle{Device: "git-proxy-gh", Socket: Dir + "/git-proxy-gh.sock", HostFile: "git-proxy-gh.sock", Mode: "0600"}
	// GitProxyGit leads a guest's git to its git proxy, on the guest's loopback, as git takes no
	// socket. The git proxy routes a call by this Host and the path's first part.
	GitProxyGit = Handle{Device: "git-proxy-git", Port: "127.0.0.1:14380", HostFile: "git-proxy-git.sock"}
	// AptCache leads a guest's apt to the host's apt-cacher-ng, on the guest's loopback, as apt's
	// proxy is a URL. A guest's probe finds it there (aptcache's README).
	AptCache = Handle{Device: "apt-cache", Port: "127.0.0.1:3142", HostFile: "apt-cache.sock"}
	// Fork leads a guest's fork command to the host's fork service, by a socket that root alone opens.
	Fork = Handle{Device: "fork", Socket: Dir + "/fork.sock", HostFile: "fork.sock", Mode: "0600"}
)

// All returns the handles in the order of a guest's devices. A guest's registry mirrors, which the
// host's values count, come after them (Mirrors).
func All() []Handle { return []Handle{OTLP, SSHAgent, GitProxyGH, GitProxyGit, AptCache, Fork} }

// The ports of the host's registry mirrors on its loopback, and on each guest's. The Nth mirror
// takes MirrorBase+N. Its debug server takes MirrorDebugBase+N, on the host alone. A guest's Docker
// takes each as plain HTTP. The build cache's registry takes the number 0.
const (
	MirrorBase      = 14400
	MirrorDebugBase = 14500
	// MaxMirrors is how many mirrors the ports hold.
	MaxMirrors = 99
	// CacheAddr is the build cache's address on the host's loopback and on each guest's, and
	// CacheDebugAddr its debug server's, on the host alone.
	CacheAddr      = "127.0.0.1:14400"
	CacheDebugAddr = "127.0.0.1:14500"
)

// RegistryCache leads a guest's Docker and BuildKit to the host's writable registry, which holds a
// build's images and cache. Its port is on the guest's loopback. It sits beside the fixed handles,
// as a mirror does, so that All holds the fixed handles alone.
var RegistryCache = Handle{Device: "registry-cache", Port: CacheAddr, HostAddr: CacheAddr}

// MirrorAddr is the address of the Nth mirror, counted from 1, on the host's loopback and on a
// guest's.
func MirrorAddr(n int) string { return "127.0.0.1:" + strconv.Itoa(MirrorBase+n) }

// MirrorDebugAddr is the address of the Nth mirror's debug server, on the host's loopback.
func MirrorDebugAddr(n int) string { return "127.0.0.1:" + strconv.Itoa(MirrorDebugBase+n) }

// Mirror returns the handle of the Nth registry mirror, the device registry-mirror-N. Its port on
// the guest's loopback leads to the same port on the host's.
func Mirror(n int) Handle {
	addr := MirrorAddr(n)
	return Handle{Device: "registry-mirror-" + strconv.Itoa(n), Port: addr, HostAddr: addr}
}

// Mirrors returns the handles of the first n registry mirrors.
func Mirrors(n int) []Handle {
	var hs []Handle
	for i := 1; i <= n; i++ {
		hs = append(hs, Mirror(i))
	}
	return hs
}

// Listen returns the device's listen key: the guest's end.
func (h Handle) Listen() string {
	if h.Socket != "" {
		return "unix:" + h.Socket
	}
	return "tcp:" + h.Port
}

// Connect returns the device's connect key: the host's end. guestDir is the guest's own directory
// on the host.
func (h Handle) Connect(guestDir string) string {
	if h.HostAddr != "" {
		return "tcp:" + h.HostAddr
	}
	return "unix:" + path.Join(guestDir, h.HostFile)
}

// Proxy builds the instance's proxy device of the handle. guestDir is the guest's own
// directory on the host, and id the guest's id. Its proxy runs as that id, never as the host's
// root. A socket in the guest has its owner and its mode.
func (h Handle) Proxy(guestDir string, id int) map[string]any {
	proxy := strconv.Itoa(id)
	dev := map[string]any{
		"type": "proxy", "bind": "instance",
		"listen": h.Listen(), "connect": h.Connect(guestDir),
		"security.uid": proxy, "security.gid": proxy,
	}
	if h.Socket != "" {
		owner := strconv.Itoa(h.Owner)
		dev["uid"], dev["gid"], dev["mode"] = owner, owner, h.Mode
	}
	return dev
}
