---
paths:
  - "macos/roles/zed/files/**"
  - "ubuntu/roles/zed/files/settings.json"
  - "internal/fresh/config.json.tmpl"
  - "ubuntu/roles/lazygit/files/config.yml"
---

# editors

Zed's files, on the Mac and on a guest, are plain files that no code renders. Fresh's
`internal/fresh/config.json.tmpl` is one file for both sides, and its template fills the servers'
paths alone. The Mac's `settings.json.tmpl` is Zed's seed of `settings.json`, its servers alone,
and shares nothing.

A change to a shared value or an Alt or F key goes to both files. Where one file keeps a key out,
its block of keys left out, at the file's end, records why.

They share:

- the theme, the ruler and auto-save;
- the language servers' arguments;
- the Alt and F keys. The Cmd and Ctrl keys are each editor's own, and no Cmd key reaches Fresh.

lazygit's `ubuntu/roles/lazygit/files/config.yml` takes the theme's colours too, each beside
the Zed key it comes from, so a change of theme goes to it as well
([lazygit](../../ubuntu/roles/lazygit/README.md#the-theme)).

Fresh spells its keys as follows ([Fresh](../../ubuntu/roles/fresh/README.md#the-keys)):

- A stroke with Shift and a sign gets two forms, as one terminal sends the sign without Shift, and
  another the key with Shift.
- alt+shift+space arrives as alt+space, so the map binds both.
- The shell keys are `noop` in `terminal`, so that the shell in Fresh's terminal gets them. Fresh's
  own ways out of the terminal are not among them: ctrl+space, ctrl+], F9 and alt+o.
- ctrl+h and ctrl+backspace take no binding: the default map binds both, and a map's binding of
  either warns at each start.

This rule reaches Claude alone. Nothing fails on a hand edit that leaves the two files apart.
