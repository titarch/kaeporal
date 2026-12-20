compose := "docker compose -f host/site/compose.yaml"
room_port := "38281"
files_port := "38282"

default:
    @just --list

# Test the candidate stack in a private Linux profile (see docs/lab.md).
[positional-arguments]
lab *args:
    @python3 -B tools/lab.py "$@"

# start the Pangolin site connector
site-up:
    @test -f host/site/.env || { echo "host/site/.env missing: copy host/site/.env.example and fill it in"; exit 1; }
    {{compose}} up -d

# stop the site connector
site-down:
    {{compose}} down

# follow the site connector's log
site-logs:
    {{compose}} logs -f --tail 50

# site connector state
site-status:
    {{compose}} ps

# pull the pinned connector image, restart on it
site-update:
    {{compose}} pull
    {{compose}} up -d

# serve /kaeporal-probe as the room and files containers until Ctrl+C
probe-serve:
    #!/usr/bin/env bash
    set -euo pipefail
    docker network inspect kaeporal >/dev/null 2>&1 || { echo "network kaeporal missing: run 'just site-up' first"; exit 1; }
    trap 'docker rm -f kaeporal-archipelago kaeporal-files >/dev/null 2>&1' EXIT
    for c in "kaeporal-archipelago {{room_port}}" "kaeporal-files {{files_port}}"; do
        set -- $c
        docker run -d --rm --name "$1" --network kaeporal python:3.13-alpine \
            sh -c "mkdir -p /p && echo 'kaeporal probe' > /p/kaeporal-probe && exec python -m http.server $2 --directory /p" >/dev/null
    done
    echo "serving /kaeporal-probe: run 'just probe-check <room host> <files host> [user:pass]' in another shell"
    docker wait kaeporal-archipelago >/dev/null

# fetch /kaeporal-probe through both routes (probe-serve running); auth is the files' header auth
probe-check room_host files_host auth="":
    #!/usr/bin/env bash
    set -uo pipefail
    ok=1
    for h in {{room_host}} {{files_host}}; do
        a=(); [ "$h" = "{{files_host}}" ] && [ -n "{{auth}}" ] && a=(-u "{{auth}}")
        if body=$(curl -fsS --max-time 15 "${a[@]}" "https://$h/kaeporal-probe"); then
            [ "$body" = "kaeporal probe" ] && echo "ok    $h" || { echo "wrong $h: $body"; ok=0; }
        else
            echo "FAIL  $h"; ok=0
        fi
    done
    [ $ok = 1 ]

# make a new game from host/room/players/*.yaml, then publish it
room-generate:
    @ls host/room/players/*.yaml >/dev/null 2>&1 || { echo "no options in host/room/players: start from host/archipelago/player.example.yaml"; exit 1; }
    {{compose}} --profile room run --rm --build --entrypoint ./ArchipelagoGenerate archipelago --player_files_path /room/players --outputpath /room/games
    just room-publish

# write active.json and the slot files of the newest game into host/room/public
room-publish:
    #!/usr/bin/env bash
    set -euo pipefail
    set -a; . host/room.env; set +a
    : "${ROOM_URL:?set ROOM_URL in host/room.env, e.g. wss://archipelago.example.com}"
    znx=$(docker image inspect kaeporal-archipelago --format '{{{{range .Config.Env}}{{{{println .}}{{{{end}}' | sed -n 's/^ZNX_VERSION=//p')
    mkdir -p host/room/public
    {{compose}} --profile room run --rm --build --no-deps -v "$PWD/host/room:/room" \
        -e ROOM_URL="$ROOM_URL" -e ROOM_PASSWORD="$ROOM_PASSWORD" -e ZNX_VERSION="$znx" files publish

# serve the newest game and its published files
room-up:
    mkdir -p host/room/logs
    {{compose}} --profile room up -d --build archipelago files

# stop the room and the files (the .apsave stays next to the game)
room-down:
    {{compose}} --profile room stop archipelago files

# follow the room's log
room-logs:
    {{compose}} --profile room logs -f --tail 50 archipelago

# list the newest player logs
logs:
    @find host/room/logs -name '*.log' -printf '%TY-%Tm-%Td %TH:%TM  %s bytes  %p\n' 2>/dev/null | sort -r | head -20

# show a player's newest log (control characters shown, not run)
log player:
    #!/usr/bin/env bash
    set -euo pipefail
    f=$(ls -t host/room/logs/"$(echo '{{player}}' | tr -c 'A-Za-z0-9_.\n-' '_')"/*.log 2>/dev/null | head -n 1)
    [ -n "$f" ] || { echo "no log from {{player}} yet"; exit 1; }
    LESSSECURE=1 less -U "$f"

# after the Action published release TAG: rebuild it locally, check its SHA256SUMS, add the pins, sign (first time: current="")
release-versions tag current="versions.json":
    go run ./cmd/kaeporal versions -tag {{tag}} -current "{{current}}"
    go run ./cmd/kaeporal sign versions.src.json
    @echo "review versions.src.json, then commit versions.json and push"

# the current game's latest item and player events (n of them)
items n="30":
    @docker logs kaeporal-archipelago 2>&1 | awk '/^serving /{n=NR} {l[NR]=$0} END{for(i=n;i<=NR;i++) print l[i]}' | grep -E " sent | found |has joined|has left|completed their goal" | sed -E 's/^\(Team #1\) //; s/^Notice \(all\): //; s/ \(Team #1\)//; s/ Client\(.*//' | tail -n {{n}}

# follow the room's item and player events live (Ctrl+C to stop)
items-follow:
    @docker logs -f --tail 20 kaeporal-archipelago 2>&1 | grep --line-buffered -E " sent | found |has joined|has left|completed their goal" | sed -u -E 's/^\(Team #1\) //; s/^Notice \(all\): //; s/ \(Team #1\)//; s/ Client\(.*//'

# start everything for a session: the tunnel, the room and the files
up: site-up room-up

# stop everything after a session (the guests' logs need the tunnel until they close their game)
down: room-down site-down

# restart the current game from scratch: the room's save is kept aside as .apsave.<time>, not deleted
room-reset:
    #!/usr/bin/env bash
    set -euo pipefail
    {{compose}} --profile room stop archipelago >/dev/null 2>&1 || true
    shopt -s nullglob
    saves=(host/room/games/*.apsave)
    [ ${#saves[@]} -gt 0 ] || { echo "no room save to reset"; exit 0; }
    for s in "${saves[@]}"; do mv "$s" "$s.$(date +%Y%m%d-%H%M%S)"; echo "kept aside: $s.$(date +%Y%m%d-%H%M%S)"; done
    echo "room reset: run 'just room-up' (or 'just up'), and start a new file in the game"

# start the host stack, then play (the stack stays up: other players may still be in the game)
play: up
    kaeporal

# give ITEM (an item actor name, as zootr items lists it) once into PLAYER's running game, signed: for an own-world item the room cannot send
[positional-arguments]
give player item *note:
    #!/usr/bin/env bash
    set -euo pipefail
    p=$1 item=$2; shift 2
    go run ./cmd/kaeporal fix "$p" give "$item" ${1:+note} "$@"

# a one-time fix in PLAYER's running game, signed: set NAME VALUE [set ...] [when NAME=VALUE]... [note TEXT] (docs/host-fixes.md)
[positional-arguments]
fix player +args:
    #!/usr/bin/env bash
    set -euo pipefail
    p=$1; shift
    go run ./cmd/kaeporal fix "$p" once "$@"

# a fix PLAYER's kaeporal applies each time its conditions hold: set NAME VALUE when NAME=VALUE... [note TEXT]
[positional-arguments]
rule player +args:
    #!/usr/bin/env bash
    set -euo pipefail
    p=$1; shift
    go run ./cmd/kaeporal fix "$p" rule "$@"

# add game values to PLAYER's live status (just peek)
[positional-arguments]
read player +names:
    #!/usr/bin/env bash
    set -euo pipefail
    p=$1; shift
    go run ./cmd/kaeporal fix "$p" read "$@"

# PLAYER's fixes and reads in the current game
[positional-arguments]
fixes player:
    go run ./cmd/kaeporal fix "$1" list

# remove PLAYER's fix ID (a wrong one, or a rule no longer needed)
[positional-arguments]
fix-off player id:
    go run ./cmd/kaeporal fix "$1" off "$2"

# the newest N lines of PLAYER's log in their live status (0: none)
[positional-arguments]
log-lines player n:
    go run ./cmd/kaeporal fix "$1" log "$2"

# PLAYER's newest live status: map, age, the values `just read` asked for, the last kaeporal lines
peek player:
    #!/usr/bin/env bash
    set -euo pipefail
    f=host/room/logs/"$(echo '{{player}}' | tr -c 'A-Za-z0-9_.\n-' '_')"/status.json
    [ -f "$f" ] || { echo "no status from {{player}} yet"; exit 1; }
    echo "status file from $(( ($(date +%s) - $(stat -c %Y "$f")) )) s ago (any holder of the files password can post one: not proof)"
    python3 -m json.tool "$f"

# mark PLAYER's check LOCATION found in the room (an unreachable check); its item goes out as if found. An item for PLAYER themselves needs `just give` too
recover player +location:
    docker exec -i -e P={{quote(player)}} -e L={{quote(location)}} -w /opt/Archipelago kaeporal-archipelago sh -c '{ sleep 6; echo "!admin login $ADMIN_PASSWORD"; sleep 3; echo "!admin /send_location $P $L"; sleep 5; echo "/exit"; } | timeout 40 ./ArchipelagoTextClient --nogui --name "$P" --password "$ROOM_PASSWORD" --connect localhost:38281' 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -viE "^[^ ]+: !admin|^ *$|pkg_resources|UserWarning|logging initialized|Connecting|Connected|^-+$|Room Information|permission|protocol version|hint costs|has joined|has left|you are connected" | grep -vF "!admin login"
