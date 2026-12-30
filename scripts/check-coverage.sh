#!/usr/bin/env bash
set -euo pipefail

declare -A thresholds=(
  [engine]=95
  [protocol]=85
  [view]=85
  [lobby]=85
  [session]=85
  [store]=85
  [mail]=85
)

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

status=0

for pkg in engine protocol view lobby session store mail; do
  dir="internal/$pkg"
  [[ -d "$dir" ]] || continue

  non_doc=0
  while IFS= read -r -d '' file; do
    [[ "$(basename "$file")" == "doc.go" ]] || non_doc=1
  done < <(find "$dir" -maxdepth 1 -name '*.go' -print0)

  if [[ "$non_doc" -eq 0 ]]; then
    echo "skip $dir (placeholder)"
    continue
  fi

  profile="$tmpdir/$pkg.out"
  if ! test_output="$(go test "./$dir/..." -coverprofile="$profile" -count=1 2>&1)"; then
    echo "$test_output" >&2
    exit 1
  fi
  total="$(go tool cover -func="$profile" | awk '/^total:/ {gsub("%", "", $3); print $3}')"
  threshold="${thresholds[$pkg]}"

  echo "$dir: ${total}% (seuil ${threshold}%)"
  if awk -v total="$total" -v threshold="$threshold" 'BEGIN { exit !(total + 0 < threshold + 0) }'; then
    echo "FAIL: $dir coverage ${total}% < ${threshold}%" >&2
    status=1
  fi
done

exit "$status"
