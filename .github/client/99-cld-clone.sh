#!/bin/bash
# With a cld built from a clone without restore tabs, a run drops ssh's lines. This stub names no
# release, as such a cld, which its unit leaves alone. Its help restore tabs exits 2, as cld
# 0.13.0's does. So the job ends as it began, with a cld that asks GitHub for nothing.

set -eo pipefail

checks=.github/client-cld-checks.sh
cat >~/.local/bin/cld <<EOF
#!/bin/sh
case \$* in
--version) echo 'cld built from a clone' ;;
'help restore tabs') exit 2 ;;
*) exec "$RUNNER_TEMP/cld-release" "\$@" ;;
esac
EOF
fail=0
bash "$checks" bootstrap || fail=1
bash "$checks" lines no || fail=1
bash "$checks" quiet || fail=1
exit "$fail"
