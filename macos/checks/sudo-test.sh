# shellcheck shell=bash
# The cases of sudo.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2016 # each stand-in's body expands its variables when it runs, not here
# shellcheck disable=SC2154 # tmp and dir are checks-test.sh's, which sources the file

# Trial 16's PAM files: sudo_local the role's, and sudo as macOS writes it. stat prints OWNER.
mkdir -p "$tmp/pam" "$tmp/pam-other"
cp "$dir/../roles/sudo/files/sudo_local" "$tmp/pam/sudo_local"
printf '# sudo: auth account password session\nauth       include        sudo_local\nauth       sufficient     pam_smartcard.so\nauth       required       pam_opendirectory.so\n' >"$tmp/pam/sudo"
printf 'auth       sufficient     pam_reattach.so\n' >"$tmp/pam-other/sudo_local"
printf 'auth       sufficient     pam_smartcard.so\nauth       include        sudo_local\n' >"$tmp/pam-other/sudo"
stub stat 'echo "${OWNER:-root:wheel 444}"'
WS_PAM=$tmp/pam expect "the role's sudo_local, root's at 444" ok inside sudo.sh sudo_local
WS_PAM=$tmp/pam-other expect "a sudo_local of another's" fail inside sudo.sh sudo_local
OWNER='root:wheel 644' WS_PAM=$tmp/pam expect "a sudo_local at 644, not 444" fail inside sudo.sh sudo_local
WS_PAM=$tmp/pam expect "macOS's sudo, which includes sudo_local first" ok inside sudo.sh sudo_includes
WS_PAM=$tmp/pam-other expect "a sudo whose first auth line is another" fail inside sudo.sh sudo_includes
WS_PAM=$tmp/missing expect "no sudo file" fail inside sudo.sh sudo_includes
WS_PAM=$tmp/pam expect "trial 16 on the role's files" ok nofail sudo.sh check16
rm -f "$tmp/bin/stat"
