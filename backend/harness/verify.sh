#!/usr/bin/env bash
# Checks the backend the way CI does, plus the SRS rule table in .spec/rules.tsv.
#
#   ./harness/verify.sh                  everything; starts PostgreSQL and Redis in Docker
#   ./harness/verify.sh --ticket BE-07   everything, and every rule of that ticket must be done
#   ./harness/verify.sh --quick          format, lints and rule table only; no API tests, no Docker
#
# Needs Bash, Rust and (unless --quick) Docker. Also tests the mock API when Node is installed. Logs go to target/harness/.
# Exits 0 only when every step passed, 1 when one failed, 64 for a wrong option.
set -uo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit 1

usage() {
  sed -n '2,9s/^# \{0,1\}//p' harness/verify.sh
}

quick=false
ticket=""
while [ $# -gt 0 ]; do
  case "$1" in
    --quick) quick=true; shift ;;
    --ticket)
      ticket="${2:-}"
      [ -n "$ticket" ] || { echo "--ticket needs a ticket, e.g. BE-07" >&2; exit 64; }
      shift 2
      ;;
    -h | --help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 64 ;;
  esac
done

if $quick && [ -n "$ticket" ]; then
  echo "--ticket needs the full run, so it can't be combined with --quick" >&2
  exit 64
fi

# Always the local containers, never the DATABASE_URL of the shell. Same values as CI: test-only.
export APP_ENV=testing
export APP_KEY="base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
export DB_CONNECTION=postgres
export DATABASE_URL="postgres://postgres@127.0.0.1:${FORWARD_DB_PORT:-5432}/laravel"
export REDIS_URL="redis://127.0.0.1:${FORWARD_REDIS_PORT:-6379}"
export JWT_SECRET=ci-test-jwt-secret-not-for-production
export BCRYPT_ROUNDS=4
unset SPEC_TICKET
[ -z "$ticket" ] || export SPEC_TICKET="$ticket"

logs="target/harness/$(date +%Y%m%d-%H%M%S)-$$"
mkdir -p "$logs" || exit 1
failed=0

step() {
  local name="$1" started=$SECONDS
  shift
  if "$@" >"$logs/$name.log" 2>&1; then
    printf 'PASS  %-9s %4ss\n' "$name" "$((SECONDS - started))"
  else
    failed=1
    printf 'FAIL  %-9s %4ss  %s\n' "$name" "$((SECONDS - started))" "$logs/$name.log"
    tail -n 30 "$logs/$name.log" | sed 's/^/      /'
    return 1
  fi
}

# `cargo test` also succeeds when it runs nothing, so require at least one passed test.
run_tests() {
  cargo test "$@" 2>&1 | tee "$logs/output.txt"
  [ "${PIPESTATUS[0]}" -eq 0 ] || return 1
  grep -Eq '^test result: ok\. [1-9][0-9]* passed' "$logs/output.txt" || { echo "No test ran."; return 1; }
}

step format cargo fmt --check
step clippy cargo clippy --all-targets -- -D warnings
if command -v node >/dev/null; then
  step mock node --test port/mock/server.test.mjs
else
  echo "SKIP  mock       Node isn't installed"
fi

if $quick; then
  step rules run_tests --test spec
elif step services docker compose -f ../compose.local.yml up -d --wait postgres redis; then
  step tests run_tests
else
  echo "SKIP  tests      PostgreSQL and Redis are not running"
fi

awk -F '\t' 'NR > 1 { count[$4]++ } END {
  printf "Rules: %d done, %d partial, %d in conflict, %d to do, %d outside the backend\n",
    count["done"], count["partial"], count["conflict"], count["todo"], count["outside"]
}' .spec/rules.tsv

if [ "$failed" -ne 0 ]; then
  echo "Result: FAILED"
  exit 1
elif $quick; then
  echo "Result: passed, but the API tests did not run (--quick)"
else
  echo "Result: passed"
fi
