#!/bin/sh
# Starts the release app for item M14 of docs/manual-checklist.md, which only the
# user performs: the real macOS Trash, which no test covers. It is the approved
# exception to the rule of temporary directories only (docs/plan/06-slices.md,
# S21): "Move to Trash" in this app puts one file into the real Trash.
#
# Everything else is in fresh temporary directories. The one session is written
# here, invented, with the temporary directory as its working directory, which
# the app shows: the user checks it before trashing. No trash directory is set,
# by variable or config file. The app finds no claude, so it calls no model.
#
# --dry-run makes and checks the same set up, prints how the app would be
# started, and starts nothing. No other argument is taken: one passed on to
# `open` could point the app elsewhere. Remove the temporary directory
# afterwards.
set -eu

die() {
  echo "error: $*" >&2
  exit 1
}

dry=
case $#:${1-} in
  0:) ;;
  1:--dry-run) dry=1 ;;
  *) die "usage: $0 [--dry-run]" ;;
esac

repo=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd -P)
case $(uname -m) in
  x86_64) arch=amd64 ;;
  *) arch=arm64 ;;
esac
app="$repo/ccviewer/build/darwin-$arch/CC Viewer.app"
if [ -z "$dry" ] && [ ! -d "$app" ]; then
  die "no app at $app; run: make release"
fi

# `open` gives the app the variables of launchd too: with CC_TRASH_DIR among them
# the session would not go to the macOS Trash.
launchd_trash=$(/bin/launchctl getenv CC_TRASH_DIR) || die "could not ask launchd for CC_TRASH_DIR"
[ -z "$launchd_trash" ] || die "CC_TRASH_DIR is set in launchd; run: launchctl unsetenv CC_TRASH_DIR"

[ -n "${HOME-}" ] || die "HOME is not set"
home=$(CDPATH= cd -- "$HOME" && pwd -P)
base=$(CDPATH= cd -- "${TMPDIR:-/tmp}" && pwd -P)
case $base/ in
  "$home/.claude/"* | "$home/.Trash/"* | "$home/Library/Application Support/CC Viewer/"*)
    die "TMPDIR is inside real data: $base" ;;
esac
# The path goes into a line of JSON as it is.
case $base in
  *\"* | *\\*) die "TMPDIR has a quote or a backslash: $base" ;;
esac

tmp=$(mktemp -d "$base/ccv-manual.XXXXXX")
[ -n "$tmp" ] && [ -d "$tmp" ] || die "no temporary directory"
suffix=${tmp##*.}
# d: data, s: sessions, a: artifacts. cwd: what the session says it ran in.
sessions="$tmp/s"
cwd="$tmp/real-trash-check"
project="$sessions/real-trash-check"
id="ccv-throwaway-$suffix"
session="$project/$id.jsonl"
config="$tmp/d/config.yaml"
mkdir "$tmp/d" "$sessions" "$tmp/a" "$cwd" "$project"

echo "# Empty on purpose: no trash_dir, so a session goes to the macOS Trash." >"$config"

now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
cat >"$session" <<EOF
{"type":"user","uuid":"throwaway-u1","parentUuid":null,"timestamp":"$now","sessionId":"$id","cwd":"$cwd","message":{"role":"user","content":"Throwaway session for the macOS Trash check $suffix"}}
{"type":"assistant","uuid":"throwaway-a1","parentUuid":"throwaway-u1","timestamp":"$now","sessionId":"$id","cwd":"$cwd","message":{"id":"throwaway-m1","role":"assistant","model":"claude-haiku-4-5","content":[{"type":"text","text":"This session is invented. It is safe to move to the Trash."}],"usage":{"input_tokens":1,"output_tokens":1}}}
EOF

# Refuse to start on anything but the sessions made just above.
[ ! -L "$sessions" ] && [ "$(CDPATH= cd -- "$sessions" && pwd -P)" = "$tmp/s" ] ||
  die "the sessions directory is not the one made here: $sessions"
[ "$(find "$sessions" ! -type d)" = "$session" ] ||
  die "the sessions directory holds something else: $sessions"
[ -z "$(grep -v '^#' "$config" || true)" ] || die "the config file is not empty: $config"

# env -i: as start.sh. CC_TRASH_DIR is not passed on, so it is unset.
set -- /usr/bin/env -i HOME="$HOME" USER="${USER:-$(id -un)}" LOGNAME="${LOGNAME:-$(id -un)}" \
  SHELL="${SHELL:-/bin/zsh}" TMPDIR="$base" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
  /usr/bin/open -n --stdout "$tmp/app.log" --stderr "$tmp/app.log" \
  --env CCV_DATA_DIR="$tmp/d" --env CC_SESSIONS_DIR="$sessions" \
  --env CC_ARTIFACTS_DIR="$tmp/a" --env CC_VIEWER_DB="$tmp/d/ccviewer.sqlite" \
  --env CCV_CONFIG="$config" --env CCV_CLAUDE_PATH="$tmp/d/no-claude" "$app"

if [ -n "$dry" ]; then
  echo "dry run: nothing was started. The command would be:"
  printf '  [%s]\n' "$@"
else
  "$@"
  echo "started: $app"
fi
echo "temporary directory: $tmp"
echo "session file:        $session"
echo "name in the Trash:   $id.jsonl"
