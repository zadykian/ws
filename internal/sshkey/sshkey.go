// Package sshkey holds the rule for the name of an SSH key of ws's, which both sides share. A name
// is a file name below ~/.ssh. So the rule keeps it from naming a path, a public key's file or a file
// that ssh reads there.
package sshkey

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// reservedNames are the files that ssh and sshd read in ~/.ssh, in any case. A key's file of such a
// name would stop ssh at its first line, or be written over.
var reservedNames = []string{
	"config", "known_hosts", "known_hosts2", "authorized_keys", "authorized_keys2", "environment", "rc",
}

// Check returns an error where name is no name of a key. A name holds letters, digits, '.', '_'
// and '-', and starts with a letter or a digit. It does not end in .pub, and is no file
// of ssh's own.
func Check(name string) error {
	if name == "" {
		return errors.New("the key's name is empty")
	}
	for i, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && (i == 0 || !strings.ContainsRune("._-", r)) {
			return fmt.Errorf("the key's name %q holds %q at %d: use letters, digits, '.', '_' and '-', the first a letter or a digit", name, r, i)
		}
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".pub") {
		return fmt.Errorf("the key's name %q ends in .pub, as the file of a public key does: leave the .pub out", name)
	}
	if slices.Contains(reservedNames, lower) {
		return fmt.Errorf("the key's name %q is a file that ssh reads in ~/.ssh: take another", name)
	}
	return nil
}
