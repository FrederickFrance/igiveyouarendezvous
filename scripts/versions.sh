#!/bin/sh
# Watches the versions Dependabot does not see: the Go of go.mod, which every
# workflow builds with, the golangci-lint pinned in ci.yml, and the new major
# versions of the modules go.mod requires directly. A new major version is a
# module of another name (go.yaml.in/yaml/v4 after go.yaml.in/yaml/v3),
# which Dependabot never offers, and which "go get -u" never takes. When a
# newer one is out, it opens one issue, or updates the one already open;
# when all is up to date again, it closes it. News never fails the run.
#
#   scripts/versions.sh             # in the Versions workflow, with GH_TOKEN
#   DRY_RUN=1 scripts/versions.sh   # prints what it would do
#
# GO_LATEST and LINT_LATEST, when set, stand for the latest releases, and
# MODULE_PROXY for the Go module proxy (https://proxy.golang.org), so the
# script can be tried without the network.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
title="Versions to raise"

go_have=$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' "$root/go.mod")
lint_have=$(sed -n 's/^ *version: \(v[0-9][0-9.]*\).*/\1/p' "$root/.github/workflows/ci.yml")

if [ -z "$go_have" ] || [ -z "$lint_have" ]; then
  echo "cannot read the versions in use: go '$go_have', golangci-lint '$lint_have'" >&2
  exit 1 # the files changed shape: this script must follow
fi

go_last=${GO_LATEST:-$(curl -fsSL 'https://go.dev/dl/?mode=json' |
  jq -r '[.[] | select(.stable)][0].version' | sed 's/^go//')}
lint_last=${LINT_LATEST:-$(gh release view --repo golangci/golangci-lint --json tagName -q .tagName)}

body=""
if [ "$go_have" != "$go_last" ]; then
  body="$body- Go: $go_have in go.mod, $go_last released. Raise the go line of go.mod; every workflow follows it.
"
fi
if [ "$lint_have" != "$lint_last" ]; then
  body="$body- golangci-lint: $lint_have in .github/workflows/ci.yml, $lint_last released. Raise the version of the lint job.
"
fi

echo "Go $go_have (latest $go_last), golangci-lint $lint_have (latest $lint_last)"

# The modules go.mod requires directly, one "path version" a line: those of
# the require block and of the require lines, but not the indirect ones.
requires=$(awk '
  /^require \($/ { inside = 1; next }
  inside && /^\)/ { inside = 0; next }
  /\/\/ indirect/ { next }
  inside { print $1, $2 }
  /^require [^(]/ { print $2, $3 }
' "$root/go.mod")

proxy=${MODULE_PROXY:-https://proxy.golang.org}

# The newer major versions of each: the same path ending in /vN+1, then
# /vN+2 while there is one, where the path of version 1 (or 0) has no such
# ending. The proxy lists the versions of a module; only the releases count,
# not the previews (v4.0.0-rc.1).
majors=$(printf '%s\n' "$requires" | while read -r path version; do
  [ -n "$path" ] || continue

  base=$path
  major=1
  last=${path##*/}
  # Each pattern opens with its parenthesis: without it, the bash 3.2 of
  # macOS takes the one that closes it for the end of $( ) and cannot read
  # the script.
  case $last in
    (v[0-9]*)
      case ${last#v} in
        (*[!0-9]*) ;; # a name that starts with v and a digit, not a version
        (*) base=${path%/*} major=${last#v} ;;
      esac
      ;;
  esac

  found=""
  release=""
  n=$((major + 1))
  while [ "$n" -le $((major + 20)) ]; do
    next=$base/v$n
    # The proxy writes a capital letter as ! and the small one.
    escaped=$(printf '%s' "$next" | sed 's/[[:upper:]]/!&/g' | tr '[:upper:]' '[:lower:]')
    latest=$(curl -fsS "$proxy/$escaped/@v/list" 2>/dev/null | grep -v -- - | sort -V | tail -n 1 || true)
    [ -n "$latest" ] || break
    found=$next
    release=$latest
    n=$((n + 1))
  done

  if [ -n "$found" ]; then
    echo "- $path: $version in go.mod, $found $release released. A new major version changes the import path and may change the behaviour: raise it by hand, after reading its release notes."
  fi
done)

if [ -n "$majors" ]; then
  body="$body$majors
"
  echo "New major versions:"
  echo "$majors"
else
  echo "No new major version of the modules go.mod requires"
fi

open=""
if [ -z "${DRY_RUN:-}" ]; then
  open=$(gh issue list --state open --search "in:title \"$title\"" --json number,title \
    -q ".[] | select(.title == \"$title\") | .number" | head -n 1)
fi

run() {
  if [ -n "${DRY_RUN:-}" ]; then
    echo "would run: $*"
  else
    "$@"
  fi
}

if [ -n "$body" ]; then
  body="Newer releases than the ones in use, seen on $(date -u +%Y-%m-%d):

$body
Opened by the Versions workflow (scripts/versions.sh), which closes this issue once all is up to date."
  if [ -n "$open" ]; then
    run gh issue edit "$open" --body "$body"
  else
    run gh issue create --title "$title" --body "$body"
  fi
elif [ -n "$open" ]; then
  run gh issue close "$open" --comment "All up to date: Go $go_have, golangci-lint $lint_have, and no new major version of the modules go.mod requires."
fi
