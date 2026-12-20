---
paths:
  - "**/*.md"
  - "**/*.go"
  - "**/*.yml"
  - "**/*.yaml"
  - "**/*.sh"
  - "**/*.toml"
  - "**/units.toml.tmpl"
  - "**/*.lua"
  - ".githooks/*"
  - ".tools/*"
---

# Writing

ws's facts beside the
[writing](https://github.com/zadykian/toolkit/blob/main/skills/writing/SKILL.md) skill. Vale reads
the Markdown and every comment: Go's and Lua's, and those of the YAML, the shell scripts, the
templates and the configs ([The gates](../../.tools/README.md)). It reads the text of each
`errors.New` and `fmt.Errorf` outside the tests too, and `make vale` fails one over a sentence,
its fix aside.

- A unit says what it does by its name and its spec's comment. A comment says why, and what a
  plan or a container does there where that differs.
- How a role works goes in its comments, and what it sets up in its README. How to run the
  bootstrap goes in the root README and the runbooks.
- A command's help is checked as ws builds it: `TestEveryHelpKeepsItsCaps` in `cmd` holds its
  caps, and `make vale` runs Vale on it.
- A comment runs 2 or 3 lines at most: the maintainer reads more as too wordy.
- An e2e or CI case may match a message's words. Before a change that rewords an error or a
  message reaches the long jobs, search the quoted strings of `.github` and `e2e` for its old and
  new texts.
