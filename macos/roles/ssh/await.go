package ssh

import (
	"context"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
)

const (
	// loginBound is the most that a session waits, on both hops of a guest's together, and the age past
	// which a marker holds nobody.
	loginBound = 60 * time.Second
	// loginTick is the time between two looks, each of which may run ps.
	loginTick = 250 * time.Millisecond
)

// Await holds the ssh pid while another one logs in to the machine of the socket hash: till the
// socket answers, that ssh ends or loginBound passes. ssh makes the socket only after the login, so a
// marker beside it names the ssh that logs in. A fault ends the wait, as ssh logs in without it.
func Await(ctx context.Context, m effect.Machine, home, hash, pid string) {
	socket := path.Join(sshcfg.Expand(sshcfg.Sockets, home), hash)
	// Before the arguments, as a session that rides then starts no ps.
	if live(socket) {
		return
	}
	self := running(ctx, m, pid)[pid]
	s := sessionOf(self.args)
	if !s.rides {
		return
	}
	marker, err := os.OpenFile(socket+".login", os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // a file beside ssh's own socket
	if err != nil {
		return
	}
	defer func() { _ = marker.Close() }()
	start := time.Now()
	if goesOn(ctx, m, marker, pid, s.shares) {
		return
	}
	// A guest's ssh starts its jump's once its own wait has ended, so its age is what it waited.
	for end := start.Add(loginBound - running(ctx, m, self.parent)[self.parent].age); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return
		case <-time.After(loginTick):
		}
		if live(socket) || goesOn(ctx, m, marker, pid, s.shares) {
			return
		}
	}
}

// live reports whether a connection answers at the socket. A killed ssh leaves one that does not.
func live(socket string) bool {
	c, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// goesOn reports whether no other ssh logs in, by the marker, or the ssh pid is gone itself. Where
// pid's login shares, the marker then names it. A lock lets one of two go on: the kernel drops it
// with its process, and nobody waits for it.
func goesOn(ctx context.Context, m effect.Machine, marker *os.File, pid string, shares bool) bool {
	fd := int(marker.Fd())
	if syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false
	}
	defer func() { _ = syscall.Flock(fd, syscall.LOCK_UN) }()
	if other := holder(marker); other != "" && other != pid {
		sshs := running(ctx, m, pid, other)
		if _, runs := sshs[pid]; !runs {
			return true
		}
		if _, runs := sshs[other]; runs {
			return false
		}
	}
	if shares && marker.Truncate(0) == nil {
		_, _ = marker.WriteAt([]byte(pid+" "+strconv.FormatInt(time.Now().UnixMilli(), 10)+"\n"), 0)
	}
	return true
}

// holder is the process that the marker names, or "" where it holds nobody, as one empty, cut short or
// older than loginBound. A time ahead of the clock counts as old.
func holder(marker *os.File) string {
	text, err := io.ReadAll(io.NewSectionReader(marker, 0, 64))
	if err != nil || !strings.HasSuffix(string(text), "\n") {
		return ""
	}
	pid, at, _ := strings.Cut(strings.TrimSpace(string(text)), " ")
	ms, err := strconv.ParseInt(at, 10, 64)
	if age := time.Since(time.UnixMilli(ms)); err != nil || age < 0 || age >= loginBound {
		return ""
	}
	return pid
}

// process is a running ssh: the pid of its parent, the time since its start and its arguments.
type process struct {
	parent string
	age    time.Duration
	args   []string
}

// running gives each of the processes that is a running ssh, by its pid. A process that ended has no
// arguments, even where its parent has not taken its status yet.
func running(ctx context.Context, m effect.Machine, pids ...string) map[string]process {
	sshs := map[string]process{}
	out, err := m.Run(ctx, "ps", "-ww", "-o", "pid=", "-o", "ppid=", "-o", "etime=", "-o", "args=", "-p", strings.Join(pids, ","))
	if err != nil {
		return sshs
	}
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); len(f) > 3 && path.Base(f[3]) == "ssh" {
			sshs[f[0]] = process{parent: f[1], age: elapsed(f[2]), args: f[4:]}
		}
	}
	return sshs
}

// elapsed reads ps's etime, minutes:seconds. One of an hour or more has more parts, and counts as
// loginBound. macOS's ps has no count of seconds alone.
func elapsed(etime string) time.Duration {
	age, err := time.ParseDuration(strings.Replace(etime, ":", "m", 1) + "s")
	if err != nil {
		return loginBound
	}
	return age
}
