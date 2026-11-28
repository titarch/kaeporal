#!/bin/sh
set -eu
: "${ROOM_PASSWORD:?missing}" "${ADMIN_PASSWORD:?missing}"
game=$(ls -t /room/games/*.zip 2>/dev/null | head -n 1)
[ -n "$game" ] || { echo "no game in host/room/games: run 'just room-generate' first" >&2; exit 1; }
echo "serving $(basename "$game")"
exec ./ArchipelagoServer "$game" --host 0.0.0.0 --port 38281 \
    --password "$ROOM_PASSWORD" --server_password "$ADMIN_PASSWORD"
