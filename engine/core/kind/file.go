package kind

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
)

// filePart is a file's own fields: a file unit's, and those of a part of a service unit.
type filePart struct {
	// Path is the file's clean absolute path. A missing parent of a file of root's is made, root's
	// at 0755; an account's file makes its parents the account's.
	Path string `toml:"path"`
	// Mode is the file's permission bits, 0o644 where unset. On macOS a file of root's is readable
	// by all, as the Mac's units read root's paths as the user, so that a run asks no password.
	Mode uint32 `toml:"mode"`
	// Owner owns the file, root where unset. Another owner's file lies below the home that the
	// system gives that account, and a link on the way is refused. So is one below root's home.
	Owner string `toml:"owner"`
	// Group gives a file of root's this group of /etc/group, as a service that reads the file runs
	// in it. The unit reads the group as it plans, so that a package that mise installs may bring
	// it. A missing group fails the plan.
	Group string `toml:"group"`
	// Template names the file's template in the role's directory, filled as the unit plans.
	Template string `toml:"template"`
	// Source names a file in the role's directory, copied unchanged. A file takes a template or a
	// source.
	Source string `toml:"source"`
	// Check is a command that refuses a bad file, {} standing for the new file's path. The new file
	// is written beside the live one and moves over it once the check passes, so a refusal leaves
	// the live file, and a service its restart owed.
	Check []string `toml:"check"`
	// Secret keeps the content out of the diff, and a refused check's output out of its error, as
	// either may quote the content.
	Secret bool `toml:"secret"`
	// Absent removes the file. It takes a path, an owner and require_mark alone. With line, it takes
	// ws's line out of the owner's file, and keeps the file.
	Absent bool `toml:"absent"`
	// Line keeps one line of ws's in the owner's file below a home, root's too, and the file keeps
	// its other text. The old file is kept as PATH.TIME~ first, and a missing one is made with the
	// line alone. It takes owner, mode, line_at, check, has, absent, after and when alone, and no
	// service.
	Line string `toml:"line"`
	// Has is a command that says by its exit, 0 or 1, whether the file's text on its standard
	// input holds Line. Without it, a line of the file equal to Line, spaces aside, holds it, and a
	// Line of more than one line needs it. Any other exit fails the plan.
	Has []string `toml:"has"`
	// RequireMark refuses to replace or remove a file there whose first line lacks ws's mark, so
	// that a file by hand is never lost. A dry run's plan refuses it too. The error names the path
	// alone, as the file may hold a secret.
	RequireMark bool `toml:"require_mark"`
	// Backup keeps the old file beside the new one, as PATH.PID.TIME~, where the content changes.
	Backup bool `toml:"backup"`
	// AbsentWhenEmpty removes the file where its template gives white space alone. It goes with
	// template.
	AbsentWhenEmpty bool `toml:"absent_when_empty"`
	// Link makes the path a link of root's to this target, in place of a file. A link to another
	// target is pointed again, and a file there replaced, but a directory there fails the run. It
	// takes after and when alone, and no service.
	Link string `toml:"link"`
	fileByHand
}

// check refuses a file's fields that no plan could take. dir holds its template or source.
func (f filePart) check(dir fs.FS) error {
	if err := f.checkGuards(); err != nil {
		return err
	}
	switch {
	case !path.IsAbs(f.Path) || path.Clean(f.Path) != f.Path:
		return fmt.Errorf("path %q is not a clean absolute path", f.Path)
	case f.Mode > 0o777:
		return fmt.Errorf("mode %o is not a file's permission bits", f.Mode)
	case f.Link != "":
		return f.checkLink()
	case f.Line != "" || len(f.Has) > 0:
		return f.checkLine()
	case f.Absent && (f.Template != "" || f.Source != "" || len(f.Check) > 0 || f.Secret || f.Mode != 0 || f.Group != "" || f.AbsentWhenEmpty):
		return errors.New("an absent file takes a path, an owner and require_mark alone")
	case f.Absent:
		return nil
	case f.AbsentWhenEmpty && f.Template == "":
		return errors.New("absent_when_empty goes with template")
	case (f.Template == "") == (f.Source == ""):
		return errors.New("a file takes a template or a source")
	case f.Template != "":
		if err := checkTemplateName(f.Template); err != nil {
			return err
		}
	}
	_, err := fs.Stat(dir, f.Template+f.Source)
	return err
}

// checkService refuses the fields that a file a service watches cannot take. A line's file is its
// owner's, and a link has no content to change.
func (f filePart) checkService() error {
	switch {
	case f.Line != "":
		return errors.New("a line takes no service")
	case f.Link != "":
		return errors.New("a link takes no service")
	}
	return nil
}

func (f filePart) content(ctx context.Context, e Env, dir fs.FS) ([]byte, error) {
	if f.Template == "" {
		return fs.ReadFile(dir, f.Source)
	}
	return render(ctx, e, dir, f.Template)
}

// built is a file's resources: the file itself, which a service watches, the whole list in order,
// and its owner.
type built struct {
	file  resource.Resource
	all   []resource.Resource
	owner account.Account
	// gone is a file that the part removes.
	gone bool
}

// resources makes the file's resources as its unit plans, in the order they apply. A file in
// /etc/systemd/system adds systemd's reload of its units.
func (f filePart) resources(ctx context.Context, e Env, dir fs.FS) (built, error) {
	if f.Link != "" {
		return f.linked(e), nil
	}
	owner, err := ownerOf(ctx, e, f.Owner)
	if err != nil {
		return built{}, err
	}
	// A line, and a file of root's below root's home, are reached through the home, so that a link
	// on the way is refused there too.
	if owner.Home == "" && (f.Line != "" || f.Owner == "root") {
		var home string
		if home, err = e.System.home(ctx, e.M, "root"); err != nil {
			return built{}, err
		}
		if f.Line != "" || strings.HasPrefix(f.Path, home+"/") {
			owner.Home = home
		}
	}
	rel, below := strings.CutPrefix(f.Path, owner.Home+"/")
	if owner.Home != "" && !below {
		return built{}, fmt.Errorf("%s is not below %s, the home of its owner %s", f.Path, owner.Home, owner.Name)
	}
	content, gone := []byte(nil), f.Absent && f.Line == ""
	if f.Line == "" && !f.Absent {
		content, err = f.content(ctx, e, dir)
		if err != nil {
			return built{}, err
		}
		gone = f.AbsentWhenEmpty && len(bytes.TrimSpace(content)) == 0
	}
	b := built{gone: gone}
	switch {
	case f.Line != "":
		b.file = f.lines(e, owner, rel)
	case gone && owner.Home != "":
		b.file = owner.Absent(e.M, rel)
	case gone:
		b.file = file.Absent{M: e.M, Path: f.Path}
	default:
		b.file, err = f.written(e, owner, rel, content)
		if err != nil {
			return built{}, err
		}
	}
	if owner.Home == "" && !gone {
		b.all = parents(e.M, f.Path)
	}
	b.file = f.guarded(e, owner, b.file)
	b.all = append(b.all, b.file)
	if strings.HasPrefix(f.Path, "/etc/systemd/system/") {
		b.all = append(b.all, systemd.DaemonReload{U: e.U, Watch: []resource.Resource{b.file}})
	}
	b.owner = owner
	return b, nil
}

// written is the file with its content, behind its check where it has one.
func (f filePart) written(e Env, owner account.Account, rel string, content []byte) (resource.Resource, error) {
	mode := fs.FileMode(f.Mode)
	if mode == 0 {
		mode = 0o644
	}
	w := file.File{M: e.M, Path: f.Path, Content: content, Mode: mode}
	if owner.Home != "" {
		w = owner.File(e.M, rel, content, mode)
	}
	gid, named, err := f.gid(e.M)
	if err != nil {
		return nil, err
	}
	if named {
		w.GID = gid
	}
	w.Secret = f.Secret
	w.Backup = f.Backup
	if check := f.checker(); check != nil {
		return file.Validated{File: w, Check: check}, nil
	}
	return w, nil
}

// checker returns the check's command for a new file at a path, or nil where the file has no check.
func (f filePart) checker() func(p string) (string, []string) {
	if len(f.Check) == 0 {
		return nil
	}
	return func(p string) (string, []string) {
		args := slices.Clone(f.Check[1:])
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "{}", p)
		}
		return f.Check[0], args
	}
}

// fileSpec is a unit of the kind file: one file, and the service that reads it. A file's restart
// sits in its own unit, as a service unit applied after it would find no change to watch.
type fileSpec struct {
	base
	filePart
	// Service is a systemd unit that restarts where the file changes. The restart is noted as owed
	// before the change, so that a run that fails first leaves it to the next run.
	Service string `toml:"service"`
	// Enabled makes Service start at boot. It goes with service.
	Enabled bool `toml:"enabled"`
	// Reload reloads Service in place of a restart. It goes with service.
	Reload bool `toml:"reload"`
}

func (s fileSpec) parts(e Env, dir fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if err := s.check(dir); err != nil {
		return nil, err
	}
	if err := s.readableOn(e.System); err != nil {
		return nil, err
	}
	switch {
	case s.Service != "":
		if err := effect.CheckUnitName("service", s.Service); err != nil {
			return nil, err
		}
	case s.Enabled || s.Reload:
		return nil, errors.New("enabled and reload go with service")
	}
	if s.Service != "" {
		if err := s.checkService(); err != nil {
			return nil, err
		}
	}
	return func(ctx context.Context) ([]resource.Resource, error) {
		b, err := s.resources(ctx, e, dir)
		if err != nil {
			return nil, err
		}
		watch := []resource.Resource{b.file}
		if s.Service != "" {
			b.all = append(b.all, systemd.Unit{M: e.M, U: e.U, Name: s.Service, Enabled: s.Enabled,
				Run: systemd.Running, Reload: s.Reload, Watch: watch})
		}
		return b.all, nil
	}, nil
}
