#!/bin/bash
# The install job's cases of the autoinstall file. Run it from the repository's root, where
# cloud-init and python3 are installed: CI runs it in an Ubuntu 26.04 container, whose cloud-init
# is the installer's. It changes nothing outside a temporary directory.
#
# autoinstall.sh fills a release's blanks and refuses a bad tag or SUM. The file it prints must
# keep the maintainer's blanks alone. Its two layers must pass `cloud-init schema`. They are the
# whole file, as NoCloud reads it, and its user-data, which the installed machine's cloud-init
# reads. It installs avahi-daemon. Each command of its late-commands must parse as shell. The one that fetches install.sh
# runs against a curl that serves the file only to a request that follows redirects, as GitHub's
# release address needs. The first boot's line that keeps the Mac's key comes before the setup,
# and keeps the value's line alone of two made-up keys.

set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tag=v0.13.0-rc.1
# The file that the stub curl below serves, and its SHA-256, which the filled file checks.
served=': the install.sh of a release'
sum=$(printf '%s\n' "$served" | sha256sum | cut -d ' ' -f 1)

fail() {
    echo "::error::$*"
    exit 1
}

.github/autoinstall.sh "$tag" "$sum" >"$tmp/user-data"

[ "$(head -n 1 "$tmp/user-data")" = '#cloud-config' ] || fail "the filled file does not open with #cloud-config"
[ "$(sed -n 2p "$tmp/user-data")" = '---' ] || fail "the filled file lost its document start"
! grep -qE '\<(VERSION|SHA256)\>' "$tmp/user-data" || fail "the filled file keeps a blank of the release's"
grep -qF "releases/download/$tag/install.sh" "$tmp/user-data" || fail "the file names no download of $tag"
grep -qF "$sum  " "$tmp/user-data" || fail "the file checks no SHA-256 of install.sh"
[ "$(grep -cF "WS_VERSION=$tag " "$tmp/user-data")" = 1 ] || fail "install.sh does not run once with WS_VERSION=$tag"
grep -qF -e "--version, $tag]" "$tmp/user-data" || fail "the first boot runs no ws update --version $tag"
grep -qF -e "ws, ubuntu, host, setup]" "$tmp/user-data" || fail "the first boot runs no ws ubuntu host setup after the update"
! grep -qF -e "guest, setup]" "$tmp/user-data" || fail "the first boot runs a guest's setup on the host"
# Each blank at the key it fills: the header comment names them too, so a bare word would pass.
for blank in 'hostname: HOSTNAME' 'password: HASH' 'content: VALUES'; do
    grep -qE "^ +$blank\$" "$tmp/user-data" || fail "the maintainer's blank '$blank' is gone"
done

# The refusals: a tag that is no release's, and a SUM that is no SHA-256.
for args in "" "$tag" "0.13.0 $sum" "v0.13 $sum" "v0.13.0;x $sum" "$tag ${sum:1}" "$tag ${sum^^}"; do
    # shellcheck disable=SC2086 # the words of each case are its arguments
    if .github/autoinstall.sh $args >/dev/null 2>&1; then
        fail "autoinstall.sh took the arguments: $args"
    fi
done

cloud-init schema --config-file "$tmp/user-data" || fail "cloud-init refuses the file"

# The file's user-data and its late-commands, each as the file of its own.
python3 - "$tmp" <<'PY'
import sys
import yaml

tmp = sys.argv[1]
doc = yaml.safe_load(open(f"{tmp}/user-data"))["autoinstall"]
with open(f"{tmp}/machine-data", "w") as out:
    out.write("#cloud-config\n" + yaml.safe_dump(doc["user-data"]))
for n, argv in enumerate(doc["late-commands"]):
    # An argv of curtin in-target, whose command after -- is sh -ec SCRIPT.
    with open(f"{tmp}/late-{n}.sh", "w") as out:
        out.write(argv[-1] + "\n")
# The installer installs avahi, so a new host answers at NAME.local before ws's setup.
if "avahi-daemon" not in doc.get("packages", []):
    sys.exit("::error::the file installs no avahi-daemon")
# The line that keeps the Mac's key, sh -ec SCRIPT, must run before the host's setup.
runcmd = doc["user-data"]["runcmd"]
keep = [n for n, argv in enumerate(runcmd) if "WS_SECURITY_MAC_KEY_FINGERPRINT" in argv[-1]]
setup = runcmd.index(["env", "HOME=/root", "ws", "ubuntu", "host", "setup"])
if len(keep) != 1 or keep[0] > setup or runcmd[keep[0]][:2] != ["sh", "-ec"]:
    sys.exit("::error::not one sh -ec line keeps the Mac's key before the setup")
with open(f"{tmp}/keep.sh", "w") as out:
    out.write(runcmd[keep[0]][-1])
PY
cloud-init schema --config-file "$tmp/machine-data" || fail "cloud-init refuses the file's user-data"
for script in "$tmp"/late-*.sh; do
    sh -n "$script" || fail "$(basename "$script") of late-commands does not parse"
done

# The late command that fetches install.sh runs against a stub curl. A request that does not
# follow redirects gets an empty file and a success, as GitHub's release address answers it.
mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<STUB
#!/bin/sh
follow=
while [ \$# -gt 0 ]; do
    case \$1 in
    --location | -[a-zA-Z]*L*) follow=1 ;;
    -o) out=\$2; shift ;;
    esac
    shift
done
if [ -n "\$follow" ]; then
    echo '$served' >"\$out"
else
    : >"\$out"
fi
STUB
chmod +x "$tmp/bin/curl"
fetch=$(grep -lF 'releases/download' "$tmp"/late-*.sh)
[ "$(printf '%s\n' "$fetch" | wc -l)" = 1 ] || fail "not one late command fetches install.sh"
PATH="$tmp/bin:$PATH" sh -e "$fetch" >/dev/null ||
    fail "the late command that fetches install.sh fails: does its curl follow redirects?"
# The line that keeps the Mac's key, on files of the temporary directory: of two made-up keys and a
# comment, the value's line alone stays. A value that no line has changes nothing.
sh -n "$tmp/keep.sh" || fail "the line that keeps the Mac's key does not parse"
sed -i -e "s#/etc/ws/values.yml#$tmp/values.yml#" -e "s#/root/.ssh/authorized_keys#$tmp/authorized_keys#" "$tmp/keep.sh"
for name in mac other; do
    ssh-keygen -q -t ed25519 -N '' -C "$name" -f "$tmp/$name"
done
mac_line=$(cat "$tmp/mac.pub")
printf '%s\n' "# the account's keys" "$(cat "$tmp/other.pub")" "no-pty $mac_line" >"$tmp/authorized_keys"
cp "$tmp/authorized_keys" "$tmp/all_keys"
printf '%s\n' --- "WS_SECURITY_MAC_KEY_FINGERPRINT: '$(ssh-keygen -lf "$tmp/mac.pub" | cut -d ' ' -f 2)'" >"$tmp/values.yml"
sh -e "$tmp/keep.sh" || fail "the line that keeps the Mac's key fails"
[ "$(cat "$tmp/authorized_keys")" = "no-pty $mac_line" ] || fail "the first boot keeps another line than the Mac's"
# A tab and a comment after the value are no part of it.
cp "$tmp/all_keys" "$tmp/authorized_keys"
printf '%s\n' --- "WS_SECURITY_MAC_KEY_FINGERPRINT: $(ssh-keygen -lf "$tmp/mac.pub" | cut -d ' ' -f 2)$(printf '\t')# the Mac" >"$tmp/values.yml"
sh -e "$tmp/keep.sh" || fail "the line that keeps the Mac's key fails on a value with a comment"
[ "$(cat "$tmp/authorized_keys")" = "no-pty $mac_line" ] || fail "the first boot keeps another line than the Mac's, for a value with a comment"
cp "$tmp/all_keys" "$tmp/authorized_keys"
printf '%s\n' --- "WS_SECURITY_MAC_KEY_FINGERPRINT: SHA256:$(printf '%043d' 0)" >"$tmp/values.yml"
sh -e "$tmp/keep.sh" || fail "the line that keeps the Mac's key fails on a value that no line has"
cmp -s "$tmp/all_keys" "$tmp/authorized_keys" || fail "the first boot changed root's keys, though no line has the value"
[ ! -e "$tmp/authorized_keys.ws" ] || fail "the first boot left its file beside root's keys"
echo "the autoinstall file passes"
