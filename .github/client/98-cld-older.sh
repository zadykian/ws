#!/bin/bash
# An older cld, which its unit updates, keeps ssh's lines, which start its watcher. The stub is
# cld 0.6.0 until its update has run, and the release (97-cld.sh) after. It logs each restore tabs
# --watch, with its TERM_PROGRAM, and runs the release for the rest. A release has ssh's lines
# either way.

set -eo pipefail

checks=.github/client-cld-checks.sh
mv ~/.local/bin/cld "$RUNNER_TEMP/cld-release"
cat >~/.local/bin/cld <<EOF
#!/bin/sh
case \$* in
--version) [ -e "$RUNNER_TEMP/updated" ] || { echo 'cld 0.6.0' && exit 0; } ;;
update) touch "$RUNNER_TEMP/updated" && echo 'Updated cld 0.6.0' && exit 0 ;;
'restore tabs --watch') echo "\$TERM_PROGRAM" >>"$RUNNER_TEMP/watch.log" && exit 0 ;;
esac
exec "$RUNNER_TEMP/cld-release" "\$@"
EOF
chmod 755 ~/.local/bin/cld
fail=0
bash "$checks" bootstrap || fail=1
[ -e "$RUNNER_TEMP/updated" ] || {
    echo '::error::mise bootstrap left the older cld as it was'
    fail=1
}
bash "$checks" lines yes || fail=1
bash "$checks" watch "$RUNNER_TEMP/watch.log" || fail=1
bash "$checks" quiet || fail=1
exit "$fail"
