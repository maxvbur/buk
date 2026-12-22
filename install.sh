#!/bin/sh
# curl -fsSL https://raw.githubusercontent.com/maxvbur/buk/main/install.sh | sh
set -e
t=$(mktemp)
trap 'rm -f "$t"' EXIT
echo 'baixando o buk, uns 10 MB...'
curl -fsSL https://github.com/maxvbur/buk/releases/latest/download/buk-linux-amd64 -o "$t"
chmod +x "$t"
"$t" instala
