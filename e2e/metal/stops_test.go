package metal

import (
	"context"
	"errors"
	"fmt"
)

// lateStops fails where a unit ran into its stop's timeout in the boot before, which a shutdown
// waits 90 s for. It prints the journal's lines, and what Docker read of each such container. Those
// lines end where Docker stopped, which a container may outlive.
func (m *machine) lateStops(ctx context.Context) error {
	r := m.on(ctx, m.left(readBound), lateStopsScript)
	if r.Exits(3) != nil {
		return r.Exits(0)
	}
	fmt.Print(r.Stdout, r.Stderr)
	return errors.New("a unit ran into its stop's timeout in the boot before: the lines above name it")
}

// lateStopsScript exits 3 on a stop that timed out: a scope's, a service's, a mount's or a swap's,
// as systemd 259 words each. A journalctl that fails ends it, as grep's exit 1 alone is no match.
// tail cuts the container's lines, as docker's --tail counts them before --until drops the new.
const lateStopsScript = `log=$(journalctl -q -b -1 --no-pager -o short-monotonic)
[ -n "$log" ] || {
    echo "the journal holds no boot before" >&2
    exit 1
}
late=$(printf '%s\n' "$log" |
    grep -E "(Stopping|Unmounting|Deactivation|State '(stop|final)-[a-z-]*') timed out") || [ $? -eq 1 ]
[ -n "$late" ] || exit 0
echo "$late"
printf '%s\n' "$log" | grep -F 'Killing process' || [ $? -eq 1 ]
boot=$(uptime -s | tr ' ' T)
for id in $(echo "$late" | grep -o 'docker-[0-9a-f]*\.scope' | sort -u | sed 's/^docker-//; s/\.scope$//'); do
    echo "== the container $(docker inspect -f '{{.Name}}' "$id"), its last lines before $boot"
    docker logs --timestamps --until "$boot" "$id" 2>&1 | tail -n 40
done
exit 3`
