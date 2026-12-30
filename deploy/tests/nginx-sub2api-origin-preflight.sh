#!/bin/sh
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
template="$repo_root/deploy/nginx/sub2api-origin"

usage() {
  cat >&2 <<'EOF'
Usage:
  nginx-sub2api-origin-preflight.sh --static
  nginx-sub2api-origin-preflight.sh --dirs WORKER_USER CLIENT_TEMP_DIR PROXY_TEMP_DIR

The second form is read-only and must be run against the real nginx worker
user and already-created directories. It never creates, chmods, chowns, or
otherwise changes deployment paths.
EOF
  exit 2
}

static_check() {
  [ -r "$template" ] || { echo "missing $template" >&2; exit 1; }
  count=$(grep -Ec '^[[:space:]]*client_body_temp_path[[:space:]]+/var/cache/nginx-sub2api/client_temp;[[:space:]]*$' "$template")
  [ "$count" -eq 1 ] || { echo "expected one site client_body_temp_path" >&2; exit 1; }
  count=$(grep -Ec '^[[:space:]]*proxy_temp_path[[:space:]]+/var/cache/nginx-sub2api/proxy_temp;[[:space:]]*$' "$template")
  [ "$count" -eq 1 ] || { echo "expected one site proxy_temp_path" >&2; exit 1; }
  grep -Eq '^[[:space:]]*client_max_body_size[[:space:]]+256m;' "$template"
  grep -Eq '^[[:space:]]*proxy_read_timeout[[:space:]]+3600s;' "$template"
  grep -Eq '^[[:space:]]*proxy_send_timeout[[:space:]]+3600s;' "$template"
  grep -Eq '^[[:space:]]*include[[:space:]]+/etc/nginx/snippets/sub2api-backend-locations\.conf;' "$template"
  grep -Eq '^[[:space:]]*include[[:space:]]+/etc/nginx/snippets/sub2api-spa\.conf;' "$template"
  echo "nginx origin template static check passed"
}

[ "$#" -gt 0 ] || usage
case "$1" in
  --static)
    [ "$#" -eq 1 ] || usage
    static_check
    ;;
  --dirs)
    [ "$#" -eq 4 ] || usage
    worker_user=$2
    client_temp=$3
    proxy_temp=$4
    worker_uid=$(id -u "$worker_user")
    current_uid=$(id -u)
    check_dir() {
      path=$1
      [ -d "$path" ] || { echo "$path is missing" >&2; exit 1; }
      if [ "$current_uid" = 0 ]; then
        command -v runuser >/dev/null 2>&1 || { echo "runuser is required when checking another worker user" >&2; exit 1; }
        runuser -u "$worker_user" -- test -r "$path"
        runuser -u "$worker_user" -- test -w "$path"
        runuser -u "$worker_user" -- test -x "$path"
      elif [ "$current_uid" = "$worker_uid" ]; then
        [ -r "$path" ] && [ -w "$path" ] && [ -x "$path" ] || { echo "$path is not usable by $worker_user" >&2; exit 1; }
      else
        echo "run as root or as nginx worker user $worker_user" >&2
        exit 1
      fi
    }
    check_dir "$client_temp"
    check_dir "$proxy_temp"
    echo "nginx origin temp directories are readable and writable by worker user $worker_user"
    ;;
  *) usage ;;
esac
