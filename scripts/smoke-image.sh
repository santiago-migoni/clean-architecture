#!/usr/bin/env bash
# Runs an example's api image and checks it answers over HTTP, keeping its data in a volume across a restart.
# Usage: scripts/smoke-image.sh <image> <container-port>
set -euo pipefail
image=$1 port=$2
name="smoke-${image//[^a-zA-Z0-9]/-}" volume="$name-data"
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; docker volume rm "$volume" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup

start() {
  docker run -d --name "$name" -e DB_PATH=/data/shop.db -e PORT="$port" -p "127.0.0.1::$port" -v "$volume:/data" "$image" >/dev/null
  host_port=$(docker port "$name" "$port/tcp" | head -1 | sed 's/.*://')
  for _ in $(seq 1 60); do
    curl -s -o /dev/null "http://127.0.0.1:$host_port/customers/ghost" && return 0
    sleep 0.5
  done
  docker logs "$name"; echo "the container did not answer"; exit 1
}

start
status=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$host_port/customers/ghost")
[ "$status" = 404 ] || { docker logs "$name"; echo "GET /customers/ghost answered $status, not 404"; exit 1; }
echo "ok GET /customers/ghost -> 404"

id=$(curl -sf -H 'Content-Type: application/json' -d '{"name":"Ada","email":"ada@example.com"}' "http://127.0.0.1:$host_port/customers" | sed -E 's/.*"customerId":"([^"]+)".*/\1/')
docker rm -f "$name" >/dev/null
start # same volume: the customer survives the restart
status=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$host_port/customers/$id")
[ "$status" = 200 ] || { docker logs "$name"; echo "after a restart, GET /customers/$id answered $status, not 200"; exit 1; }
echo "ok the data in /data survives a restart"

# A wrong setting stops the container before it serves anything.
if docker run --rm -e PORT=nope "$image" >/dev/null 2>&1; then echo "PORT=nope did not stop the container"; exit 1; fi
echo "ok PORT=nope stops the container"
