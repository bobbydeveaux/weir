#!/usr/bin/env bash
# PostToolUse hook (Write|Edit): keeps the Go an agent writes in line with
# .golangci.yml as it goes, not only in CI. See
# docs/build/05-go-quality-tooling.md.
#
# For a .go file in this repository: `gofumpt -w` on the file, then
# `golangci-lint run --fast-only` on its package, both through
# scripts/go-tool at the pinned versions. A finding goes back to the agent
# (stderr and exit 2, which Claude Code shows to the model after the edit).
# Anything else (not Go, another repository, no .golangci.yml, no Go or jq
# on this machine) exits 0 silently, so it never gets in the way.
#
# "This repository" is the one the session was started in
# ($CLAUDE_PROJECT_DIR) and its worktrees, not whichever repository the
# edited file is in: the hook runs that checkout's scripts/go-tool, and a
# clone of somebody else's code must never have its script run by an edit.
#
# A tool that cannot be built (no network, a proxy in the way) is not a
# fault in the code, so the hook says so in one line and exits 0.
#
# The fast linters are those that need no type information: gocyclo,
# gocognit, dupl, godot, misspell, nolintlint, ineffassign, and the gofumpt
# and gci formatters. revive, staticcheck, errorlint and errname need the
# whole program and run in `make lint` and CI. The config's new-from-rev
# applies here too, so only what the branch changed is reported.
set -u

command -v jq >/dev/null 2>&1 || exit 0
command -v go >/dev/null 2>&1 || exit 0
file="$(jq -r '.tool_response.filePath // .tool_input.file_path // empty' 2>/dev/null)" || exit 0
case "$file" in
*.go) ;;
*) exit 0 ;;
esac
[ -f "$file" ] || exit 0

# Physical paths throughout: golangci-lint matches new-from-rev's git diff to
# its findings by path, and a symlinked directory (macOS /tmp) would make
# them disagree. This works in any worktree.
dir="$(cd -P "$(dirname "$file")" 2>/dev/null && pwd -P)" || exit 0
root="$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null)" || exit 0
root="$(cd -P "$root" && pwd -P)" || exit 0
# The file's repository must be the session's own: the same git directory,
# which every worktree of a repository shares.
common() { git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null; }
[ -n "${CLAUDE_PROJECT_DIR:-}" ] || exit 0
own="$(common "$CLAUDE_PROJECT_DIR")" || exit 0
[ -n "$own" ] && [ "$(common "$root")" = "$own" ] || exit 0
[ -f "$root/.golangci.yml" ] && [ -x "$root/scripts/go-tool" ] || exit 0
file="$dir/$(basename "$file")"

# scripts/go-tool exits 75 when it could not build the tool.
unbuilt() {
	[ "$1" -eq 75 ] || return 1
	printf 'go-style: not checked, because the tool could not be built:\n%s\n' "$2" >&2
	exit 0
}

out="$("$root/scripts/go-tool" gofumpt -w "$file" 2>&1)"
status=$?
if [ "$status" -ne 0 ]; then
	unbuilt "$status" "$out"
	printf 'gofumpt -w %s failed:\n%s\n' "$file" "$out" >&2
	exit 2
fi

pkg=".${dir#"$root"}"
[ "$dir" = "$root" ] && pkg="."
out="$(cd "$root" && ./scripts/go-tool golangci-lint run --fast-only --allow-parallel-runners "$pkg" 2>&1)"
status=$?
if [ "$status" -ne 0 ]; then
	unbuilt "$status" "$out"
	printf 'golangci-lint run --fast-only %s (.golangci.yml, new code only) found this; fix it before carrying on:\n%s\n' "$pkg" "$out" >&2
	exit 2
fi
exit 0
