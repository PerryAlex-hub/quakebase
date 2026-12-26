#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/repo/db"
cd "$work/repo"
touch db/1_old.sql db/2_new.sql "db/3 new.sql" seed.sql traffic.sql

cat >"$work/bin/quakebase" <<'STUB'
#!/usr/bin/env bash
echo "quakebase $*" >>"$LOG"
[ "$RESULT" = 2 ] || echo "report" >"${!#}"
exit "$RESULT"
STUB
cat >"$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
case "$*" in
*/files*) printf '%s' "$ADDED" ;;
*PATCH* | *"body=@"*) echo "gh $*" >>"$LOG"; [ "$CAN_COMMENT" = yes ] ;;
*) printf '%s' "$EXISTING" ;;
esac
STUB
chmod +x "$work/bin/"*

check() {
  local name=$1 want_code=$2 want=$3 code=0
  shift 3
  : >"$work/log"
  env PATH="$work/bin:$PATH" LOG="$work/log" QUAKEBASE="$work/bin/quakebase" RUNNER_TEMP="$work" \
    GITHUB_WORKFLOW=CI GITHUB_JOB=test GITHUB_REPOSITORY=me/app GITHUB_STEP_SUMMARY="$work/summary" \
    PR_NUMBER=7 MIGRATION='db/*.sql' SETUP=$'./db/*.sql\nseed.sql' TRAFFIC=traffic.sql NEW_TRAFFIC='' \
    FLAGS='--users 5' COMMENT=true RESULT=0 CAN_COMMENT=yes EXISTING='' ADDED=$'db/2_new.sql\ndb/3 new.sql' \
    "$@" bash "$here/run.sh" >"$work/out" 2>&1 || code=$?
  sed -E 's/ --summary [^ ]+//; s/ -F body=.*//' "$work/log" >"$work/got"
  if [ "$code" != "$want_code" ] || [ "$(cat "$work/got")" != "$want" ]; then
    printf 'FAIL: %s\nexit %s, want %s\n--- got\n%s\n--- want\n%s\n--- output\n%s\n' \
      "$name" "$code" "$want_code" "$(cat "$work/got")" "$want" "$(cat "$work/out")"
    exit 1
  fi
  echo "ok: $name"
}

base='quakebase run --traffic traffic.sql --users 5 --setup db/1_old.sql --setup seed.sql'
runs="$base --migration db/2_new.sql
$base --setup db/2_new.sql --migration db/3 new.sql"
post='gh api repos/me/app/issues/7/comments'

check "tests each new migration in order" 0 "$runs
$post"
check "reports problems" 1 "$runs
$post" RESULT=1
check "reports a test that could not run" 2 "$runs
$post" RESULT=2
check "updates its old comment" 0 "$runs
gh api -X PATCH repos/me/app/issues/comments/99" EXISTING=99
check "passes when it is not allowed to comment" 0 "$runs
$post" CAN_COMMENT=no
check "stays quiet without new migrations" 0 "" ADDED=
check "tests an exact file outside pull requests" 0 \
  "quakebase run --traffic traffic.sql --users 5 --setup seed.sql --migration db/1_old.sql" \
  PR_NUMBER= MIGRATION=db/1_old.sql SETUP=seed.sql
check "needs a pull request for patterns" 2 "" PR_NUMBER=
