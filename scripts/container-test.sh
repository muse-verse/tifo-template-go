#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Kaio Cunha
# SPDX-License-Identifier: MIT-0
set -euo pipefail
image=${1:?Pass the locally built image name}
container=$(docker run -d --read-only --cap-drop ALL --security-opt no-new-privileges -p 127.0.0.1::8080 "$image")
cleanup() {
  docker rm -f "$container" >/dev/null
}
trap cleanup EXIT
user=$(docker inspect --format '{{.Config.User}}' "$container")
case "$user" in
  ''|0|0:*|root|root:*) echo 'The image must use a non-root user.' >&2; exit 1 ;;
esac
ready=false
deadline=$((SECONDS + 15))
while (( SECONDS < deadline )); do
  if ! IFS= read -r -t "$((deadline - SECONDS))" line; then
    break
  fi
  if [[ "$line" == *'"msg":"listening"'* ]]; then
    ready=true
    break
  fi
done < <(docker logs --follow "$container" 2>&1)
if [[ "$ready" != true ]]; then
  docker logs "$container" >&2
  echo 'The container did not start within 15 seconds.' >&2
  exit 1
fi
address=$(docker port "$container" 8080/tcp)
for endpoint in healthz readyz; do
  response=$(curl --fail --silent --show-error --max-time 5 "http://$address/$endpoint")
  test "$response" = ok
  printf 'PASS: /%s returns ok\n' "$endpoint"
done
docker stop --time 15 "$container" >/dev/null
test "$(docker inspect --format '{{.State.ExitCode}}' "$container")" = 0
printf 'PASS: non-root container, read-only root filesystem, and graceful SIGTERM exit\n'
