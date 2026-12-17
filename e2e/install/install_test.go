package install

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// TestInstall runs install.sh as root, with stubs of ws in place of the releases. A case moves
// /usr/local/bin aside or changes its owner, and reset puts it back. A fake uname on a case's PATH
// stands for another target, as the runner is Linux on x86_64.
//
//nolint:paralleltest // the cases share one machine
func TestInstall(t *testing.T) {
	e2e.Gate(t)
	if err := refuse(os.Getenv); err != nil {
		t.Fatal(err)
	}
	if got := e2e.Run(t.Context(), "uname", "-m").Text(); got != "x86_64" {
		t.Fatalf("the cases take x86_64 as the machine's own target, and this is %s", got)
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	in := installer{root: root, tmp: t.TempDir()}
	if err := in.releases(); err != nil {
		t.Fatal(err)
	}
	e2e.Cleanup(t, cleanupBound, func(ctx context.Context) {
		if err := in.reset(ctx); err != nil {
			t.Error(err)
		}
	})
	in.url = serve(t, in.tmp)
	// The image of a runner lets others write /usr/local and its bin, as GitHub's ubuntu image
	// does, and a server's are root's alone.
	if err := run(t.Context(), asRoot("chmod", "go-w", "/usr/local", bin)...); err != nil {
		t.Fatal(err)
	}
	if err := in.reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	e2e.Must(t, "A user is refused, and nothing is installed", in.user)
	e2e.Must(t, "The latest release installs ws for each target", in.targets)
	e2e.Must(t, "A system that has no build is refused, and nothing is installed", in.noBuild)
	e2e.Must(t, "A wrong SHA-256 and a missing file are refused, and nothing is left", in.wrongSum)
	e2e.Must(t, "A ws that prints another version than the release is refused, and nothing is left", in.otherVersion)
	e2e.Must(t, "A newer latest, and WS_VERSION, install their own release", in.newer)
	e2e.Must(t, "A pre-release installs where WS_VERSION names it alone", in.preRelease)
	e2e.Must(t, "A version that is no version is refused", in.noVersion)
	e2e.Must(t, "/usr/local/bin is made where it is missing, root's and 755", in.missingBin)
	e2e.Must(t, "A /usr/local/bin that another user owns, or others may write, is refused, and keeps its owner", in.othersBin)
}

func (in installer) user(ctx context.Context) error {
	r := e2e.Run(ctx, "env", "WS_RELEASES_URL="+in.url, "sh", in.root+"/install.sh")
	if err := refused(r, "install.sh went through as a user"); err != nil {
		return err
	}
	return nothingInstalled()
}

func (in installer) targets(ctx context.Context) error {
	if err := in.install(ctx).Exits(0); err != nil {
		return err
	}
	if err := installed(ctx, "v0.2.0 linux-amd64"); err != nil {
		return err
	}
	for _, target := range []struct{ want, os, arch, next string }{
		{"linux-arm64", "Linux", "aarch64", "ws ubuntu guest setup on a guest, or ws ubuntu host setup on a host"},
		{"darwin-arm64", "Darwin", "arm64", "ws macos setup"},
	} {
		if err := in.reset(ctx); err != nil {
			return err
		}
		r, err := in.installOn(ctx, target.os, target.arch)
		if err != nil {
			return err
		}
		if err := r.Exits(0); err != nil {
			return err
		}
		if err := installed(ctx, "v0.2.0 "+target.want); err != nil {
			return err
		}
		out := r.Text()
		if err := e2e.Equal(out[strings.LastIndex(out, "\n")+1:], "install.sh: next, run: "+target.next); err != nil {
			return fmt.Errorf("the last line for %s is not the next command: %w", target.want, err)
		}
	}
	return nil
}

func (in installer) noBuild(ctx context.Context) error {
	if err := in.reset(ctx); err != nil {
		return err
	}
	for _, target := range [][2]string{{"Linux", "armv7l"}, {"Darwin", "x86_64"}, {"FreeBSD", "amd64"}} {
		r, err := in.installOn(ctx, target[0], target[1])
		if err != nil {
			return err
		}
		if err := refused(r, "install.sh went through on "+target[0]+" "+target[1]); err != nil {
			return err
		}
		if err := nothingInstalled(); err != nil {
			return err
		}
	}
	return nil
}

func (in installer) wrongSum(ctx context.Context) error {
	for _, version := range []string{"0.5.0", "0.6.0"} {
		if err := refused(in.install(ctx, "WS_VERSION="+version), "install.sh went through with the release "+version); err != nil {
			return err
		}
		if err := nothingInstalled(); err != nil {
			return err
		}
	}
	// A refusal keeps the ws that stands, and leaves no download.
	if err := in.install(ctx).Exits(0); err != nil {
		return err
	}
	for _, version := range []string{"0.5.0", "0.6.0"} {
		if err := refused(in.install(ctx, "WS_VERSION="+version), "install.sh went through with the release "+version+" over a ws"); err != nil {
			return err
		}
		if err := installed(ctx, "v0.2.0 linux-amd64"); err != nil {
			return err
		}
		if err := nothingLeft(); err != nil {
			return err
		}
	}
	return nil
}

func (in installer) otherVersion(ctx context.Context) error {
	if err := in.reset(ctx); err != nil {
		return err
	}
	r := in.install(ctx, "WS_VERSION=0.7.0")
	if err := refused(r, "install.sh went through with a ws that prints another version"); err != nil {
		return err
	}
	if err := says(r, `is version "v0.0.1", not v0.7.0`, "install.sh refused the version, but not by its message"); err != nil {
		return err
	}
	return nothingInstalled()
}

func (in installer) newer(ctx context.Context) error {
	if err := in.latest("v0.3.0"); err != nil {
		return err
	}
	if err := in.install(ctx).Exits(0); err != nil {
		return err
	}
	if err := installed(ctx, "v0.3.0 linux-amd64"); err != nil {
		return err
	}
	if err := in.install(ctx, "WS_VERSION=0.2.0").Exits(0); err != nil {
		return err
	}
	return installed(ctx, "v0.2.0 linux-amd64")
}

func (in installer) preRelease(ctx context.Context) error {
	if err := in.install(ctx, "WS_VERSION=v0.4.0-rc.1").Exits(0); err != nil {
		return err
	}
	if err := installed(ctx, "v0.4.0-rc.1 linux-amd64"); err != nil {
		return err
	}
	// GitHub never redirects releases/latest to a pre-release: install.sh refuses one that it
	// finds there.
	if err := in.reset(ctx); err != nil {
		return err
	}
	if err := in.latest("v0.4.0-rc.1"); err != nil {
		return err
	}
	r := in.install(ctx)
	if err := refused(r, "install.sh took a pre-release as the latest release"); err != nil {
		return err
	}
	if err := says(r, `GitHub redirects to`, "install.sh refused a pre-release as the latest, but not by its message"); err != nil {
		return err
	}
	if err := nothingInstalled(); err != nil {
		return err
	}
	return in.latest("v0.3.0")
}

func (in installer) noVersion(ctx context.Context) error {
	for _, version := range []string{"0.2", "0.4.0-rc.0", "0.4.0-rc.01", "0.4.0-beta.1"} {
		if err := refused(in.install(ctx, "WS_VERSION="+version), "install.sh went through with WS_VERSION="+version); err != nil {
			return err
		}
		if err := nothingInstalled(); err != nil {
			return err
		}
	}
	return nil
}

func (in installer) missingBin(ctx context.Context) error {
	if err := run(ctx, asRoot("mv", bin, aside)...); err != nil {
		return err
	}
	if err := in.install(ctx).Exits(0); err != nil {
		return err
	}
	if err := installed(ctx, "v0.3.0 linux-amd64"); err != nil {
		return err
	}
	r := e2e.Run(ctx, asRoot("stat", "-c", "%u:%g %a", bin)...)
	if err := e2e.Equal(r.Text(), "0:0 755"); err != nil {
		return fmt.Errorf("/usr/local/bin was not made 0:0 and 755: %w", err)
	}
	return in.reset(ctx)
}

func (in installer) othersBin(ctx context.Context) error {
	for _, change := range [][]string{{"chown", "nobody"}, {"chmod", "o+w"}, {"chmod", "g+w"}} {
		named := strings.Join(change, " ")
		if err := run(ctx, asRoot(append(change, bin)...)...); err != nil {
			return err
		}
		before := e2e.Run(ctx, asRoot("stat", "-c", "%U %a", bin)...)
		if err := before.Exits(0); err != nil {
			return err
		}
		r := in.install(ctx)
		if err := refused(r, "install.sh went through with /usr/local/bin after "+named); err != nil {
			return err
		}
		if err := says(r, `is not root.s alone`, "install.sh refused /usr/local/bin after "+named+", but not by its message"); err != nil {
			return err
		}
		after := e2e.Run(ctx, asRoot("stat", "-c", "%U %a", bin)...)
		if err := e2e.Equal(after.Text(), before.Text()); err != nil {
			return fmt.Errorf("install.sh changed /usr/local/bin after %s: %w", named, err)
		}
		if err := in.reset(ctx); err != nil {
			return err
		}
	}
	if err := run(ctx, asRoot("chmod", "o+w", "/usr/local")...); err != nil {
		return err
	}
	r := in.install(ctx)
	if err := refused(r, "install.sh went through with a /usr/local that others may write"); err != nil {
		return err
	}
	if err := says(r, `is not root.s alone`, "install.sh refused /usr/local, but not by its message"); err != nil {
		return err
	}
	return nothingInstalled()
}
