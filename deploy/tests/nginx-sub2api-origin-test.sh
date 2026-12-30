#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/../.."
check=deploy/tests/nginx-sub2api-origin-preflight.sh
/bin/sh "$check" --static

# Exercise the Linux worker permission check without touching a system path.
if [ "$(id -u)" != 0 ]; then
  prefix=$(mktemp -d "${TMPDIR:-/tmp}/sub2api-permissions.XXXXXX")
  trap 'rmdir "$prefix/client" "$prefix/proxy" "$prefix"' EXIT
  mkdir "$prefix/client" "$prefix/proxy"
  worker=$(id -un)
  /bin/sh "$check" --dirs "$worker" "$prefix/client" "$prefix/proxy"
  chmod 555 "$prefix/proxy"
  if /bin/sh "$check" --dirs "$worker" "$prefix/client" "$prefix/proxy"; then
    echo "preflight accepted an unwritable proxy_temp" >&2
    exit 1
  fi
fi

python3 deploy/tests/nginx_origin_smoke.py
