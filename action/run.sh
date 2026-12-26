#!/usr/bin/env bash
set -euo pipefail
shopt -s nullglob
export LC_ALL=C

work=$(mktemp -d "$RUNNER_TEMP/quakebase-action.XXXXXX")
body="$work/body.md"
marker="<!-- quakebase: $(tr -cd 'A-Za-z0-9 _/' <<<"$GITHUB_WORKFLOW/$GITHUB_JOB") -->"

expand() {
  local IFS= pattern file
  while read -r pattern; do
    pattern=$(sed 's/^[[:space:]]*//; s/[[:space:]]*$//; s|^\./||' <<<"$pattern")
    # shellcheck disable=SC2086
    for file in $pattern; do
      printf '%s\n' "$file"
    done
  done <<<"$1"
}

find_comment() {
  gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$PR_NUMBER/comments?per_page=100" \
    --jq ".[] | select(.user.login == \"github-actions[bot]\" and (.body | startswith(\"$marker\"))) | .id" | sed -n 1p
}

post_comment() {
  if [ "$COMMENT" != true ] || [ -z "$PR_NUMBER" ]; then
    return
  fi
  local id
  if ! id=$(find_comment); then
    echo "::warning::Quakebase could not read the pull request comments. The result is in the job summary."
    return
  fi
  if [ -n "$id" ]; then
    set -- -X PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id"
  elif [ "$1" = always ]; then
    set -- "repos/$GITHUB_REPOSITORY/issues/$PR_NUMBER/comments"
  else
    return 0
  fi
  gh api "$@" -F "body=@$body" --silent ||
    echo "::warning::Quakebase could not comment. It needs pull-requests: write, which pull requests from forks do not get. The result is in the job summary."
}

migrations=$(expand "$MIGRATION")
case "$MIGRATION" in
*[*?[]*)
  if [ -z "$PR_NUMBER" ]; then
    echo "::error::A migration pattern only works on pull requests."
    exit 2
  fi
  gh api --paginate "repos/$GITHUB_REPOSITORY/pulls/$PR_NUMBER/files?per_page=100" \
    --jq '.[] | select(.status == "added") | .filename' >"$work/added"
  migrations=$(grep -Fx -f "$work/added" <<<"$migrations" || true)
  ;;
esac

printf '%s\n' "$marker" >"$body"
if [ -z "$migrations" ]; then
  echo "No new migrations to test." | tee -a "$body"
  post_comment update
  exit 0
fi

args=(--traffic "$TRAFFIC")
if [ -n "$NEW_TRAFFIC" ]; then
  args+=(--new-traffic "$NEW_TRAFFIC")
fi
set -f
# shellcheck disable=SC2206
args+=($FLAGS)
set +f
while read -r file; do
  if [ -n "$file" ] && ! grep -Fxq -- "$file" <<<"$migrations"; then
    args+=(--setup "$file")
  fi
done <<<"$(expand "$SETUP")"

status=0
while read -r file; do
  rm -f "$work/summary.md"
  code=0
  "$QUAKEBASE" run "${args[@]}" --migration "$file" --summary "$work/summary.md" </dev/null || code=$?
  if [ -f "$work/summary.md" ]; then
    cat "$work/summary.md" >>"$body"
  else
    # shellcheck disable=SC2016
    printf '### ⚠️ Quakebase could not test `%s`\n\nThe job log has the reason.\n' "${file//\`/}" >>"$body"
  fi
  printf '\n' >>"$body"
  if [ "$code" -gt "$status" ]; then
    status=$code
  fi
  args+=(--setup "$file")
done <<<"$migrations"

cat "$body" >>"$GITHUB_STEP_SUMMARY"
post_comment always
exit "$status"
