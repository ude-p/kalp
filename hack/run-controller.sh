#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"
binary="$repo_root/bin/kalp"

if [[ ! -x "$binary" ]]; then
  echo "controller binary not found: $binary" >&2
  exit 1
fi

export APP_ENV=dev
exec "$binary"
