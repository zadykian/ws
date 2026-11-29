package incus

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/zadykian/ws/ubuntu/values"
)

// idKey is the instance's key that holds the guest's id on the host, as its uid and its gid. The
// instance keeps it, so that a guest's removal moves no other guest's id.
const idKey = "user.ws.uid"

// A guest's id is idBase + n, n from 1. It stays below root's subordinate range, which starts at
// 1000000 (mise.host.toml), so that no id a guest maps meets it.
const (
	idBase = 900000
	idTop  = 1000000
)

// guestIDs returns the id of each guest of the list, in its order. A guest keeps the id that its
// instance holds, and one with none takes the lowest that no instance holds. It fails where a
// guest of ws's holds an id out of the range, or one that another guest of ws's holds.
func guestIDs(held []Instance, guests []values.Guest) ([]int, error) {
	taken := map[int]bool{}
	owner := map[int]string{}
	have := map[string]int{}
	for _, inst := range held {
		text, ok := inst.Config[idKey]
		if !ok {
			continue
		}
		id, err := strconv.Atoi(text)
		valid := err == nil && id > idBase && id < idTop
		if valid {
			taken[id] = true
		}
		if !slices.Contains(inst.Profiles, ProfileName) {
			continue
		}
		if !valid {
			return nil, fmt.Errorf("the guest %s holds %s %q, not a number from %d to %d: ws never changes it, so set it back by hand",
				inst.Name, idKey, text, idBase+1, idTop-1)
		}
		if other, ok := owner[id]; ok {
			return nil, fmt.Errorf("the guests %s and %s both hold %s %d, so each would pass as the other on the host: set one back by hand",
				other, inst.Name, idKey, id)
		}
		owner[id], have[inst.Name] = inst.Name, id
	}
	ids := make([]int, len(guests))
	next := idBase + 1
	for i, g := range guests {
		if id, ok := have[g.Name]; ok {
			ids[i] = id
			continue
		}
		for taken[next] {
			next++
		}
		if next >= idTop {
			return nil, fmt.Errorf("no id is left below %d for the guest %s", idTop, g.Name)
		}
		ids[i], taken[next] = next, true
	}
	return ids, nil
}
