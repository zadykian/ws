# The Mac's updates

The `updates` role sets how the Mac updates itself. macOS checks, downloads and installs its
security fixes and system data files by itself, and leaves each version of macOS, a point update
too, to a person. The App Store updates no app: an app that updates itself or mise's tools stand
outside it.

## Use

The role turns the check for updates on by `softwareupdate --schedule on`, as each key below needs
a check first. Then it writes these keys, root's, in `/Library/Preferences/com.apple.SoftwareUpdate`:

| Key | Value | Why |
| --- | --- | --- |
| `AutomaticDownload` | true | A fix waits for no download. |
| `CriticalUpdateInstall` | true | Security responses install by themselves: a fix for a flaw under attack waits for no click. |
| `ConfigDataInstall` | true | XProtect's and the other system data files install by themselves. |
| `AutomaticallyInstallMacOSUpdates` | false | A version of macOS waits for a person. |

It writes `AutoUpdate` false in `/Library/Preferences/com.apple.commerce`, the App Store's. To see
a key, run `defaults read DOMAIN KEY`, which prints 1 for true and 0 for false. To see the
schedule, run `softwareupdate --schedule`, which ends in "on" or "off".

The schedule takes no key of the role's. softwareupdated keeps it in a store of its own and
deletes the plist's `AutomaticCheckEnabled`, so the unit's check reads `softwareupdate --schedule`
instead. On GitHub's macOS image, after a setup, `AutomaticCheckEnabled` was missing, the four
keys read as the role writes them, and the schedule read "Automatic checking for updates is turned
on". A check of that key planned the unit again at each setup. CI's case 45 prints the keys and
the schedule's read before its second setup.

## Limits

- No version of macOS installs by itself. A restart that nobody started leaves the Mac at
  FileVault's unlock, with the tailnet and the ssh agent down. A new version can break a cask or
  a tool too. Install it from System Settings › General › Software Update.
- A security fix may restart an open app.
- Background Security Improvements keep Apple's default: Apple names no key for their switch
  under Privacy & Security, and no trial has found one yet.
- Apple marks the SoftwareUpdate payload removed at macOS 27, and `AutomaticallyInstallAppUpdates`
  with it. Whether macOS 27 still obeys the role's local keys, a real Mac shows.
- No update of Apple's upgrades the casks and formulae: `ws macos upgrade` does
  ([the runbook](../../runbook.md#what-stays-by-hand)).

## See also

- [The Mac's checks](../../checks/README.md): trial 6 reads each key, and finds the key of
  Background Security Improvements.
