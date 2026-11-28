compose := "docker compose -f host/site/compose.yaml"
room_port := "38281"
files_port := "38282"

default:
    @just --list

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

# serve /kaeporal-probe on both ports until Ctrl+C
probe-serve:
    #!/usr/bin/env bash
    set -euo pipefail
    dir=$(mktemp -d)
    trap 'kill 0; rm -rf "$dir"' EXIT
    echo "kaeporal probe" > "$dir/kaeporal-probe"
    python3 -I -m http.server {{room_port}} --bind 127.0.0.1 --directory "$dir" &
    python3 -I -m http.server {{files_port}} --bind 127.0.0.1 --directory "$dir" &
    echo "serving /kaeporal-probe on {{room_port}} and {{files_port}}: run 'just probe-check <room host> <files host>' in another shell"
    wait

# fetch /kaeporal-probe through both routes (probe-serve running)
probe-check room_host files_host:
    #!/usr/bin/env bash
    set -uo pipefail
    ok=1
    for h in {{room_host}} {{files_host}}; do
        if body=$(curl -fsS --max-time 15 "https://$h/kaeporal-probe"); then
            [ "$body" = "kaeporal probe" ] && echo "ok    $h" || { echo "wrong $h: $body"; ok=0; }
        else
            echo "FAIL  $h"; ok=0
        fi
    done
    [ $ok = 1 ]
