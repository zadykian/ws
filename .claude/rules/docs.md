---
paths:
  - "**/*.md"
---

# Docs

What each kind of page holds. Its sections follow the outline of the `writing` skill, and
[writing.md](writing.md) gives ws's facts beside it.

- A directory keeps one page, its `README.md`, beside the code it covers. A second page stands
  beside it only for a second reader, as a side's `runbook.md` holds the tasks a person takes by
  hand.
- The root `README.md` says what ws is, why it exists, how to set up a new machine, and where to
  go next. It holds a new server's steps, each with its check, and no runbook repeats them.
- A role's page says what the role sets up, the values that change it, and what would surprise:
  what a run replaces, or what a dry run cannot show.
- A package's page says what the package is for, and how a person or a role uses it.
- A runbook holds a side's later tasks by hand, and a role's page gives their reasons.
- A `checks/` page lists the trials that only a real machine settles, with their scripts beside
  it.
- CI's page is `.github/workflows/README.md`, never `.github/README.md`, which GitHub would show
  in place of the root's.
- `GLOSSARY.md` names the terms of Ubuntu's side and of the Mac's: what the code and the docs
  mean by each.
- `.claude/CLAUDE.md` and `.claude/rules/` hold what an agent cannot learn from the code.
- ws keeps no decision records: a reason goes in a comment beside the code it constrains, or in
  the page of its part.
- ws is public, and names no server ([values.yml](../../macos/README.md#the-servers-values)). So
  no page holds a server's address, a secret or a word of the local list (CLAUDE.md).
- A change goes together across the role, its comments, its page, and
  `.github/workflows/README.md` where CI changes.
- claude loads the rules files that ws writes into every session: `ws.md`
  (`internal/claudecfg/files/rules/`), `ws-guest.md.tmpl` (`ubuntu/roles/claude/files/`),
  `ws-fork.md` (`ubuntu/roles/fork/daemon/`) and `ws-mac.md` (`macos/roles/claude/files/`). A
  change to a fact that one states changes that file in the same commit.
