#!/bin/sh
# The deep run of the tests: the comparisons with an exhaustive search and
# the walks over random problems, on many more problems than an ordinary
# run, and on other ones every week. Each of those tests draws its problems
# from seeds (planning.DeepSeeds): DEEP_SEEDS of them, from DEEP_FROM, which
# this script takes from the week of the year so that a week never plays the
# problems of the week before. A failure names its seed, and the command
# printed below plays that one again.
#
# The run is cut into parts, which the Deep workflow plays side by side on
# as many machines: part i of n draws the i-th n-th of the seeds, so that
# the parts together draw the problems one run would. Each part leaves what
# it found in a directory, and the report reads them all.
#
# When it fails, it opens one issue, or updates the one already open; when
# it passes again, it closes it. It fails on defects only: a schedule that
# breaks a rule, a bound some schedule beats, a schedule refused when the
# search resumes from it — and on a part that runs out of time or does not
# report, of which it names the tests still running. Two things are counted
# and shown in the summary of the run, and fail nothing: a best schedule the
# search does not find, out of thousands of problems, which is a miss of a
# heuristic; and a problem whose exhaustive search is given up after
# DEEP_LIMIT (planning.DeepLimit), one in a thousand having schedules by
# thousands of millions.
#
#   scripts/deep.sh                    # everything in one part, then the report
#   DRY_RUN=1 scripts/deep.sh          # the same, printing what it would do with the issue
#   DEEP_SEEDS=50 DRY_RUN=1 scripts/deep.sh
#   DEEP_PART=0 DEEP_PARTS=4 DEEP_OUT=dir scripts/deep.sh run     # one part, as a job of the workflow
#   DEEP_OUT=dir scripts/deep.sh report                           # the report of the parts under dir
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
title="Deep tests failed"
mode=${1:-all}

week=$(date -u +%G%V) # such as 202647
seeds=${DEEP_SEEDS:-2000}
from=${DEEP_FROM:-$(( (week % 1000) * 100000 ))}
limit=${DEEP_LIMIT:-5m}
timeout=${DEEP_TIMEOUT:-300m}

# run_part <part> <parts> <dir> plays one part of the run, and leaves in
# <dir>/part-<part> its status, the tests that failed, those still running
# when the time was up, the best schedules missed and the problems given up.
run_part() {
  part=$1
  parts=$2
  dir=$3/part-$part

  per=$((seeds / parts))
  first=$((from + part * per))
  count=$per
  if [ "$part" -eq $((parts - 1)) ]; then
    count=$((seeds - per * (parts - 1))) # the last part takes what a division leaves
  fi

  mkdir -p "$dir"
  : >"$dir/misses"
  : >"$dir/toolarge"
  echo "$parts" >"$dir/parts"
  echo "$seeds" >"$dir/seeds"
  echo "$from" >"$dir/from"
  echo "$limit" >"$dir/limit"
  echo "$timeout" >"$dir/timeout"

  echo "Deep run, part $((part + 1)) of $parts: $count problems per test, from seed $first (week $week)"

  status=0
  (cd "$root" && DEEP_SEEDS=$count DEEP_FROM=$first DEEP_LIMIT=$limit \
    DEEP_MISSES=$dir/misses DEEP_TOO_LARGE=$dir/toolarge \
    go test -count=1 -timeout "$timeout" ./...) >"$dir/log" 2>&1 || status=$?

  # The failures, and nothing of the thousands of subtests that passed.
  grep -v -e '^=== ' -e '--- PASS' -e '^PASS$' "$dir/log" | tail -n 200 || true

  grep -o -e '--- FAIL: [^ ]*' "$dir/log" | sed 's/--- FAIL: //' | sort -u >"$dir/failed" || true

  # Out of time, go test panics and names the tests that were still running.
  sed -n '/^panic: test timed out/,/^$/p' "$dir/log" |
    grep -e '^panic: test timed out' -e '^[[:space:]]*Test' | sed 's/^[[:space:]]*//' >"$dir/timedout" || true

  rm -f "$dir/log"
  echo "$status" >"$dir/status" # last: a part without it did not finish

  return "$status"
}

# every <name> prints the file <name> of every part that reported.
every() {
  find "$out" -type f -name "$1" -exec cat {} +
}

# report reads the parts under $out, prints and summarises what they found,
# and opens, updates or closes the issue.
report() {
  reported=$(find "$out" -type f -name status | wc -l | tr -d ' ')
  if [ "$reported" -eq 0 ]; then
    echo "No part of the deep run reported under $out." >&2
    parts=0
  else
    # tail reads to the end, where head would leave find writing to nobody.
    parts=$(every parts | sort -n | tail -n 1)
    seeds=$(every seeds | sort -n | tail -n 1)
    from=$(every from | sort -n -r | tail -n 1)
    limit=$(every limit | sort -u | tail -n 1)
    timeout=$(every timeout | sort -u | tail -n 1)
  fi

  absent=$((parts - reported))
  in=""
  if [ "$parts" -gt 1 ]; then
    in=", in $parts parts"
  fi
  bad=$(every status | grep -v -c '^0$' || true)
  failed=$(every failed | sort -u | head -n 30)
  outoftime=$(every timedout | grep -c '^panic' || true)
  timedout=$(every timedout | grep -v '^panic' | sort -u | head -n 30 || true)
  missed=$(every misses | wc -l | tr -d ' ')
  toolarge=$(every toolarge | wc -l | tr -d ' ')

  report="Best schedules missed by the search: $missed, out of $seeds problems per comparison with an exhaustive search."
  if [ "$toolarge" -gt 0 ]; then
    report="$report Problems too large for the exhaustive search, given up after $limit each: $toolarge."
  fi

  echo "$report"
  every misses | sort | cut -c1-300 | head -n 50
  every toolarge | sort | head -n 50
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    {
      echo "### Deep run, week $week"
      echo
      echo "$report"
      echo
      echo '```'
      every misses | sort | cut -c1-300 | head -n 50
      every toolarge | sort | sed 's/$/: too large for the exhaustive search/' | head -n 50
      echo '```'
    } >>"$GITHUB_STEP_SUMMARY"
  fi

  open=""
  if [ -z "${DRY_RUN:-}" ]; then
    open=$(gh issue list --state open --search "in:title \"$title\"" --json number,title \
      -q ".[] | select(.title == \"$title\") | .number" | head -n 1)
  fi

  if [ "$bad" -ne 0 ] || [ "$absent" -ne 0 ] || [ "$reported" -eq 0 ]; then
    why=""
    if [ -n "$failed" ]; then
      why="$why
Failing:

\`\`\`
$failed
\`\`\`
"
    fi
    if [ "$outoftime" -ne 0 ]; then
      why="$why
Out of time: go test stops a part after $timeout, and these tests were still running.

\`\`\`
$timedout
\`\`\`
"
    fi
    if [ "$reported" -eq 0 ]; then
      why="$why
No part of the run reported: cancelled, or stopped by the runner.
"
    elif [ "$absent" -ne 0 ]; then
      why="$why
Parts of the run that did not report, cancelled or stopped by the runner: $absent of $parts.
"
    fi
    if [ -z "$why" ]; then
      why="
No test is named as failing: the output of the run tells what stopped it.
"
    fi

    body="The deep run of $(date -u +%Y-%m-%d) failed: $seeds problems per test, from seed $from$in.
$why
To play one again, with the seed its message names:

\`\`\`sh
DEEP_FROM=<seed> DEEP_SEEDS=1 go test -run '<the test>' ./planning/
\`\`\`

The whole output is in the run of the Deep workflow. $report

Opened by scripts/deep.sh, which closes this issue once a deep run passes."
    if [ -n "$open" ]; then
      run gh issue edit "$open" --body "$body"
    else
      run gh issue create --title "$title" --body "$body"
    fi

    return 1
  fi

  if [ -n "$open" ]; then
    run gh issue close "$open" --comment "The deep run of $(date -u +%Y-%m-%d) passed: $seeds problems per test, from seed $from. $report"
  fi

  echo "Deep run passed."
}

run() {
  if [ -n "${DRY_RUN:-}" ]; then
    echo "would run: $*"
  else
    "$@"
  fi
}

case $mode in
(run)
  run_part "${DEEP_PART:-0}" "${DEEP_PARTS:-1}" "${DEEP_OUT:?DEEP_OUT: the directory the part leaves its results in}"
  ;;
(report)
  out=${DEEP_OUT:?DEEP_OUT: the directory of the parts}
  mkdir -p "$out" # no part left anything: the report says so
  report
  ;;
(all)
  out=$(mktemp -d)
  run_part 0 1 "$out" || true # the report tells, and fails
  status=0
  report || status=$?
  rm -rf "$out"
  exit "$status"
  ;;
(*)
  echo "usage: $0 [run|report]" >&2
  exit 2
  ;;
esac
