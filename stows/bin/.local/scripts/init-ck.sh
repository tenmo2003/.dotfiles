#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat <<USAGE
Usage: init-ck [PATH]

  (no PATH)  install ClaudeKit into your home directory (~/.claude, ~/CLAUDE.md)
  PATH       install ClaudeKit into the project at PATH (.claude, docs, plans, .gitignore)
USAGE
}

case "${1:-}" in
    -h|--help) usage; exit 0 ;;
esac

if (( $# > 1 )); then
    usage >&2
    exit 1
fi

kit=~/claudekit-engineer

if (( $# == 1 )); then
    mode=project
    if [[ ! -d "$1" ]]; then
        echo "init-ck: '$1' is not a directory" >&2
        exit 1
    fi
    target=$(cd "$1" && pwd -P)
else
    mode=home
    target=$(cd "$HOME" && pwd -P)
fi

if [[ "$target" == "$(cd "$kit" && pwd -P)" ]]; then
    echo "init-ck: refusing to run inside the kit repo itself" >&2
    exit 1
fi

# runtime data and archives from the kit's own sessions don't belong in a new install
excludes=(session-state command-archive hooks/.logs .env)
# home settings.json is written below, merged with the user's own
[[ "$mode" == home ]] && excludes+=(settings.json)

if command -v rsync >/dev/null; then
    rsync -a "${excludes[@]/#/--exclude=/}" "$kit/claude/" "$target/.claude/"
else
    echo "init-ck: rsync not found, falling back to tar" >&2
    mkdir -p "$target/.claude"
    tar -C "$kit/claude" "${excludes[@]/#/--exclude=./}" -cf - . | tar -C "$target/.claude" -xf -
fi

if [[ "$mode" == home ]]; then
    # $CLAUDE_PROJECT_DIR is whatever project is open, so global hooks must point at $HOME.
    # Only hooks and statusLine come from the kit; the user's permissions, plugins etc. stay.
    node - "$kit/claude/settings.json" "$target/.claude/settings.json" <<'JS'
const fs = require('fs');
const [kitPath, homePath] = process.argv.slice(2);
const kit = JSON.parse(fs.readFileSync(kitPath, 'utf8'));
const home = fs.existsSync(homePath) ? JSON.parse(fs.readFileSync(homePath, 'utf8')) : kit;
const rewrite = (v) => JSON.parse(JSON.stringify(v).replaceAll('$CLAUDE_PROJECT_DIR', '$HOME'));
const merged = { ...home, hooks: rewrite(kit.hooks), statusLine: rewrite(kit.statusLine) };
fs.writeFileSync(homePath, JSON.stringify(merged, null, 2) + '\n');
JS
fi

[[ -f "$target/CLAUDE.md" ]] || cp "$kit/CLAUDE.md" "$target/"

if [[ "$mode" == project ]]; then
    # the kit's docs/plans describe the kit; the project only needs empty dirs + plan templates
    mkdir -p "$target/docs" "$target/plans/reports" "$target/plans/templates"
    cp -Rn "$kit/plans/templates/." "$target/plans/templates/"

    gitignore="$target/.gitignore"
    ignore_items=(
        "# ClaudeKit"
        ".claude/"
        "docs/"
        "plans/"
        "CLAUDE.md"
        "CLAUDE.local.md"
    )

    touch "$gitignore"
    # make sure appended lines don't get glued to an unterminated last line
    [[ -s "$gitignore" && -n "$(tail -c1 "$gitignore")" ]] && echo >> "$gitignore"

    for item in "${ignore_items[@]}"; do
        grep -qxF -- "$item" "$gitignore" || echo "$item" >> "$gitignore"
    done
fi

echo "ClaudeKit installed in $target ($mode)"
[[ -f "$target/.claude/.env" ]] || echo "Next: cp $target/.claude/.env.example $target/.claude/.env and add your API keys"
