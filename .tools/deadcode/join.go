package main

import (
	"cmp"
	"regexp"
	"slices"
)

// support matches the packages that serve tests, and no external test package, as slot_test. RE2 has
// no negation, so deadcode's -filter can keep these packages alone, and cannot leave them out.
var support = regexp.MustCompile(`^github\.com/zadykian/ws/([^_]*test|internal/e2e|e2e/probe)$`)

// A pkg is a package of deadcode's JSON, with the functions that deadcode reports there.
type pkg struct {
	Path  string
	Funcs []function
}

type function struct {
	Name     string
	Position position
}

type position struct {
	File      string
	Line, Col int
}

// A platform is one GOOS: the files that it builds, and the functions that nothing reaches there.
type platform struct {
	files map[string]bool
	dead  map[function]bool
}

// newPlatform takes the packages of both runs of deadcode. The run from the programs alone reports
// each package that serves tests whole, so those come from the run with the tests.
func newPlatform(files map[string]bool, programs, tests []pkg) platform {
	p := platform{files: files, dead: map[function]bool{}}
	programs = slices.DeleteFunc(slices.Clone(programs), func(q pkg) bool { return support.MatchString(q.Path) })
	for _, q := range slices.Concat(programs, tests) {
		for _, f := range q.Funcs {
			p.dead[f] = true
		}
	}
	return p
}

// join returns, by their places, the functions that every platform that builds their file reports.
// So one platform's use keeps a shared file's function, and a file of one platform's has that alone.
func join(platforms ...platform) []function {
	var found []function
	for _, p := range platforms {
		for f := range p.dead {
			if !slices.ContainsFunc(platforms, func(q platform) bool { return q.files[f.Position.File] && !q.dead[f] }) {
				found = append(found, f)
			}
		}
	}
	slices.SortFunc(found, func(a, b function) int {
		return cmp.Or(cmp.Compare(a.Position.File, b.Position.File), cmp.Compare(a.Position.Line, b.Position.Line))
	})
	return slices.Compact(found)
}
