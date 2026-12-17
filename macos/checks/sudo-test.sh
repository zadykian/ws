# shellcheck shell=bash
# The cases of sudo.sh's functions. checks-test.sh sources the file, with its temp dir, its
# stand-ins and expect, so that each file stays under the size cap.
# shellcheck disable=SC2154 # tmp is checks-test.sh's, which sources the file

# Trial 16's PAM file: sudo as macOS writes it, and one whose first auth line is another.
mkdir -p "$tmp/pam" "$tmp/pam-other"
printf '# sudo: auth account password session\nauth       include        sudo_local\nauth       sufficient     pam_smartcard.so\nauth       required       pam_opendirectory.so\n' >"$tmp/pam/sudo"
printf 'auth       sufficient     pam_smartcard.so\nauth       include        sudo_local\n' >"$tmp/pam-other/sudo"
WS_PAM=$tmp/pam expect "macOS's sudo, which includes sudo_local first" ok inside sudo.sh sudo_includes
WS_PAM=$tmp/pam-other expect "a sudo whose first auth line is another" fail inside sudo.sh sudo_includes
WS_PAM=$tmp/missing expect "no sudo file" fail inside sudo.sh sudo_includes
WS_PAM=$tmp/pam expect "trial 16 on macOS's sudo file" ok nofail sudo.sh check16
