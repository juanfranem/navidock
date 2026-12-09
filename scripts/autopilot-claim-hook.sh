#!/usr/bin/env sh
# Claude Code PostToolUse hook (Bash): binds a new, empty .claude/autopilot flag
# to the session that just created it, by writing that session's id into it.
# The milestone skill creates the flag with `: > .claude/autopilot`, so the first
# Bash call to finish afterwards is the one that created it. The Stop hook then
# keeps only that session going; other sessions in the same checkout can stop.

root=$(cd "$(dirname "$0")/.." && pwd)
flag="$root/.claude/autopilot"
input=$(cat)

[ -f "$flag" ] || exit 0
[ -s "$flag" ] && exit 0 # already claimed
# Only a flag created just now: an old empty one (from before this hook) is not
# handed to whichever session happens to run Bash next.
[ -n "$(find "$flag" -mmin -2 2>/dev/null)" ] || exit 0

sid=$(printf '%s' "$input" | sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
[ -n "$sid" ] && printf '%s\n' "$sid" >"$flag"
exit 0
