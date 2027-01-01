package values

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/slot"
)

// Server is one server of servers/ as the read of the Mac's values found it.
type Server struct {
	Name, File string
	// Conf holds the file's values. Empty where FileErr refuses the file.
	Conf Conf
	// Err is the server's refusal, in its own file's words, or nil: a bad file, or a value that
	// another server holds too.
	Err error
	// fileErr is Err before the clashes between servers.
	fileErr error
	// read holds the values that the file gave, even where FileErr refuses it.
	read Conf
	// slotErr is the refusal of the file's slot alone, which Slot returns.
	slotErr error
}

// FileErr returns the refusal of the server's own file, which is missing or bad. It holds no
// clash with another server.
func (s Server) FileErr() error { return s.fileErr }

// Fleet is each server's file in servers/, read once.
type Fleet struct {
	// NamesErr is the refusal of servers/ itself, such as a name that is bad.
	NamesErr error
	// Servers holds each server, accepted or refused, in order.
	Servers []Server
	// dir is the servers' directory, which Lookup's refusals name.
	dir string
	// whole is Servers as read, which Without leaves, as a removal is judged by every server.
	whole []Server
}

// ReadFleet reads each server's file in dir, the servers' directory, once, and works out each clash
// between servers. It returns no error: each refusal sits in the field of the file that it names.
func ReadFleet(m effect.Machine, dir string) Fleet {
	f := Fleet{dir: dir}
	var names []string
	names, f.NamesErr = Servers(m, dir)
	for _, n := range names {
		f.Servers = append(f.Servers, readServer(m, dir, n))
	}
	f = f.clash()
	f.whole = f.Servers
	return f
}

// readServer reads the file of the server called name in dir, with its refusals but the clashes.
func readServer(m effect.Machine, dir, name string) Server {
	s := Server{Name: name, File: ServerPath(dir, name)}
	text, err := m.ReadFile(s.File)
	if errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("%s is missing: macos/values/README.md says what goes in it", s.File)
	}
	if err != nil {
		s.fileErr, s.slotErr = err, err
		return s
	}
	c, errs := Parse(string(text))
	s.read, s.slotErr, s.fileErr = c, inFile(s.File, slotErrors(errs)), inFile(s.File, errs)
	if s.fileErr == nil {
		s.Conf = c
	}
	return s
}

// slotErrors returns those of a file's refusals that leave its slot unknown. One that names no key
// does, as no key of the file is read then, or the key refused may be WS_SLOT misspelt.
func slotErrors(errs []Error) []Error {
	return slices.DeleteFunc(slices.Clone(errs), func(e Error) bool { return e.Key != "" && e.Key != "WS_SLOT" })
}

// clash sets each server's refusal: its file's, else what it takes that another server whose file
// is accepted takes too ([clashes]). Both servers refuse, so no order of servers decides which
// does.
func (f Fleet) clash() Fleet {
	var accepted []Sibling
	for _, s := range f.Servers {
		if s.fileErr == nil {
			accepted = append(accepted, Sibling{Name: s.Name, File: s.File, Conf: s.Conf})
		}
	}
	servers := slices.Clone(f.Servers)
	for i, s := range servers {
		s.Err = s.fileErr
		if s.Err == nil {
			var all []error
			for _, e := range clashes(s.Conf, slices.DeleteFunc(slices.Clone(accepted),
				func(o Sibling) bool { return o.Name == s.Name })) {
				all = append(all, errors.New(e.In(s.File)))
			}
			s.Err = errors.Join(all...)
		}
		servers[i] = s
	}
	f.Servers = servers
	return f
}

// Without returns the fleet as it stands once the server called name is gone, with the clashes of
// the others with it gone too.
func (f Fleet) Without(name string) Fleet {
	f.Servers = slices.DeleteFunc(slices.Clone(f.Servers), func(s Server) bool { return s.Name == name })
	return f.clash()
}

// Server returns the server called name, and whether the Mac has it.
func (f Fleet) Server(name string) (Server, bool) {
	i := slices.IndexFunc(f.Servers, func(s Server) bool { return s.Name == name })
	if i < 0 {
		return Server{}, false
	}
	return f.Servers[i], true
}

// Lookup returns the server called name, or the refusal of a bad name, of servers/ itself or of a
// server that the Mac lacks. A server whose file is refused is found too, its refusal in Err.
func (f Fleet) Lookup(name string) (Server, error) {
	if !IsName(name) {
		return Server{}, fmt.Errorf("%s is not a server's name: %s", name, NameForm)
	}
	if f.NamesErr != nil {
		return Server{}, f.NamesErr
	}
	if len(f.Servers) == 0 {
		return Server{}, fmt.Errorf("no server in %s: add one by ws macos servers add NAME", f.dir)
	}
	s, ok := f.Server(name)
	if !ok {
		return Server{}, fmt.Errorf("no server named %s in %s, which holds %s", name, f.dir, List(f.Names()))
	}
	return s, nil
}

// Names returns the servers' names, in order.
func (f Fleet) Names() []string {
	names := make([]string, 0, len(f.Servers))
	for _, s := range f.Servers {
		names = append(names, s.Name)
	}
	return names
}

// Accepted returns the servers that nothing refuses.
func (f Fleet) Accepted() []Server {
	return slices.DeleteFunc(slices.Clone(f.Servers), func(s Server) bool { return s.Err != nil })
}

// Refused returns the refusal of each refused server, each worded as [refuseSibling] does, or nil
// where none is refused.
func (f Fleet) Refused() error {
	var all []error
	for _, s := range f.Servers {
		if s.Err != nil {
			all = append(all, refuseSibling(s.Name, s.Err, f.removable(s.Name)))
		}
	}
	return errors.Join(all...)
}

// removable reports whether ws macos servers remove takes the server called name. It refuses the
// Mac's last server, and any server while another that stays is refused.
func (f Fleet) removable(name string) bool {
	f.Servers = f.whole
	stays := f.Without(name)
	return len(stays.Servers) > 0 && len(stays.Accepted()) == len(stays.Servers)
}

// Refusal returns every refusal of the read once: servers/'s and each server's, in the words of its
// own file.
func (f Fleet) Refusal() error {
	return errors.Join(f.NamesErr, f.Refused())
}

// Slot returns the slot that the server's own file gives, 0 where it sets none. It refuses a file
// that does not load, and one whose WS_SLOT is refused. Another key's refusal leaves the slot.
func (s Server) Slot() (slot.Slot, error) {
	if s.slotErr != nil {
		return 0, s.slotErr
	}
	return s.read.HostSlot(), nil
}

// FreeSlot returns the smallest slot that no server's file holds, and false where every slot is
// taken. A file refused for another key keeps its slot too.
func (f Fleet) FreeSlot() (slot.Slot, bool) {
	taken := map[slot.Slot]bool{}
	for _, s := range f.Servers {
		taken[s.read.HostSlot()] = true
	}
	for n := range slot.Last + 1 {
		if s, _ := slot.Of(n); !taken[s] {
			return s, true
		}
	}
	return 0, false
}

// Admits returns the refusal of text as the file of the server called name in dir. It refuses a
// bad key, keys that do not go together, and what another server whose file passes takes too.
func (f Fleet) Admits(dir, name, text string) error {
	file := ServerPath(dir, name)
	c, errs := Parse(text)
	if len(errs) == 0 {
		var others []Sibling
		for _, s := range f.Servers {
			if s.fileErr == nil && s.Name != name {
				others = append(others, Sibling{Name: s.Name, File: s.File, Conf: s.Conf})
			}
		}
		errs = clashes(c, others)
	}
	return inFile(file, errs)
}
