#!/usr/bin/env sh
# Waits until the maintainer answers one of the given GitHub issues, then exits.
# Run it in the background (Bash run_in_background) when every remaining
# milestone is blocked on a needs-maintainer issue: when it exits, Claude is
# woken up and the milestone resume check picks up the answer.
#
# Usage: scripts/wait-maintainer.sh <issue> [<issue>...]
# An "answer" is any new comment or the issue being closed after this script starts.
# Polls every 5 minutes; gives up after 24 hours.

set -u
[ "$#" -gt 0 ] || { echo "usage: $0 <issue>..." >&2; exit 2; }

root=$(cd "$(dirname "$0")/.." && pwd)
waiting="$root/.claude/autopilot.waiting"
echo "$*" >"$waiting"
trap 'rm -f "$waiting"' EXIT INT TERM

state() { gh issue view "$1" --json state,comments --jq '"\(.state) \(.comments | length)"' 2>/dev/null; }

baseline=""
for i in "$@"; do baseline="$baseline $i:$(state "$i" | tr ' ' '_')"; done

deadline=$(( $(date +%s) + 24 * 3600 ))
while [ "$(date +%s)" -lt "$deadline" ]; do
  sleep 300
  for i in "$@"; do
    now="$i:$(state "$i" | tr ' ' '_')"
    case "$baseline " in
      *" $now "*) ;; # unchanged (or gh failed the same way)
      *) case "$now" in
           "$i:") ;; # gh failed this time; keep waiting
           *) echo "Issue #$i changed ($now): the maintainer answered."; exit 0 ;;
         esac ;;
    esac
  done
done
echo "No answer after 24 hours on: $*"
exit 1
