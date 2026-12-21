#!/usr/bin/env bash
# Project rules a linter does not know:
#   - no em dash character in any tracked file
#   - no AI attribution in commit messages (Co-Authored-By an AI tool, "Generated with ...")
#
# Usage: scripts/check-repo.sh [<base>]
#   <base>  also check the messages of the commits in <base>..HEAD, for example origin/main
set -euo pipefail
cd "$(dirname "$0")/.."

failed=0

# Text files only (-I skips binaries). The character is built from its UTF-8 bytes so this
# script does not contain it.
dash=$(printf '\xe2\x80\x94')
if matches=$(git grep -n -I -F "$dash" -- . ':!*.png' ':!*.svg'); then
    echo "error: em dash found; use a comma, colon, parentheses or a hyphen instead:"
    echo "$matches" | sed 's/^/  /'
    failed=1
fi

if [[ $# -gt 0 ]]; then
    base=$1
    pattern='^(co-authored-by:.*(claude|anthropic|copilot|chatgpt|openai|gemini|cursor|codex|devin|noreply@anthropic)|.*generated with .*(claude|copilot|chatgpt|cursor|codex|gemini))'
    while read -r commit; do
        if git log -1 --format=%B "$commit" | grep -Eiq "$pattern"; then
            echo "error: commit $(git log -1 --format='%h %s' "$commit") has an AI attribution line."
            echo "  Remove it with git commit --amend or an interactive rebase."
            failed=1
        fi
    done < <(git rev-list "$base..HEAD")
fi

if [[ $failed -eq 0 ]]; then
    echo "repository rules ok"
fi
exit $failed
