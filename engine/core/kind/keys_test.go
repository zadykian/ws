package kind

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
)

// The keys of u's file, with two fingerprints. lostKey's data is short, as a unit reads any line of the
// file that it replaces.
const (
	deskKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"
	deskSum  = "SHA256:ny1pKDrKA3SGKzIYaQMN0UxAIuewGAQMR8GG8jaS2lI"
	padKey   = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBGdTA5vdYQlDLAISnN+KR6DdPvOmyX1YuzHikYP8xGNtUfDa3eIEVwoKWVkZnIOLY4YixdYVnMC1VUNgwmJuQ0s="
	lostKey  = "ssh-ed25519 AAAA"
	lostSum  = "SHA256:cJ6AyISHokEeHuTfufIqhhSS0gxHZRUMDHlKvXD4FHw"
	keysHead = "write " + keysOfU + ": "
)

// keysUnit is a unit of the kind keys that gives u the lines.
func keysUnit(lines ...string) string {
	return "[keys.a]\nuser = \"u\"\nhome = \"/home/u\"\nkeys = [\"" + strings.Join(lines, `", "`) + "\"]\n"
}

func TestKeysPlanNamesEachKeyThatLeaves(t *testing.T) {
	t.Parallel()
	both := deskKey + "\n" + padKey + "\n"
	for name, c := range map[string]struct {
		held string
		mode fs.FileMode
		want []string
	}{
		"in sync":               {held: both, mode: 0o600},
		"another order":         {held: padKey + "\n" + deskKey + "\n", mode: 0o600},
		"comments":              {held: "# mine\n\n" + deskKey + " me@desk\n" + padKey + " me@pad", mode: 0o600},
		"a key twice":           {held: both + deskKey + "\n", mode: 0o600},
		"no file":               {want: []string{keysHead + "add 2 key(s)"}},
		"a key that joins":      {held: padKey + "\n", mode: 0o600, want: []string{keysHead + "add 1 key(s)"}},
		"a key that leaves":     {held: lostKey + " lost\n" + both, mode: 0o600, want: []string{keysHead + "remove " + lostSum}},
		"one leaves, one joins": {held: lostKey + "\n" + padKey + "\n", mode: 0o600, want: []string{keysHead + "remove " + lostSum + "; add 1 key(s)"}},
		"an option": {held: `from="10.0.0.0/8" ` + deskKey + "\n" + padKey + "\n", mode: 0o600,
			want: []string{keysHead + "remove " + deskSum + " behind its options; add 1 key(s)"}},
		"an option on a key's twin": {held: "no-pty " + deskKey + "\n" + both, mode: 0o600,
			want: []string{keysHead + "remove " + deskSum + " behind its options"}},
		"a line of no key": {held: both + "junk\n", mode: 0o600, want: []string{keysHead + "remove a line that holds no key"}},
		"two keys that leave": {held: lostKey + "\ncommand=\"x\" " + lostKey + "\n" + both, mode: 0o600,
			want: []string{keysHead + "remove " + lostSum + ", " + lostSum + " behind its options"}},
		"a mode": {held: both, mode: 0o644, want: []string{"set owner 1001:1001 and mode 600 of " + keysOfU}},
	} {
		e, m, _, _ := testEnv()
		withAccount(m)
		withKeys(m, c.held, c.mode)
		if c.held == "" {
			delete(m.Files, keysOfU)
		}
		units := loadOne(t, e, keysUnit(deskKey, padKey), nil)
		if got := headlines(t, units[0].Step); !slices.Equal(got, c.want) {
			t.Errorf("%s: plan = %q, want %q", name, got, c.want)
		}
	}
}

// The write takes the whole file, so a second plan is empty. The run's end names each key that lost
// its login, and none that keeps one without its options.
func TestKeysWriteReplacesTheFile(t *testing.T) {
	t.Parallel()
	e, m, _, out := testEnv()
	withAccount(m)
	withKeys(m, "# mine\n"+lostKey+" lost\nno-pty "+deskKey+"\njunk\n", 0o644)
	m.Dirs["/home/u/.ssh"] = 0o775
	units := loadOne(t, e, keysUnit(deskKey+" desk", padKey), nil)
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files[keysOfU]), deskKey+" desk\n"+padKey+"\n"; got != want {
		t.Errorf("the file holds %q, want %q", got, want)
	}
	for at, mode := range map[string]fs.FileMode{keysOfU: 0o600, "/home/u/.ssh": 0o700} {
		if got, err := m.RootAttrs(at); err != nil || got != (effect.Attrs{UID: 1001, GID: 1001, Mode: mode}) {
			t.Errorf("%s has %+v, %v; want u's at %o", at, got, err, mode)
		}
	}
	byHand := slices.DeleteFunc(out.Lines, func(l string) bool { return !strings.HasPrefix(l, "by hand: ") })
	if want := []string{"by hand: " + lostSum + " left " + keysOfU + ": end each session that it opened, as those go on"}; !slices.Equal(byHand, want) {
		t.Errorf("the run's end says %q, want %q", byHand, want)
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

func TestKeysWriteMakesTheDirectory(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	units := loadOne(t, e, keysUnit(deskKey), nil)
	if err := run(t, e, units); err != nil || m.Dirs["/home/u/.ssh"] != 0o700 || string(m.Files[keysOfU]) != deskKey+"\n" {
		t.Errorf("run = %v, .ssh at %o, the file %q; want the key below a directory at 700", err, m.Dirs["/home/u/.ssh"], m.Files[keysOfU])
	}
}

func TestKeysRefusesALinkAndAnotherHome(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ link, home, want string }{
		"a link at the file":      {link: keysOfU, home: "/home/u", want: keysOfU + " is a link"},
		"a link at the directory": {link: "/home/u/.ssh", home: "/home/u", want: "/home/u/.ssh is a link"},
		"another home":            {home: "/srv/u", want: "home /srv/u is not u's home, /home/u"},
	} {
		e, m, _, _ := testEnv()
		withAccount(m)
		if c.link != "" {
			m.Links[c.link] = "/srv/keys"
		}
		units := loadOne(t, e, strings.Replace(keysUnit(deskKey), "/home/u", c.home, 1), nil)
		if _, err := units[0].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: plan = %v, want %q", name, err, c.want)
		}
	}
}

// A list that would lock u out fails the load, so that no unit of the spec runs.
func TestKeysLoadRefusesALockout(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for spec, want := range map[string]string{
		"[keys.a]\nuser = \"u\"\nhome = \"/home/u\"\nkeys = []\n":        "keys is empty",
		"[keys.a]\nuser = \"u\"\nhome = \"/home/u\"\n":                   "keys is empty",
		keysUnit(deskKey, deskKey[:len(deskKey)-4]):                      "line 2 of keys holds a key whose data does not read as its type",
		keysUnit("no-pty " + deskKey):                                    "line 1 of keys holds no public key alone",
		"[keys.a]\nuser = \"a b\"\nhome = \"/home/u\"\nkeys = [\"x\"]\n": "user",
		"[keys.a]\nuser = \"u\"\nhome = \"/\"\nkeys = [\"x\"]\n":         `home "/" is not a clean absolute path`,
	} {
		_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("load of\n%s= %v, want %q", spec, err, want)
		}
	}
}

// A guard behind the unit passes on the file that the unit wrote, where root held no key at all.
func TestGuardPassesAfterTheKeysAreWritten(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	units := loadOne(t, e, keysUnit(deskKey)+loginGuard+"after = \"keys/a\"\n", nil)
	if got := Names(units); !slices.Equal(got, []string{"keys/a", "guard/a"}) {
		t.Fatalf("units = %q, want the keys, then their guard", got)
	}
	reports, err := step.Read(t.Context(), Steps(units))
	if err != nil || len(reports) != 2 || reports[1].After != "keys/a" {
		t.Errorf("read = %+v, %v; want the guard behind the keys", reports, err)
	}
	if err := run(t, e, units); err != nil {
		t.Errorf("run = %v, want the guard to pass on the new file", err)
	}
}
