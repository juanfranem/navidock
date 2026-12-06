#!/usr/bin/env sh
# Claude Code PostToolUse hook: formats the file that was just edited.
# Reads the hook JSON on stdin and runs gofmt or prettier on tool_input.file_path.
# Never fails the tool call: formatting problems are left for `make lint`.

input=$(cat)
file=$(printf '%s' "$input" | sed -n 's/.*"file_path"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
# JSON-escaped Windows paths (C:\\Users\\...) -> C:/Users/...
file=$(printf '%s' "$file" | sed 's#\\\\#/#g')
[ -n "$file" ] && [ -f "$file" ] || exit 0

root=$(cd "$(dirname "$0")/.." && pwd)

case "$file" in
  *.go)
    gofmt -w "$file" 2>/dev/null
    ;;
  *.ts|*.js|*.svelte|*.json|*.css|*.html|*.md|*.yml|*.yaml)
    case "$file" in
      *web/*)
        [ -x "$root/web/node_modules/.bin/prettier" ] &&
          (cd "$root/web" && ./node_modules/.bin/prettier --write --ignore-unknown "$file" >/dev/null 2>&1)
        ;;
    esac
    ;;
esac
exit 0
