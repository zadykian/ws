package claudecfg

import (
	"bytes"
	"encoding/json/jsontext"
	"sort"
)

// EnvEdit is what MergeEnv found to change in env.
type EnvEdit struct {
	// Set lists the keys whose value is new or differs, as KEY=VALUE: the values are the role's own.
	Set []string
	// Removed lists the keys removed, by name alone.
	Removed []string
}

// None says whether the edit changes nothing in env.
func (e EnvEdit) None() bool { return len(e.Set) == 0 && len(e.Removed) == 0 }

// writeMissing adds the keys of set that env lacks, in the order of their name.
func writeMissing(enc *jsontext.Encoder, seen map[string]bool, set map[string]string, edit *EnvEdit) error {
	var names []string
	for k := range set {
		if !seen[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if err := enc.WriteToken(jsontext.String(k)); err != nil {
			return err
		}
		if err := enc.WriteToken(jsontext.String(set[k])); err != nil {
			return err
		}
		edit.Set = append(edit.Set, k+"="+set[k])
	}
	return nil
}

// writeObject writes a whole env object that the settings lacked.
func writeObject(enc *jsontext.Encoder, seen map[string]bool, set map[string]string, edit *EnvEdit) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	if err := writeMissing(enc, seen, set, edit); err != nil {
		return err
	}
	return enc.WriteToken(jsontext.EndObject)
}

// replaceValue reads a top-level key's value and writes want in its place, and names the key in
// the edit where the two differ.
func replaceValue(dec *jsontext.Decoder, enc *jsontext.Encoder, key string, want jsontext.Value, edit *EnvEdit) error {
	old, err := dec.ReadValue()
	if err != nil {
		return err
	}
	old = old.Clone()
	if err := old.Compact(); err != nil {
		return err
	}
	if !bytes.Equal(old, want) {
		edit.Set = append(edit.Set, key+"="+string(want))
	}
	return enc.WriteValue(want)
}

// writeMissingTop adds the top-level keys of top that the settings lack, in the order of their name.
func writeMissingTop(enc *jsontext.Encoder, seen map[string]bool, top map[string]jsontext.Value, edit *EnvEdit) error {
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
		edit.Set = append(edit.Set, k+"="+string(top[k]))
	}
	return nil
}
