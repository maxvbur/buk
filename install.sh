#!/bin/sh
# curl -fsSL https://raw.githubusercontent.com/maxvbur/lombada/main/install.sh | sh
set -e
t=$(mktemp)
trap 'rm -f "$t"' EXIT
curl -fsSL https://github.com/maxvbur/lombada/releases/latest/download/lombada-linux-amd64 -o "$t"
chmod +x "$t"
"$t" instala
