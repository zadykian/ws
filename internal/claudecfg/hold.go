package claudecfg

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"runtime"
	"sort"
	"strconv"
)

// KeepDays is how long claude keeps a session's transcript, as its cleanupPeriodDays. A prompt
// typed or pasted there may hold a token, and a side that cuts the prompts' recall cuts it so too.
const KeepDays = 90

// held are the top-level keys that UserSettings holds at ws's value, whatever the file had.
var held = map[string]jsontext.Value{"cleanupPeriodDays": jsontext.Value(strconv.Itoa(KeepDays))}

// caps are claude's two caps on agents that run at once, which UserSettings holds in env at the
// machine's cores.
var caps = []string{"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS", "CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS"}

// Cores counts the logical cores that ws may run on, read once at its start. On Linux Go reads the
// process's affinity, as nproc does, which a guest's limits.cpu pins to its count. On the Mac it
// reads sysctl's hw.ncpu, every logical core.
func Cores() int { return runtime.NumCPU() }

// hold holds the top-level keys of held, then each cap in env at cores, as a string, in one pass of
// the file each. It names each key it changed, as PATH=VALUE: the values are ws's own.
func hold(data []byte, cores int) ([]byte, []string, error) {
	data, changed, err := holdKeys(data, held)
	if err != nil {
		return nil, nil, err
	}
	set := map[string]string{}
	for _, k := range caps {
		set[k] = strconv.Itoa(cores)
	}
	data, edit, err := MergeEnv(data, set, nil)
	if err != nil {
		return nil, nil, err
	}
	for _, kv := range edit.Set {
		changed = append(changed, "env."+kv)
	}
	return data, changed, nil
}

// holdKeys returns the settings with each top-level key of top at its JSON value. A key keeps its
// place, and a new one goes at the end, in the order of its name. It names each key it changed,
// as KEY=VALUE: the values are ws's own. It writes as addMissing does.
func holdKeys(data []byte, top map[string]jsontext.Value) ([]byte, []string, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		data = []byte("{}")
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out, jsontext.WithIndent("  "))
	if dec.PeekKind() != '{' {
		return nil, nil, errors.New("is not a JSON object")
	}
	if err := copyToken(dec, enc); err != nil {
		return nil, nil, err
	}
	var changed []string
	seen := map[string]bool{}
	for dec.PeekKind() != '}' {
		name, err := dec.ReadToken()
		if err != nil {
			return nil, nil, err
		}
		if err := enc.WriteToken(name); err != nil {
			return nil, nil, err
		}
		key := name.String()
		want, ok := top[key]
		if !ok {
			if err := copyValue(dec, enc); err != nil {
				return nil, nil, err
			}
			continue
		}
		seen[key] = true
		if err := replaceValue(dec, enc, key, want, &changed); err != nil {
			return nil, nil, err
		}
	}
	if err := writeMissingTop(enc, seen, top, &changed); err != nil {
		return nil, nil, err
	}
	if err := copyToken(dec, enc); err != nil {
		return nil, nil, err
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("text after the JSON object")
	}
	return append(bytes.TrimRight(out.Bytes(), "\n"), '\n'), changed, nil
}

// replaceValue reads a top-level key's value and writes want in its place, and names the key in
// changed where the two differ.
func replaceValue(dec *jsontext.Decoder, enc *jsontext.Encoder, key string, want jsontext.Value, changed *[]string) error {
	old, err := dec.ReadValue()
	if err != nil {
		return err
	}
	old = old.Clone()
	if err := old.Compact(); err != nil {
		return err
	}
	if !bytes.Equal(old, want) {
		*changed = append(*changed, key+"="+string(want))
	}
	return enc.WriteValue(want)
}

// writeMissingTop adds the top-level keys of top that the settings lack, in the order of their name.
func writeMissingTop(enc *jsontext.Encoder, seen map[string]bool, top map[string]jsontext.Value, changed *[]string) error {
	var names []string
	for k := range top {
		if !seen[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if err := enc.WriteToken(jsontext.String(k)); err != nil {
			return err
		}
		if err := enc.WriteValue(top[k]); err != nil {
			return err
		}
		*changed = append(*changed, k+"="+string(top[k]))
	}
	return nil
}
