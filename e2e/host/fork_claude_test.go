package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// standInBody is the stand-in claude's script below its first two lines, which set project and
// hold.
const standInBody = `id= rc=0
[ "$1" = --resume ] && id=$2
[ -n "$id" ] || id=$(cat /proc/sys/kernel/random/uuid)
if [ -n "$project" ]; then
    mkdir -p "/root/.claude/projects/$project"
    : >>"/root/.claude/projects/$project/$id.jsonl"
    printf '{"session_id":"%s","cwd":"%s","source":"startup"}' "$id" "$(pwd -P)" |
        /usr/local/bin/ws ubuntu guest claude record || rc=$?
fi
printf 'host=%s pwd=%s auto=%s args=%s id=%s\n' "$(hostname)" "$(pwd -P)" "${REX_AUTOSTART-unset}" "$*" "$id" |
    tee -a /root/stand-in.log
[ -n "$hold" ] || exit "$rc"
for _ in $(seq 300); do
    [ -e /root/stand-in.stop ] && exit 0
    sleep 2
done
`

// standIn puts a claude of no login in main, which a fork clones. It prints a line and appends it
// to its log. With a project it opens the transcript PROJECT/ID.jsonl under main's projects, and
// runs the SessionStart hook's command as claude does. With hold it waits for /root/stand-in.stop,
// and without, it exits with the hook's code.
func standIn(project string, hold bool) func(context.Context) error {
	held := ""
	if hold {
		held = "1"
	}
	script := "#!/bin/sh\nproject=" + project + " hold=" + held + "\n" + standInBody
	return func(ctx context.Context) error {
		return e2e.Cmd{
			Args:  inMain("sh", "-c", "cat >/usr/local/bin/claude && chmod 755 /usr/local/bin/claude"),
			Stdin: strings.NewReader(script),
		}.Run(ctx).Exits(0)
	}
}

// dropStandIn takes the stand-in and its log out of main, whose later forks would clone the log.
func dropStandIn(ctx context.Context) {
	e2e.Run(ctx, inMain("rm", "-f", "/usr/local/bin/claude", "/root/stand-in.log")...)
}

// forkClaude holds the cases of claude's session command, over a stand-in claude that needs no
// login or network.
func forkClaude(t *testing.T) {
	const project = "/root/.claude/projects/-root-p92"
	e2e.Cleanup(t, boot+5*time.Minute, func(ctx context.Context) {
		drop(ctx, "c92")
		dropStandIn(ctx)
		e2e.Run(ctx, inMain("rm", "-rf", "/root/p92", project)...)
	})
	// out keeps the stand-in's line of the last session.
	var out string
	// session runs claude's session command in /root/p92 of main or, in a fork, of its fork c92.
	session := func(inFork bool) func(context.Context) error {
		at := []string{ws, "ubuntu", "guest", "claude", "session"}
		if inFork {
			at = append([]string{"/usr/local/bin/fork", "--label", "c92", "--"}, at...)
		}
		return func(ctx context.Context) error {
			r := booted(ctx, append([]string{"incus", "exec", "main", "--cwd", "/root/p92", "--"}, at...)...)
			out = r.Stdout
			return r.Exits(0)
		}
	}
	// line holds where the stand-in's line has the fields auto and args of the values.
	line := func(auto, args string) func(context.Context) error {
		want := regexp.MustCompile(`(?m)^host=.* pwd=/root/p92 auto=` + regexp.QuoteMeta(auto) + ` args=` +
			regexp.QuoteMeta(args) + ` id=.*$`)
		return func(context.Context) error {
			if !want.MatchString(out) {
				return fmt.Errorf("got the stand-in's line %q, want auto=%s args=%s", out, auto, args)
			}
			return nil
		}
	}
	// recorded holds where the fork c92's records hold the id.
	recorded := func(id string) func(context.Context) error {
		return func(ctx context.Context) error {
			fork, err := labelled(ctx, "c92")
			if err != nil {
				return err
			}
			r := guestFork(ctx, "exec", fork, "--", "sh", "-c", "cat /var/lib/ws/claude-sessions/*.json")
			if !strings.Contains(r.Stdout, `"id":"`+id+`"`) {
				return fmt.Errorf("got the fork's records %q, want the id %s", r.Text(), id)
			}
			return nil
		}
	}

	e2e.Check(t, "main's settings hold the record hook", ran(inMain("grep", "-q", "guest claude record", "/root/.claude/settings.json")...))
	e2e.Check(t, "main's settings keep Rex's hook", ran(inMain("grep", "-q", "rex __internal session-start", "/root/.claude/settings.json")...))
	e2e.Must(t, "main holds a stand-in claude", standIn("-root-p92", false))
	e2e.Must(t, "main holds a directory", ran(inMain("mkdir", "-p", "/root/p92")...))

	e2e.Must(t, "the first session in the fork exits 0", session(true))
	e2e.Check(t, "it runs plain claude with REX_AUTOSTART=0", line("0", ""))
	id := lastID(out)
	e2e.Check(t, "its transcript is in the volume main shares", ran(inMain("test", "-f", project+"/"+id+".jsonl")...))
	e2e.Check(t, "the fork's record holds the id", recorded(id))
	e2e.Check(t, "main holds no record", ran(inMain("test", "!", "-e", "/var/lib/ws/claude-sessions")...))

	e2e.Must(t, "the second session exits 0", session(true))
	e2e.Check(t, "it resumes the record's id", line("0", "--resume "+id))
	e2e.Check(t, "the record keeps the id", recorded(id))

	e2e.Must(t, "main loses the transcript", ran(inMain("rm", "-f", project+"/"+id+".jsonl")...))
	e2e.Must(t, "the third session exits 0", session(true))
	e2e.Check(t, "it runs plain claude again", line("0", ""))
	next := lastID(out)
	e2e.Check(t, "the new conversation has a new id", func(context.Context) error {
		if next == id {
			return fmt.Errorf("got the id %s again, want a new one", id)
		}
		return nil
	})
	e2e.Check(t, "the record follows the new id", recorded(next))

	e2e.Must(t, "a session in main exits 0", session(false))
}

// lastID gives the id of each of the stand-in's lines in out, as sed -n 's/.* id=//p' does.
func lastID(out string) string {
	var ids []string
	for line := range strings.Lines(out) {
		if i := strings.LastIndex(line, " id="); i >= 0 {
			ids = append(ids, strings.TrimSuffix(line[i+len(" id="):], "\n"))
		}
	}
	return strings.Join(ids, "\n")
}
