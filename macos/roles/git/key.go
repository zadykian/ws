package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/macos/internal/ghcli"
)

// Key is one of seward's keys, Name in home's ~/.ssh, as a key of the kind Kind on the account at
// GitHub. Its title, the Mac's name, Name and an ID of the Mac, is one that servers remove never
// takes for a guest's: that holds an @ and no space.
type Key struct {
	M          effect.Machine
	Kind       ghcli.Kind
	Home, Name string
}

// keysPage is where a person deletes a key by hand.
const keysPage = "https://github.com/settings/keys"

// Plan returns the key's upload where the account lacks it. A key that the account holds under
// any title is in sync, as GitHub takes a key once. Each other key of this kind that holds the
// Mac's title is seward's old one, which the upload replaces, or a delete that failed before. It
// fails where GitHub gives gh no answer.
func (k Key) Plan(ctx context.Context) ([]resource.Change, error) {
	pub := path.Join(k.Home, ".ssh", k.Name+".pub")
	text, err := k.M.ReadFile(pub)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is missing: run ws macos setup, whose ssh units make it", pub)
	} else if err != nil {
		return nil, err
	}
	key := ghcli.FirstTwo(string(text))
	if len(strings.Fields(key)) != 2 {
		return nil, fmt.Errorf("%s holds no public key: run ws macos ssh remove %s, then ws macos setup", pub, k.Name)
	}
	title, err := k.title(ctx)
	if err != nil {
		return nil, err
	}
	held, err := ghcli.Keys(ctx, k.M, k.Kind)
	if err != nil {
		return nil, fmt.Errorf("cannot list the account's %ss by gh: %w: run ws macos setup again once GitHub answers",
			k.Kind.Name, err)
	}
	u := upload{k: k, pub: pub, key: key, title: title, add: true}
	for _, h := range held {
		if h.Key == key {
			u.add = false
		} else if h.Title == title {
			u.old = append(u.old, h)
		}
	}
	if !u.add && len(u.old) == 0 {
		return nil, nil
	}
	return []resource.Change{u}, nil
}

// localName is the form of the Mac's name on the local network, which macOS keeps.
var localName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)

// platformUUID finds the Mac's hardware UUID in ioreg's lines, its first 8 hex digits the match.
var platformUUID = regexp.MustCompile(`"IOPlatformUUID" = "([0-9A-Fa-f]{8})(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}"`)

// title is the key's title on GitHub: the Mac's local name, Name, and an ID of the Mac, split by
// spaces. The ID is the first 8 hex digits of its hardware UUID, as two Macs may share a name.
func (k Key) title(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := k.M.Run(ctx, "scutil", "--get", "LocalHostName")
	if err != nil {
		return "", fmt.Errorf("cannot read the Mac's name by scutil: %w", err)
	}
	name := strings.TrimSpace(string(out))
	if !localName.MatchString(name) {
		return "", fmt.Errorf("the Mac's LocalHostName %q is not a name of letters, digits and dashes: set one in "+
			"System Settings, General, Sharing", name)
	}
	out, err = k.M.Run(ctx, "ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
	if err != nil {
		return "", fmt.Errorf("cannot read the Mac's hardware UUID by ioreg: %w", err)
	}
	id := platformUUID.FindSubmatch(out)
	if id == nil {
		return "", errors.New("ioreg -rd1 -c IOPlatformExpertDevice names no IOPlatformUUID, by which the key's " +
			"title tells this Mac from another of its name")
	}
	return name + " " + k.Name + " " + strings.ToUpper(string(id[1])), nil
}

// upload adds the key where add holds, then deletes old, the other keys of its title. In that order
// a failure leaves the account a key to log in or verify by, and the next run deletes the rest.
type upload struct {
	k               Key
	pub, key, title string
	add             bool
	old             []ghcli.Key
}

func (u upload) String() string {
	switch {
	case !u.add:
		return fmt.Sprintf("would delete the old %s %s on GitHub, which %s replaced", u.k.Kind.Name, u.title, u.pub)
	case len(u.old) > 0:
		return fmt.Sprintf("would replace the %s %s on GitHub with %s", u.k.Kind.Name, u.title, u.pub)
	}
	return fmt.Sprintf("would add %s to GitHub as the %s %s", u.pub, u.k.Kind.Name, u.title)
}

func (u upload) Apply(ctx context.Context) error {
	if u.add {
		if err := ghcli.AddKey(ctx, u.k.M, u.k.Kind, u.title, u.key); err != nil {
			return fmt.Errorf("cannot add %s to GitHub as the %s %s by gh: %w", u.pub, u.k.Kind.Name, u.title, err)
		}
	}
	for _, o := range u.old {
		if err := ghcli.DeleteKey(ctx, u.k.M, u.k.Kind, o.ID); err != nil {
			return fmt.Errorf("cannot delete the old %s %s, id %d, by gh: %w: run ws macos setup again, or "+
				"delete it at %s", u.k.Kind.Name, o.Title, o.ID, err, keysPage)
		}
	}
	return nil
}
