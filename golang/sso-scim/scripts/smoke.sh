#!/bin/sh
# Goes the whole way: sign up, verify the email, sign in, get a token, call the API with it and without it.
set -eu
AUTH=${AUTH_BASE_URL:-http://localhost:3000}
API=${API_URL:-http://localhost:4000}
MAIL=${MAIL_URL:-http://localhost:8025}
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

expect() {
  if [ "$2" != "$3" ]; then
    echo "FAIL $1: expected $2, got $3"
    exit 1
  fi
  echo "ok   $1: $3"
}
status() { curl -s -o /dev/null -w '%{http_code}' "$@"; }

EMAIL="user-$(openssl rand -hex 4)@example.com"
PASSWORD=$(openssl rand -hex 16)
BODY=$(printf '{"name":"Test User","email":"%s","password":"%s"}' "$EMAIL" "$PASSWORD")

post() { status -b "$JAR" -c "$JAR" -H 'Content-Type: application/json' -H "Origin: $AUTH" -d "$BODY" "$AUTH/api/auth/$1"; }

CODE=$(post sign-up/email)
expect "sign up" 200 "$CODE"
CODE=$(post sign-in/email)
expect "sign in before the email is verified" 403 "$CODE"

# the letter is sent in the background
LINK=
for _ in 1 2 3 4 5 6 7 8 9 10; do
  LINK=$(curl -s -G --data-urlencode "query=to:$EMAIL" "$MAIL/view/latest.txt" | grep -o "$AUTH/api/auth/verify-email[^[:space:]]*" || true)
  [ -n "$LINK" ] && break
  sleep 0.5
done
[ -n "$LINK" ] || { echo "FAIL no letter in Mailpit"; exit 1; }

CODE=$(status "$LINK")
expect "link from the letter" 302 "$CODE"
CODE=$(post sign-in/email)
expect "sign in" 200 "$CODE"

TOKEN=$(curl -s -b "$JAR" "$AUTH/api/auth/token" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
[ -n "$TOKEN" ] || { echo "FAIL no token"; exit 1; }

expect "API without a token" 401 "$(status "$API/v1/me")"
expect "API with a broken token" 401 "$(status -H "Authorization: Bearer ${TOKEN%????}AAAA" "$API/v1/me")"
expect "API with a token" 200 "$(status -H "Authorization: Bearer $TOKEN" "$API/v1/me")"
curl -s -H "Authorization: Bearer $TOKEN" "$API/v1/me"
