#!/bin/bash
# Menyalakan PMS Mesvara.
#   ./jalankan.sh             menyalakan aplikasi
#   ./jalankan.sh password    mengatur ulang password r00t
set -e
cd "$(dirname "$0")"
if ! command -v go >/dev/null; then
  echo "Go belum terpasang. Pasang dulu dengan: brew install go"
  exit 1
fi
go build -o mesvara-pms .
exec ./mesvara-pms "$@"
