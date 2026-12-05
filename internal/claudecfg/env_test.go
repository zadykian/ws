package claudecfg

import (
	"encoding/json/jsontext"
	"reflect"
	"testing"
)

func TestMergeEnv(t *testing.T) {
	set := map[string]string{"B": "2", "A": "é/1"}
	cases := []struct {
		name, in, want string
		edit           EnvEdit
	}{
		{"empty", "", "{\n  \"env\": {\n    \"A\": \"é/1\",\n    \"B\": \"2\"\n  }\n}\n",
			EnvEdit{Set: []string{"A=é/1", "B=2"}}},
		{"keeps order", `{"z":1,"env":{"X":"x","B":"old"},"a":[1,2]}`,
			"{\n  \"z\": 1,\n  \"env\": {\n    \"X\": \"x\",\n    \"B\": \"2\",\n    \"A\": \"é/1\"\n  },\n  \"a\": [\n    1,\n    2\n  ]\n}\n",
			EnvEdit{Set: []string{"B=2", "A=é/1"}}},
		{"same", "{\"env\":{\"A\":\"\\u00e9/1\",\"B\":\"2\"}}", "{\n  \"env\": {\n    \"A\": \"é/1\",\n    \"B\": \"2\"\n  }\n}\n", EnvEdit{}},
		{"removes", `{"env":{"GONE":"x","A":"é/1","B":"2"}}`, "{\n  \"env\": {\n    \"A\": \"é/1\",\n    \"B\": \"2\"\n  }\n}\n",
			EnvEdit{Removed: []string{"GONE"}}},
		{"adds env", `{"k":true}`, "{\n  \"k\": true,\n  \"env\": {\n    \"A\": \"é/1\",\n    \"B\": \"2\"\n  }\n}\n",
			EnvEdit{Set: []string{"A=é/1", "B=2"}}},
	}
	for _, c := range cases {
		got, edit, err := MergeEnv([]byte(c.in), set, []string{"GONE"}, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
		if !reflect.DeepEqual(edit, c.edit) {
			t.Errorf("%s: edit %+v, want %+v", c.name, edit, c.edit)
		}
	}
}

func TestMergeEnvRefusesOtherShapes(t *testing.T) {
	for _, in := range []string{`[]`, `{"env":[]}`, `{"env":{}} x`, `{`} {
		if _, _, err := MergeEnv([]byte(in), map[string]string{"A": "1"}, nil, nil); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestMergeEnvKeepsAKeySetAndRemoved(t *testing.T) {
	in := []byte(`{"env":{"A":"1"}}`)
	_, edit, err := MergeEnv(in, map[string]string{"A": "1"}, []string{"A"}, nil)
	if err != nil || !edit.None() {
		t.Fatalf("%+v %v", edit, err)
	}
}

// A top-level key of top takes its value, in its place where the file has it and at the end where
// not, and the edit names it.
func TestMergeEnvSetsATopLevelKey(t *testing.T) {
	top := map[string]jsontext.Value{"cleanupPeriodDays": jsontext.Value("14")}
	env := "\"env\": {\n    \"A\": \"1\"\n  }"
	cases := []struct {
		name, in, want string
		edit           EnvEdit
	}{
		{"adds", `{"env":{"A":"1"}}`, "{\n  " + env + ",\n  \"cleanupPeriodDays\": 14\n}\n",
			EnvEdit{Set: []string{"cleanupPeriodDays=14"}}},
		{"replaces", `{"cleanupPeriodDays":30,"env":{"A":"1"}}`, "{\n  \"cleanupPeriodDays\": 14,\n  " + env + "\n}\n",
			EnvEdit{Set: []string{"cleanupPeriodDays=14"}}},
		{"same", `{"cleanupPeriodDays": 14, "env":{"A":"1"}}`, "{\n  \"cleanupPeriodDays\": 14,\n  " + env + "\n}\n", EnvEdit{}},
		{"with env's own", `{"env":{"A":"0"}}`, "{\n  " + env + ",\n  \"cleanupPeriodDays\": 14\n}\n",
			EnvEdit{Set: []string{"A=1", "cleanupPeriodDays=14"}}},
	}
	for _, c := range cases {
		got, edit, err := MergeEnv([]byte(c.in), map[string]string{"A": "1"}, nil, top)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
		if !reflect.DeepEqual(edit, c.edit) {
			t.Errorf("%s: edit %+v, want %+v", c.name, edit, c.edit)
		}
	}
}
