#!/bin/sh
# Creates env.local with random secrets. Never overwrites an existing one.
set -eu
cd "$(dirname "$0")/.."

if [ -f env.local ]; then
  echo "env.local already exists, leaving it as is"
  exit 0
fi

umask 077
while IFS= read -r line; do
  case "$line" in
    AUTH_SECRET= | AUTHENTIK_SECRET_KEY= | AUTHENTIK_BOOTSTRAP_PASSWORD=)
      echo "$line$(openssl rand -hex 32)" ;;
    *) echo "$line" ;;
  esac
done < env.example > env.local
echo "env.local created"
