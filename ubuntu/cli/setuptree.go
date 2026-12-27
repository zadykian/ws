package cli

import (
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/setup"
)

// aboveTree lists the directories above the tree and mise's system plugin, which mise ignores the
// plugin below where anyone but root may write one.
var aboveTree = []string{"/", "/usr", "/usr/share", "/opt"}

// treeGuard is the guard of the tree, which must hold its mise.toml where an empty tag runs it as it
// stands.
func treeGuard(m effect.Machine, tag string) setup.Guard {
	holds := ""
	if tag == "" {
		holds = "mise.toml"
	}
	return setup.Guard{M: m, Dir: setup.TreeDir, Above: aboveTree, Holds: holds, Tag: tag}
}

// treeOf is the tree of tag, which the build embeds, or the one that stands where tag is empty.
func treeOf(m effect.Machine, cfg setupConfig, tag string) setup.Tree {
	return setup.Tree{M: m, Dir: setup.TreeDir, Archive: cfg.Tree, Tag: tag, InPlace: tag == ""}
}
