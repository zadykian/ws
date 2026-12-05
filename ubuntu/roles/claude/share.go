package claude

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/handles"
)

// What the guest's tree shares, below ~/.claude and below the volume's directory.
const (
	projectsDir = "projects"
	loginFile   = ".credentials.json"
)

// Shared links claude's transcripts, memory and login into the volume that the guest and each fork
// of its tree mount, so that they are the tree's. Settings and plugins stay each copy's own. It
// reads no file's content: the login may be a secret.
type Shared struct {
	M       effect.Machine
	Account account.Account
}

// Plan makes the volume's projects directory, then links each of the two paths. It fails where
// the volume is not mounted: the host's run adds it.
func (s Shared) Plan(ctx context.Context) ([]resource.Change, error) {
	info, err := s.M.Stat(handles.ClaudeDir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode.IsDir() {
		return nil, fmt.Errorf("%s is no directory: the host's run of the guests adds the volume that is mounted there", handles.ClaudeDir)
	}
	if err != nil {
		return nil, err
	}
	made, err := file.Dir{M: s.M, Path: handles.ClaudeDir + "/" + projectsDir, Mode: 0o700, UID: s.Account.UID, GID: s.Account.GID, CreateOnly: true}.Plan(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := s.projects(ctx)
	if err != nil {
		return nil, err
	}
	login, err := s.login(ctx)
	if err != nil {
		return nil, err
	}
	return append(append(made, projects...), login...), nil
}

// projects links ~/.claude/projects to the volume's. An empty directory gives way to the link,
// and one that holds files stays, as claude's sweep and its resume would lose them.
func (s Shared) projects(ctx context.Context) ([]resource.Change, error) {
	path, target := s.Account.Home+"/.claude/"+projectsDir, handles.ClaudeDir+"/"+projectsDir
	link := file.Link{M: s.M, Path: path, Target: target}
	info, err := s.M.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && info.Link != "":
		return link.Plan(ctx)
	case err != nil:
		return nil, err
	case !info.Mode.IsDir():
		return nil, fmt.Errorf("%s is a file: it must be a link to %s, or a directory with none of claude's transcripts", path, target)
	}
	names, err := s.M.ReadDir(path)
	if err != nil {
		return nil, err
	}
	if len(names) > 0 {
		return nil, fmt.Errorf("%s holds files: move them to %s and remove the directory, or remove it, then run again", path, target)
	}
	return []resource.Change{replaceDir{link}}, nil
}

// login links ~/.claude/.credentials.json to the volume's. A login that stands there as a file,
// from before the link or from a refresh that replaced it, moves onto the volume where it holds
// none. Where it holds one, which of the two is right is the maintainer's to say.
func (s Shared) login(ctx context.Context) ([]resource.Change, error) {
	path, target := s.Account.Home+"/.claude/"+loginFile, handles.ClaudeDir+"/"+loginFile
	link := file.Link{M: s.M, Path: path, Target: target}
	info, err := s.M.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && info.Link != "":
		return link.Plan(ctx)
	case err != nil:
		return nil, err
	case !info.Mode.IsRegular():
		return nil, fmt.Errorf("%s is no file and no link: remove it, then run again", path)
	}
	switch _, err := s.M.Stat(target); {
	case err == nil:
		return nil, fmt.Errorf("%s holds a login and so does %s: remove the one that is stale, then run again", path, target)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return []resource.Change{moveLogin{link}}, nil
}

// replaceDir removes an empty directory and puts the link where it stood. rmdir refuses a directory
// that claude filled between the plan and the apply.
type replaceDir struct{ link file.Link }

func (c replaceDir) String() string {
	return fmt.Sprintf("link %s to %s, in place of its empty directory", c.link.Path, c.link.Target)
}

func (replaceDir) Kind() step.ChangeKind { return step.Write }

func (c replaceDir) Apply(ctx context.Context) error {
	if _, err := c.link.M.Run(ctx, "rmdir", "--", c.link.Path); err != nil {
		return err
	}
	return c.link.M.Symlink(c.link.Target, c.link.Path)
}

// moveLogin moves the login file onto the volume, then links it there. mv leaves a file that the
// volume gained since the plan, and the link then waits for the next run.
type moveLogin struct{ link file.Link }

func (c moveLogin) String() string {
	return fmt.Sprintf("move %s to %s, and link it there", c.link.Path, c.link.Target)
}

func (moveLogin) Kind() step.ChangeKind { return step.Write }

func (c moveLogin) Apply(ctx context.Context) error {
	if _, err := c.link.M.Run(ctx, "mv", "--no-clobber", "--", c.link.Path, c.link.Target); err != nil {
		return err
	}
	if _, err := c.link.M.Stat(c.link.Path); err == nil {
		return fmt.Errorf("%s stays, as %s holds a login now: remove the one that is stale, then run again", c.link.Path, c.link.Target)
	}
	return c.link.M.Symlink(c.link.Target, c.link.Path)
}
