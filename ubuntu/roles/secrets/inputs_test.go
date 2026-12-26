package secrets_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

// sealedValue stands for a value in the files, which no error may hold.
const sealedValue = "c2VhbGVk"

// sharedText is a fnox.toml in the form that the Mac writes, with the inputs WS_A and WS_B.
const sharedText = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "age1yubikey1qnano"
fleet = "age1fleet"

[secrets]
WS_B= { provider = "age", value="` + sealedValue + `" }
WS_A= { provider = "age", value="" }
`

// profileText is the profile of ws-a, with a value of its own provider's and a reference.
const profileText = `[providers.host]
type = "age"

[providers.host.recipients]
ws-a = "age1host"

[secrets]
WS_A= { provider = "host", value="` + sealedValue + `" }
WS_C= { default = "${WS_A}${WS_B}" }
`

var declaredInputs = []string{"WS_C", "WS_B", "WS_A", "WS_D"}

// readInputs reads the files, by name, as the clone's for ws-a.
func readInputs(files map[string]string) (secrets.Inputs, error) {
	m := effecttest.NewMachine()
	for name, text := range files {
		m.Files["/clone/"+name] = []byte(text)
	}
	return secrets.ReadInputs(m, "/clone", "ws-a", declaredInputs)
}

func TestReadInputsGivesTheDeclaredNamesOfTheFiles(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                    string
		files                   map[string]string
		shared, all, undeclared []string
	}{
		{"no profile", map[string]string{"fnox.toml": sharedText}, []string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B"}, nil},
		{"a profile", map[string]string{"fnox.toml": sharedText, "fnox.ws-a.toml": profileText},
			[]string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B", "WS_C"}, nil},
		{"a profile's value of the shared provider", map[string]string{"fnox.toml": sharedText,
			"fnox.ws-a.toml": "[secrets]\nWS_D = { provider = \"age\", value = \"\" }\n"},
			[]string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B", "WS_D"}, nil},
		{"undeclared names", map[string]string{
			"fnox.toml":      sharedText + "PATH = { provider = \"age\", value = \"" + sealedValue + "\" }\n",
			"fnox.ws-a.toml": profileText + "BASH_ENV = { default = \"${PATH}\" }\n"},
			[]string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B", "WS_C"}, []string{`fnox.toml: "PATH"`, `fnox.ws-a.toml: "BASH_ENV"`}},
		{"undeclared names that refer to nothing", map[string]string{
			"fnox.toml": sharedText + "X = { default = \"${X}\" }\nY = { default = \"${Z}\" }\n"},
			[]string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B"}, []string{`fnox.toml: "X"`, `fnox.toml: "Y"`}},
		{"a reference to a reference", map[string]string{
			"fnox.toml":      sharedText + "WS_D = { default = \"${WS_A}${WS_B}\" }\n",
			"fnox.ws-a.toml": "[secrets]\nWS_A = { default = \"${WS_B}\" }\nWS_C = { default = \"${WS_D}${WS_A}\" }\n"},
			[]string{"WS_A", "WS_B", "WS_D"}, []string{"WS_A", "WS_B", "WS_C", "WS_D"}, nil},
		{"another host's profile", map[string]string{"fnox.toml": sharedText, "fnox.ws-b.toml": "[leases.x]\n"},
			[]string{"WS_A", "WS_B"}, []string{"WS_A", "WS_B"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := readInputs(c.files)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Shared, c.shared) || !slices.Equal(got.All, c.all) || !slices.Equal(got.Undeclared, c.undeclared) {
				t.Errorf("the inputs are %+v, want shared %q, all %q, undeclared %q", got, c.shared, c.all, c.undeclared)
			}
		})
	}
}

// fnox runs a command that a file configures, so each key outside a value's shape is refused, in
// either file.
func TestReadInputsRefusesEachOtherShape(t *testing.T) {
	t.Parallel()
	const sealed = `provider = "age", value = "` + sealedValue + `"`
	for _, c := range []struct{ name, text, want string }{
		{"a lease", "[leases.x]\ntype = \"command\"\ncreate_command = \"" + sealedValue + "\"\n", `the key "leases" is none that a host takes`},
		{"an import", "import = [\"" + sealedValue + ".toml\"]\n", `the key "import" is none`},
		{"profiles", "[profiles.ws-a.secrets]\nWS_A = { " + sealed + " }\n", `the key "profiles" is none`},
		{"a key of another case", "Root = true\n", `the key "Root" is none`},
		{"a root that is no boolean", "root = \"" + sealedValue + "\"\n", `the key "root" is no boolean`},
		{"an if_missing that is no string", "if_missing = 1\n", `the key "if_missing" is not error, warn or ignore`},
		{"an if_missing that fnox lacks", "if_missing = \"" + sealedValue + "\"\n", `the key "if_missing" is not error, warn or ignore`},
		{"providers that are no table", "providers = \"" + sealedValue + "\"\n", `the key "providers" is no table`},
		{"a provider that is no table", "providers.x = \"" + sealedValue + "\"\n", `the key "providers.x" is no table`},
		{"a provider of another type", "[providers.x]\ntype = \"vault\"\n", `the key "providers.x.type" is not age`},
		{"a provider of no type", "[providers.x.recipients]\nnano = \"age1nano\"\n", `the key "providers.x.type" is not age`},
		{"a provider of no recipients", "[providers.x]\ntype = \"age\"\n", `the key "providers.x" holds no recipients`},
		{"a provider's key file", "[providers.x]\ntype = \"age\"\nkey_file = \"" + sealedValue + "\"\n", `the key "providers.x.key_file" is none that a provider takes`},
		{"a list of recipients", "[providers.x]\ntype = \"age\"\nrecipients = [\"" + sealedValue + "\"]\n", `the key "providers.x.recipients" is no table`},
		{"a recipient of a provider's", "[providers.x]\ntype = \"age\"\nrecipients.a = { provider = \"y\" }\n", `the key "providers.x.recipients.a" is no string`},
		{"a secret that is no table", "secrets.WS_A = \"" + sealedValue + "\"\n", `the key "secrets.WS_A" is no table`},
		{"a secret's other key", "secrets.WS_A = { " + sealed + ", as_file = true }\n", `the key "secrets.WS_A.as_file" is none that a secret takes`},
		{"an undeclared secret's other key", "secrets.X = { " + sealed + ", json_path = \"a\" }\n", `the key "secrets.X.json_path" is none`},
		{"a value that is no string", "secrets.WS_A = { provider = \"age\", value = 1 }\n", `the key "secrets.WS_A.value" is no string`},
		{"a value with no provider", "secrets.WS_A = { value = \"" + sealedValue + "\" }\n", `the key "secrets.WS_A" holds no provider`},
		{"a provider with no value", "secrets.WS_A = { provider = \"age\" }\n", `the key "secrets.WS_A" holds no provider with its value`},
		{"an empty provider", "[secrets]\nWS_A = { provider = \"\", value = \"x\" }\n",
			`the key "secrets.WS_A.provider" names no provider`},
		{"a provider that no file has", "secrets.WS_A = { provider = \"x\", value = \"\" }\n", `the key "secrets.WS_A.provider" names no provider`},
		{"a default beside a value", "secrets.WS_A = { " + sealed + ", default = \"${WS_B}\" }\n", `the key "secrets.WS_A.default" stands beside`},
		{"a default with text", "secrets.WS_A = { default = \"${WS_B}" + sealedValue + "\" }\n", `the key "secrets.WS_A.default" holds more than`},
		{"an empty default", "secrets.WS_A = { default = \"\" }\n", `the key "secrets.WS_A.default" holds more than`},
		{"a default with a template", "secrets.WS_A = { default = \"{{ fnox.profile }}\" }\n", `the key "secrets.WS_A.default" holds more than`},
		{"a reference to an undeclared name", "[secrets]\nX = { " + sealed + " }\nWS_A = { default = \"${WS_B}${X}\" }\nWS_B = { " + sealed + " }\n",
			`the key "secrets.WS_A.default" refers to a secret that is no input`},
		{"a reference to an input that no file holds", "secrets.WS_C = { default = \"${WS_D}\" }\n",
			`the key "secrets.WS_C.default" refers to an input that neither`},
		{"a reference to itself", "secrets.WS_C = { default = \"${WS_C}\" }\n", `the key "secrets.WS_C.default" refers back`},
		{"a loop of references behind another", "[secrets]\nWS_A = { default = \"${WS_C}\" }\nWS_C = { default = \"${WS_D}\" }\nWS_D = { default = \"${WS_C}\" }\n",
			`the key "secrets.WS_C.default" refers back`},
		{"a control character in a key", "\"a\\u001b[2J\" = 1\n", `the key "a\x1b[2J" is none`},
		{"no TOML", "secrets = " + sealedValue + "\n", "line 1, column 11 does not parse as TOML"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for file, files := range map[string]map[string]string{
				"fnox.toml":      {"fnox.toml": c.text},
				"fnox.ws-a.toml": {"fnox.toml": sharedText, "fnox.ws-a.toml": c.text},
			} {
				if file == "fnox.toml" && !strings.HasPrefix(c.text, "root") {
					files[file] = "root = true\n" + c.text
				}
				want := c.want
				if file == "fnox.toml" {
					want = strings.Replace(want, "line 1,", "line 2,", 1)
				}
				_, err := readInputs(files)
				if err == nil || !strings.HasPrefix(err.Error(), file+": "+want) || strings.Contains(err.Error(), sealedValue) {
					t.Errorf("%s with %q = %v; want %s and no value", file, c.text, err, want)
				}
			}
		})
	}
}

// The run opens fnox.toml without the profile first, and then the two as one.
func TestReadInputsRefusesAReferenceAcrossTheFiles(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, shared, profile, want string }{
		{"a shared reference to a profile's input", "WS_C = { default = \"${WS_D}\" }\n", "WS_D = { default = \"${WS_A}\" }\n",
			`fnox.toml: the key "secrets.WS_C.default" refers to an input that neither`},
		{"a loop that the profile closes", "WS_C = { default = \"${WS_A}\" }\n", "WS_A = { default = \"${WS_C}\" }\n",
			`fnox.ws-a.toml: the key "secrets.WS_A.default" refers back`},
	} {
		files := map[string]string{"fnox.toml": sharedText + c.shared, "fnox.ws-a.toml": "[secrets]\n" + c.profile}
		if _, err := readInputs(files); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s = %v, want %s", c.name, err, c.want)
		}
	}
}

// fnox loads each of these beside fnox.toml, or the files above the clone, and the last overrides.
func TestReadInputsRefusesEachOtherFileOfFnox(t *testing.T) {
	t.Parallel()
	for _, name := range []string{".fnox.toml", ".config/fnox.toml", ".fnox.ws-a.toml", ".config/fnox.ws-a.toml",
		"fnox.local.toml", ".fnox.local.toml", ".config/fnox.local.toml"} {
		if _, err := readInputs(map[string]string{"fnox.toml": sharedText, name: ""}); err == nil || !strings.HasPrefix(err.Error(), name+": ") {
			t.Errorf("a clone with %s = %v, want a refusal that names it", name, err)
		}
	}
	for _, c := range []struct{ name, text, want string }{
		{"no root", strings.Replace(sharedText, "root = true\n", "", 1), `fnox.toml: the key "root" is not true`},
		{"root false", strings.Replace(sharedText, "root = true", "root = false", 1), `fnox.toml: the key "root" is not true`},
		{"no input", "root = true\nsecrets.X = { default = \"${Y}\" }\n", "fnox.toml holds no input of ws's"},
	} {
		if _, err := readInputs(map[string]string{"fnox.toml": c.text, "fnox.ws-a.toml": profileText}); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s = %v, want %s", c.name, err, c.want)
		}
	}
}

func TestReadInputsRefusesAFileThatIsNotRegular(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"fnox.toml", "fnox.ws-a.toml"} {
		m := effecttest.NewMachine()
		m.Files["/clone/fnox.toml"] = []byte(sharedText)
		delete(m.Files, "/clone/"+name)
		m.Files["/other"], m.Links["/clone/"+name] = []byte(sharedText), "/other"
		if _, err := secrets.ReadInputs(m, "/clone", "ws-a", declaredInputs); err == nil || err.Error() != name+" is no regular file" {
			t.Errorf("a link at %s = %v, want a refusal", name, err)
		}
		delete(m.Links, "/clone/"+name)
		m.Dirs["/clone/"+name] = 0o755
		if _, err := secrets.ReadInputs(m, "/clone", "ws-a", declaredInputs); err == nil || err.Error() != name+" is no regular file" {
			t.Errorf("a directory at %s = %v, want a refusal", name, err)
		}
	}
}
