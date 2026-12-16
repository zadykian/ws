package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/ubuntu/handles"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// member is a running fork's element of owned4: its address with its port.
type member struct {
	addr netip.Addr
	port string
}

// tables keeps the running forks' members in the host's sets, and in the file that a reload of
// the table includes. running is what it added, which the file holds.
type tables struct {
	s       *Service
	mu      sync.Mutex
	running map[string]member
}

// tablesPart adds a fork's members once its address is given, before its boot, and again once it
// runs, for a start that Incus made. A stop takes them out. The fork's NIC first takes its root
// guest's ACLs, as a host's run may have changed them.
func tablesPart(s *Service) Part {
	t := &tables{s: s, running: map[string]member{}}
	// Past the boot a failed add only logs, so the later parts' Started, the guard's stamp among
	// them, still run. An outside start of a fork that the service never started finds no address.
	started := func(ctx context.Context, f Fork) error {
		if err := t.bring(ctx, f); err != nil {
			s.Log(fmt.Sprintf("fork: the sets of %s after its start: %v", f.Name, err))
		}
		return nil
	}
	return Part{Name: "tables", Starting: t.bring, Started: started, Stopped: t.drop, Removing: t.drop,
		Reconcile: func(ctx context.Context, _ *Tree) error { return t.reconcile(ctx) }, Drift: t.drift}
}

// bring sets the fork's ACLs to its root's where they differ, then adds its members. bring, drop
// and reconcile each hold mu from their read of Incus, so none applies a list that another made
// stale.
func (t *tables) bring(ctx context.Context, f Fork) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, err := Instances(ctx, t.s.M)
	if err != nil {
		return err
	}
	if err := t.align(ctx, all, f.Name); err != nil {
		return err
	}
	at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == f.Name })
	m, ok := memberOf(all[at])
	if !ok {
		return fmt.Errorf("the fork %s holds no address, so the host's sets do not pass it", f.Name)
	}
	var gone []member
	if old, held := t.running[f.Name]; held && old != m {
		gone = append(gone, old)
	}
	next := maps.Clone(t.running)
	next[f.Name] = m
	return t.set(ctx, next, gone, []member{m})
}

// align sets the fork's NIC's ACLs to its root guest's, which Incus takes on a running NIC too. A
// fork with no root fails.
func (t *tables) align(ctx context.Context, all []Instance, name string) error {
	tree := NewTree(all)
	root, ok := tree.Root(name)
	at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == name })
	if !ok || at < 0 {
		return fmt.Errorf("the fork %s has no listed guest above it", name)
	}
	want := all[slices.IndexFunc(all, func(i Instance) bool { return i.Name == root })].ExpandedDevices[nic]["security.acls"]
	if all[at].ExpandedDevices[nic]["security.acls"] == want {
		return nil
	}
	args := []string{"config", "device", "unset", name, nic, "security.acls"}
	if want != "" {
		args = []string{"config", "device", "set", name, nic, "security.acls=" + want}
	}
	_, err := incus(ctx, t.s.M, editLimit, args...)
	return err
}

// drop destroys the fork's members: those it added, else those its NIC holds.
func (t *tables) drop(ctx context.Context, f Fork) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	m, held := t.running[f.Name]
	if !held {
		all, err := Instances(ctx, t.s.M)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == f.Name })
		if at < 0 {
			return nil
		}
		if m, held = memberOf(all[at]); !held {
			return nil
		}
	}
	next := maps.Clone(t.running)
	delete(next, f.Name)
	return t.set(ctx, next, []member{m}, nil)
}

// reconcile adds the members of each running fork, and of one that the service is starting. Its
// NIC takes its root's ACLs first, as a host's run may have changed them. It destroys those of a
// fork that runs no more, whose stop it missed, and writes the file whole.
func (t *tables) reconcile(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, err := Instances(ctx, t.s.M)
	if err != nil {
		return err
	}
	want := map[string]member{}
	var gone []member
	var errs []error
	for _, i := range all {
		st := ParseState(i.Config)
		if !st.IsFork() || st.Born.IsZero() {
			continue
		}
		up := i.Status == "Running" || t.s.events.starting(i.Name)
		if up {
			if err := t.align(ctx, all, i.Name); err != nil {
				errs = append(errs, err)
			}
		}
		m, ok := memberOf(i)
		switch {
		case !ok:
		case up:
			want[i.Name] = m
		default:
			gone = append(gone, m)
		}
	}
	for name, m := range t.running {
		if w, ok := want[name]; !ok || w != m {
			gone = append(gone, m)
		}
	}
	slices.SortFunc(gone, func(a, b member) int { return a.addr.Compare(b.addr) })
	return errors.Join(append(errs, t.set(ctx, want, slices.Compact(gone), sorted(want)))...)
}

// drift names each running fork whose NIC lacks its root's ACLs, as a host run that changed them
// leaves. A guest's NIC and a fork's are their own devices, so the tree's hold the ACLs that align
// reads.
func (t *tables) drift(tree *Tree) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, name := range tree.Names() {
		n, _ := tree.Node(name)
		root, ok := tree.Root(name)
		if !ok || !n.State.IsFork() || n.State.Born.IsZero() || n.Status != "Running" {
			continue
		}
		r, _ := tree.Node(root)
		if n.Devices[nic]["security.acls"] != r.Devices[nic]["security.acls"] {
			out = append(out, fmt.Sprintf("%s lacks the ACLs of %s", name, root))
		}
	}
	return out
}

// set writes the file of next, destroys gone and adds add, then keeps next. The file comes first,
// so that a reload of the table between the two loads what the sets are to hold.
func (t *tables) set(ctx context.Context, next map[string]member, gone, add []member) error {
	if err := t.write(next); err != nil {
		return err
	}
	if err := t.apply(ctx, gone, add); err != nil {
		return err
	}
	t.running = next
	return nil
}

// memberOf is the fork's member, by the incus role's source of a fork, which a host's run leaves
// to the service, and whether it has one.
func memberOf(i Instance) (member, bool) {
	source, port, ok := incusrole.ForkSource(i)
	addr, err := netip.ParseAddr(source)
	if !ok || err != nil {
		return member{}, false
	}
	return member{addr: addr, port: port}, true
}

// apply destroys gone, then adds add, in one nft transaction. A destroy of an element that the set
// lacks is no error, as a host's run may have taken it out first.
func (t *tables) apply(ctx context.Context, gone, add []member) error {
	script := script("destroy", gone) + script("add", add)
	if script == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, editLimit)
	defer cancel()
	_, err := t.s.M.RunInput(ctx, []byte(script), "nft", "-f", "-")
	return err
}

// script is nft's line of the verb on the members, or none where there is none.
func script(verb string, ms []member) string {
	if len(ms) == 0 {
		return ""
	}
	var owned []string
	for _, m := range ms {
		owned = append(owned, incusrole.Element(m.addr.String(), m.port))
	}
	return fmt.Sprintf("%s element %s { %s }\n", verb, incusrole.Owned4, strings.Join(owned, ", "))
}

// write replaces the file of the running forks' members, which a reload of the table includes.
func (t *tables) write(running map[string]member) error {
	dir := path.Dir(handles.ForkSets)
	for _, d := range []string{path.Dir(dir), dir} {
		if err := t.s.M.Mkdir(d, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	head := file.Header("#") + "\n# The fork service writes it at each start and stop of a fork.\n"
	return t.s.M.WriteAtomic(handles.ForkSets, []byte(head+script("add", sorted(running))), effect.Attrs{Mode: 0o600})
}

func sorted(ms map[string]member) []member {
	var out []member
	for _, name := range slices.Sorted(maps.Keys(ms)) {
		out = append(out, ms[name])
	}
	return out
}
