#!/bin/sh
# The stand-ins of the client job (.github/workflows/ci.yml), made before its first mise bootstrap
# (28-bootstrap.sh):
#
#   sh .github/client-standins.sh
#
# - wireguard-tools from Homebrew where missing, whose wg and wireguard-go make the stand-in ws.
#   The daemon needs neither, so this is the one download, a small formula, that the jobs make.

set -eu

brew list --formula wireguard-tools >/dev/null 2>&1 || brew install wireguard-tools
