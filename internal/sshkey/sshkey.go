// Package sshkey holds the rule for the name of an SSH key of ws's, which both sides share. A name
// is a file name below ~/.ssh. So the rule keeps it from naming a path, a public key's file,
// seward's socket and lock, or a file that ssh reads there.
package sshkey

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// reservedEnds are the endings that a name may not have, in any case: the public key's file and
// seward's files.
var reservedEnds = []string{".pub", ".sock", ".lock"}

// reservedNames are the files that ssh and sshd read in ~/.ssh, in any case, as seward refuses
// them. A key's file of such a name would stop ssh at its first line, or be written over.
var reservedNames = []string{
	"config", "known_hosts", "known_hosts2", "authorized_keys", "authorized_keys2", "environment", "rc",
}

// Check returns an error where name is no name of a key. A name holds letters, digits, '.', '_'
// and '-', and starts with a letter or a digit. It ends in none of .pub, .sock and .lock, and
// is no file of ssh's own.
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
	for _, end := range reservedEnds {
		if strings.HasSuffix(lower, end) {
			return fmt.Errorf("the key's name %q ends in %s, which ssh and seward keep for their own files", name, end)
		}
	}
	if slices.Contains(reservedNames, lower) {
		return fmt.Errorf("the key's name %q is a file that ssh reads in ~/.ssh: take another", name)
	}
	return nil
}
