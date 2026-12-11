# The Mac's keyboard

The `keyboard` role makes Caps Lock a Control key, hides the language indicator, sets the symbolic
hotkeys, and installs the maintainer's English and Russian layout as the only input sources. mise
writes the preferences by [`mise.macos.toml`](mise.macos.toml), as the user, and ws's units the
layout's files.

## Use

- Log out and in after the first run: the keys read the preferences at a log in.
- To turn a hotkey on, give its ID's whole value, as the file's do. To turn one off, give its path
  to `enabled` alone, so that it keeps its key. mise refuses two entries where one path holds the
  other.
- To change the layout, edit its keylayout files in [`files/ws.bundle`](files/ws.bundle), as
  Ukelele writes them. The tests keep each key typing one character, and each F-key a function
  key.

## Limits

- Caps Lock acts as Control on the built-in keyboard alone. macOS keys the mapping by a keyboard's
  vendor and product, so another keyboard keeps its Caps Lock.
- Command+L opens Launchpad, Apps since macOS 26, as a hotkey of the system comes before an app's
  key. So Safari and Zed lose their own Command+L.
- Hotkeys 34 and 98 stay as macOS has them, at macOS's own value and key.
- The login window and FileVault's unlock type with the system's input source, such as Setup
  Assistant's ABC, which neither ws nor mise writes. Where a log in carries it into the user's
  sources, setup's plan shows a change after each log in.
- The role sets no key of the source in use, as macOS rewrites it at each switch.

## See also

- [The Mac's checks](../../checks/README.md#the-trials): trials 3 and 4 try the layout and the
  hotkeys on a real Mac.
