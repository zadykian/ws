#!/bin/bash
# The install job's cases of the installer's answers. TestWriteAnswers of internal/autoinstall
# writes them into DIR: user-data, meta-data and cloud-config. Beside them is the test's stand-in
# install.sh, whose SHA-256 the answers pin and which the stub curl below serves. It needs
# cloud-init, python3 with PyYAML and ssh-keygen: CI runs it on GitHub's ubuntu-26.04 runner, which
# holds them, its cloud-init the installer's. It writes to a temporary directory alone.
# Usage: autoinstall-checks.sh DIR

set -euo pipefail

[ $# -eq 1 ] || {
    echo "usage: autoinstall-checks.sh DIR" >&2
    exit 2
}
dir=$1
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tag=v0.13.0-rc.1
sum=$(sha256sum "$dir/install.sh" | cut -d ' ' -f 1)

fail() {
    echo "::error::$*"
    exit 1
}

[ -f "$dir/meta-data" ] && [ ! -s "$dir/meta-data" ] || fail "meta-data is not an empty file"
for file in user-data cloud-config; do
    f=$dir/$file
    [ "$(head -n 1 "$f")" = '#cloud-config' ] || fail "$file does not open with #cloud-config"
    grep -qF "releases/download/$tag/install.sh" "$f" || fail "$file names no download of $tag"
    grep -qF "$sum  " "$f" || fail "$file checks no SHA-256 of install.sh"
    [ "$(grep -cF "WS_VERSION=$tag " "$f")" = 1 ] || fail "$file does not run install.sh once with WS_VERSION=$tag"
    grep -qF -e "--version, $tag]" "$f" || fail "$file's first boot runs no ws update --version $tag"
    ! grep -qF -e "guest, setup]" "$f" || fail "$file's first boot runs a guest's setup on the host"
    grep -qE '^ *hostname: "lab"$' "$f" || fail "$file names no host lab"
    cloud-init schema --config-file "$f" || fail "cloud-init refuses $file"
done
cp "$dir/user-data" "$tmp/user-data"

# The file's user-data and its late-commands, each as the file of its own.
python3 - "$tmp" "$dir/cloud-config" <<'PY'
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
# A cloud VM's cloud-config: the same keys at the top, and the installer's late commands first in
# runcmd. The firewall's ends with a restart of ufw, which loads its rules. So root's keys come in
# and install.sh runs before the line that keeps one key.
cloud = yaml.safe_load(open(sys.argv[2]))
if "autoinstall" in cloud:
    sys.exit("::error::the cloud-config holds the installer's key")
for key in ("users", "disable_root", "hostname", "chpasswd", "write_files"):
    if cloud.get(key) != doc["user-data"].get(key):
        sys.exit(f"::error::the cloud-config's {key} is not the installer's")
if cloud.get("ssh_pwauth") is not False:
    sys.exit("::error::the cloud-config lets ssh take a password")
steps = cloud["runcmd"]
late = [["sh", "-ec", c[-1]] for c in doc["late-commands"]]
late[0][2] += "systemctl restart ufw\n"
n = len(late)
if steps[:n] != late or steps[n:] != runcmd:
    sys.exit("::error::the cloud-config's runcmd is not the late commands, then the first boot's")
PY
cloud-init schema --config-file "$tmp/machine-data" || fail "cloud-init refuses the file's user-data"
for script in "$tmp"/late-*.sh; do
    sh -n "$script" || fail "$(basename "$script") of late-commands does not parse"
done
mkdir "$tmp/bin"

# The late command that sets the firewall, first, runs against a stub ufw that logs its words, on a
# ufw.conf of the temporary directory. It loads no rule, and fails where the file has no ENABLED.
[ "$(grep -lF 'ufw default' "$tmp"/late-*.sh)" = "$tmp/late-0.sh" ] || fail "late-commands do not set the firewall first"
cat >"$tmp/bin/ufw" <<STUB
#!/bin/sh
printf '[%s]' "\$@" >>'$tmp/ufw.log'
echo >>'$tmp/ufw.log'
STUB
chmod +x "$tmp/bin/ufw"
sed "s#/etc/ufw/ufw.conf#$tmp/ufw.conf#g" "$tmp/late-0.sh" >"$tmp/firewall.sh"
printf '%s\n' '# /etc/ufw/ufw.conf' ENABLED=no LOGLEVEL=low >"$tmp/ufw.conf"
PATH="$tmp/bin:$PATH" sh -e "$tmp/firewall.sh" || fail "the late command that sets the firewall fails"
printf '%s\n' '[default][deny][incoming]' '[allow][proto][tcp][from][any][to][any][port][22][comment][mise:ssh]' |
    cmp -s - "$tmp/ufw.log" || fail "the firewall runs other ufw commands than the security role's: $(cat "$tmp/ufw.log")"
printf '%s\n' '# /etc/ufw/ufw.conf' ENABLED=yes LOGLEVEL=low | cmp -s - "$tmp/ufw.conf" ||
    fail "the firewall does not turn ufw on at boot alone: $(cat "$tmp/ufw.conf")"
printf '%s\n' LOGLEVEL=low >"$tmp/ufw.conf"
! PATH="$tmp/bin:$PATH" sh -e "$tmp/firewall.sh" 2>/dev/null || fail "the firewall passes a ufw.conf with no ENABLED"

# The late command that fetches install.sh runs against a stub curl. A request that does not
# follow redirects gets an empty file and a success, as GitHub's release address answers it.
cat >"$tmp/bin/curl" <<STUB
#!/bin/sh
# Serves $dir/install.sh.
follow=
while [ \$# -gt 0 ]; do
    case \$1 in
    --location | -[a-zA-Z]*L*) follow=1 ;;
    -o) out=\$2; shift ;;
    esac
    shift
done
if [ -n "\$follow" ]; then
    cat '$dir/install.sh' >"\$out"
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
# The double quotes that servers add writes are no part of the value either.
cp "$tmp/all_keys" "$tmp/authorized_keys"
printf '%s\n' "WS_SECURITY_MAC_KEY_FINGERPRINT: \"$(ssh-keygen -lf "$tmp/mac.pub" | cut -d ' ' -f 2)\"" >"$tmp/values.yml"
sh -e "$tmp/keep.sh" || fail "the line that keeps the Mac's key fails on a value in double quotes"
[ "$(cat "$tmp/authorized_keys")" = "no-pty $mac_line" ] || fail "the first boot keeps another line than the Mac's, for a value in double quotes"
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
echo "the installer's answers pass"
