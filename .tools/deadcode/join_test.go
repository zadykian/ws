package main

import (
	"slices"
	"testing"
)

// at is a function at a line of a file, named by the file.
func at(file string, line int) function {
	return function{Name: file, Position: position{File: file, Line: line, Col: 6}}
}

// built is a platform that builds the files and reports the functions from its programs' run.
func built(files []string, dead ...function) platform {
	set := map[string]bool{}
	for _, file := range files {
		set[file] = true
	}
	return newPlatform(set, []pkg{{Path: "github.com/zadykian/ws/engine", Funcs: dead}}, nil)
}

func TestJoin(t *testing.T) {
	t.Parallel()
	both, linux := []string{"both.go"}, []string{"both.go", "linux.go"}
	tests := []struct {
		name          string
		linux, darwin platform
		want          []function
	}{
		{"neither reports it", built(both), built(both), nil},
		{"both report it", built(both, at("both.go", 3)), built(both, at("both.go", 3)), []function{at("both.go", 3)}},
		{"one of the two that build it reports it", built(both), built(both, at("both.go", 3)), nil},
		{"the one that builds it reports it", built(linux, at("linux.go", 3)), built(both), []function{at("linux.go", 3)}},
		{
			"several, by file and line",
			built(linux, at("linux.go", 3), at("both.go", 20), at("both.go", 3)),
			built(both, at("both.go", 3), at("both.go", 9), at("both.go", 20)),
			[]function{at("both.go", 3), at("both.go", 20), at("linux.go", 3)},
		},
	}
	for _, tt := range tests {
		if got := join(tt.linux, tt.darwin); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got := join(tt.darwin, tt.linux); !slices.Equal(got, tt.want) {
			t.Errorf("%s, the platforms the other way round: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestNewPlatformTakesAPackageThatServesTestsFromTheRunWithThem(t *testing.T) {
	t.Parallel()
	const module = "github.com/zadykian/ws/"
	for path, dropped := range map[string]bool{
		"engine/core/effect/effecttest": true,
		"engine/cli/clitest":            true,
		"internal/e2e":                  true,
		"e2e/probe":                     true,
		"engine/core/effect":            false,
		"engine/core/effect_test":       false,
		"engine/core/effecttest/files":  false,
		"internal/e2e/files":            false,
		".tools/deadcode":               false,
	} {
		p := newPlatform(nil, []pkg{{Path: module + path, Funcs: []function{at("a.go", 1)}}}, nil)
		if got := !p.dead[at("a.go", 1)]; got != dropped {
			t.Errorf("%s: dropped from the programs' run: %t, want %t", path, got, dropped)
		}
		p = newPlatform(nil, nil, []pkg{{Path: module + path, Funcs: []function{at("a.go", 1)}}})
		if !p.dead[at("a.go", 1)] {
			t.Errorf("%s: the run with the tests lost its function", path)
		}
	}
}
