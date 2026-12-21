package incus

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// guestIDs returns the id of each guest of the list, in its order. A guest keeps the id that its
// instance holds, and one with none takes the lowest that no instance holds. It fails where a guest
// of ws's holds an id out of the range or another's. It fails too where a guest needs a new id
// while Incus cannot read an instance, which may hold any.
func guestIDs(held []Instance, guests []values.Guest) ([]int, error) {
	taken := map[int]bool{}
	owner := map[int]string{}
	have := map[string]int{}
	unread := ""
	for _, inst := range held {
		if inst.Stopping && len(inst.Config) == 0 {
			unread = inst.Name
		}
		text, ok := inst.Config[handles.IDKey]
		if !ok {
			continue
		}
		id, err := strconv.Atoi(text)
		valid := err == nil && id > handles.IDBase && id < handles.IDTop
		if valid {
			taken[id] = true
		}
		if !slices.Contains(inst.Profiles, ProfileName) {
			continue
		}
		if !valid {
			return nil, fmt.Errorf("the guest %s holds %s %q, not a number from %d to %d: set it back by hand",
				inst.Name, handles.IDKey, text, handles.IDBase+1, handles.IDTop-1)
		}
		if other, ok := owner[id]; ok {
			return nil, fmt.Errorf("the guests %s and %s both hold %s %d: set one back by hand",
				other, inst.Name, handles.IDKey, id)
		}
		owner[id], have[inst.Name] = inst.Name, id
	}
	ids := make([]int, len(guests))
	next := handles.IDBase + 1
	for i, g := range guests {
		if id, ok := have[g.Name]; ok {
			ids[i] = id
			continue
		}
		if unread != "" {
			return nil, fmt.Errorf("incus cannot read %s now, so no id is sure to be free for the guest %s: run again", unread, g.Name)
		}
		for taken[next] {
			next++
		}
		if next >= handles.IDTop {
			return nil, fmt.Errorf("no id is left below %d for the guest %s", handles.IDTop, g.Name)
		}
		ids[i], taken[next] = next, true
	}
	return ids, nil
}
