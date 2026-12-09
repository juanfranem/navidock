#!/usr/bin/env sh
# Claude Code Stop hook: keeps the autonomous milestone loop running.
# While .claude/autopilot exists, ending the turn is blocked and Claude is sent
# back to the milestone skill. Ending the turn is allowed when:
#   - .claude/autopilot does not exist (never started, maintainer paused, roadmap done), or
#   - .claude/autopilot.waiting exists (scripts/wait-maintainer.sh is running in the background), or
#   - the flag holds another session's id (scripts/autopilot-claim-hook.sh writes the
#     id of the session that started the autopilot), so other sessions are not hijacked.
# An empty flag (not claimed yet) blocks every session, as before.
# Runaway loops are capped by Claude Code itself (consecutive blocks without a tool call).

root=$(cd "$(dirname "$0")/.." && pwd)
flag="$root/.claude/autopilot"
input=$(cat)

[ -f "$flag" ] || exit 0
[ -f "$root/.claude/autopilot.waiting" ] && exit 0

owner=$(head -n 1 "$flag" | tr -d '\r\n[:space:]')
if [ -n "$owner" ]; then
	sid=$(printf '%s' "$input" | sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$sid" ] && [ "$sid" != "$owner" ] && exit 0
fi

cat <<'EOF'
{"decision":"block","reason":"Autopilot is on (.claude/autopilot exists). Do not end the turn and do not ask the maintainer anything in chat. Continue the milestone skill: run the resume check (step 0), then keep working on the current or next milestone. Decide every non-security question yourself (pick your recommendation, record it in the spec/ADR or PR). Stop only as the skill's 'Stopping the autopilot' section says: start scripts/wait-maintainer.sh in the background when everything left is blocked on needs-maintainer issues, or delete .claude/autopilot if the maintainer asked to pause, a STOP case applies or the roadmap is done; then report in Spanish."}
EOF
