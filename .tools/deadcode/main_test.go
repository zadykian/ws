package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// module is a program of two systems, with a test and a package that serves it. live, onDarwin and
// Used are reached, by the program, by one system's part of it and by the test, and fixture by one
// system's test.
var module = map[string]string{
	"go.mod": "module github.com/zadykian/ws\n\ngo 1.27\n",
	"main.go": `package main

func main() { live(); system() }

func live() {}

func onDarwin() {}

func testAlone() {}
`,
	"system_linux.go": `package main

func system() {}

func linuxSpare() {}
`,
	"system_darwin.go": `package main

func system() { onDarwin() }
`,
	"main_test.go": `package main

import (
	"testing"

	"github.com/zadykian/ws/fixtest"
)

func TestAlone(*testing.T) { testAlone(); fixtest.Used() }
`,
	"fixtest/fixtest.go": `package fixtest

func Used() {}

func Spare() {}
`,
	"fixtest/fixture_test.go": `package fixtest

func fixture() {}
`,
	"fixtest/fixture_linux_test.go": `package fixtest

import "testing"

func TestFixture(*testing.T) { fixture() }
`,
}

func TestRunReportsWhatNoProgramReaches(t *testing.T) {
	// go tool finds deadcode by ws's own go.mod, so this comes before the change of directory.
	tool, err := toolPath(os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for name, body := range module {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr strings.Builder
	code := report(tool, []string{"./..."}, &stdout, &stderr)
	want := `fixtest/fixtest.go:5:6: no program reaches Spare
main.go:9:6: no program reaches testAlone
system_linux.go:5:6: no program reaches linuxSpare
`
	if code != 1 || stdout.String() != want || stderr.String() != "" {
		t.Errorf("got %d, %q, %q, want 1, %q and no error", code, stdout.String(), stderr.String(), want)
	}

	for _, broken := range []string{"main_test.go", "main.go"} {
		if err := os.WriteFile(broken, []byte(module[broken]+"\nfunc broken() { missing() }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		if code := report(tool, []string{"./..."}, &stdout, &stderr); code != 2 || stdout.String() != "" {
			t.Errorf("%s does not compile: got %d, %q, want 2 and no line", broken, code, stdout.String())
		}
		if err := os.WriteFile(broken, []byte(module[broken]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
