# apps on the Mac

The `apps` role installs the Mac's apps as mise's casks, pins some in the Dock, opens some at login,
and sets Stats's settings, all by [`mise.apps.toml`](mise.apps.toml). Setup's second run, with the
env `apps`, alone loads it ([The apps' env](../frame/README.md#the-apps-env)).

## Use

- To add an app, add its cask. To pin it in the Dock or open it at login, add it to the Dock's
  `apps` or to `login_items` too. A test fails on an app there that no cask and no system app
  gives.
- To change Stats's settings, set them in Stats, export them, and copy each key of the export at
  its type. Leave out the keys that Stats or AppKit writes itself, as a run would write each back
  after it changed: `version`, `support_ts`, `updater_check_ts`, `runAtLoginInitialized`,
  `remote_tokens_migrated_to_keychain`, the settings window's `NSWindow Frame` and
  `NSToolbar Configuration`, and `NSOSPLastRootDirectory`.
- To upgrade the casks, run `ws macos upgrade`
  ([the runbook](../../runbook.md#what-stays-by-hand)). A cask that updates itself is left to itself.

### The casks

Each cask takes `latest`, as a cask exists at its current version alone. They are outside the rule
of the pinned downloads:

- mise strips the quarantine from every cask's download and app, and checks no signature, so
  Gatekeeper assesses none.
- mise checks a download against the SHA-256 that Homebrew's API gives at run time.
  `google-chrome`, `logi-options+`, `spotify` and `yandextelemost` list none.
- Logi Options+'s installer runs as root on a first run, unchecked, and asks for a reboot. A run
  with no terminal needs a sudo that asks no password.

Two apps stay out. send-to-kindle's download is refused (403), and mise ends a run at the first
failed cask. Homebrew disabled qBittorrent's cask, as it fails Gatekeeper.

## Limits

- mise restarts neither the Dock nor Stats. The Dock's layout shows once the Dock starts again, and
  Stats's settings once Stats does.
- The login items are ws's alone: an item added by hand goes at the next run. An app that
  registers itself by `SMAppService` is outside the list. An app that adds its own item at each
  start loses it at each run, and setup's plan shows a change until then.
- Stats's own Start at login stays off, as it registers by `SMAppService`: its login item here opens
  it.
- The `sensor_` keys name the sensors of the maintainer's Mac. Another Mac reads none of them.
- ws installs Rectangle Pro and sets none of its preferences, as the app's own iCloud sync holds
  them. ws takes no role of its config.
- CI drops the role, so that no Mac job downloads the casks.

## See also

- [The firewall](../firewall/README.md): no app takes an exception.
