package daemon

import (
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const listCommand = "incus list --columns ns --format json"

// readCommand is the full read of one instance, which alone gives its init's PID.
func readCommand(name string) string { return "incus list name=" + name + " --format json" }

// initAt gives the running instance's init the PID on the host.
func initAt(m *effecttest.Machine, name string, pid int) {
	m.Results[readCommand(name)] = effecttest.Result{Out: fmt.Appendf(nil, `[{"name":%q,"status":"Running","state":{"pid":%d}}]`, name, pid)}
}

// held is an instance as incus lists it: a guest holds an id, a fork a parent too.
type held struct {
	name, status, parent, label, dir string
	id                               int
}

// incusList is the output of incus list for the instances.
func incusList(t *testing.T, all ...held) []byte {
	t.Helper()
	var out []Instance
	for _, h := range all {
		config := map[string]string{}
		if h.id != 0 {
			config[KeyID] = strconv.Itoa(h.id)
		}
		if h.parent != "" {
			config[KeyParent], config[KeyBorn] = h.parent, "2026-12-01T10:00:00Z"
		}
		if h.label != "" {
			config[KeyLabel] = h.label
		}
		if h.dir != "" {
			config[KeyDir] = h.dir
		}
		status := h.status
		if status == "" {
			status = "Running"
		}
		out = append(out, Instance{Name: h.name, Status: status, Profiles: []string{"ws"}, Config: config})
	}
	return instanceList(t, out...)
}

// family is two guests, each with forks: a holds a-1, which holds a-1-1, and a-2; b holds b-1.
func family(t *testing.T) []byte {
	return incusList(t,
		held{name: "a", id: 900001}, held{name: "b", id: 900002},
		held{name: "a-1", id: 900003, parent: "a", label: "first", dir: "/forks/a-1"},
		held{name: "a-2", id: 900004, parent: "a", status: "Stopped"},
		held{name: "a-1-1", id: 900005, parent: "a-1"},
		held{name: "b-1", id: 900006, parent: "b"})
}

func treeOf(t *testing.T, list []byte) *Tree {
	t.Helper()
	var all []Instance
	if err := json.Unmarshal(list, &all); err != nil {
		t.Fatal(err)
	}
	return NewTree(all)
}
