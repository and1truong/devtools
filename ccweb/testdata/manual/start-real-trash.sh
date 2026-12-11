#!/bin/sh
# Starts the release ccweb for item C18 of docs/ccweb/manual-checklist.md, which
# only the user performs: the real macOS Trash, which no test covers. It is the
# ccweb counterpart of ccviewer/testdata/manual/start-real-trash.sh (item M14),
# an approved exception to the rule of temporary directories only:
# "Move to Trash" in ccweb puts one invented file into the real Trash.
#
# Everything else is in fresh temporary directories. The one session is written
# here, invented, with the temporary directory as its working directory, which
# the app shows: the user checks it before trashing. No trash directory is set,
# by variable or config file. ccweb finds no claude, so it calls no model.
#
# ccweb runs in the foreground on a free port (CCWEB_PORT=0) and opens the
# browser; Ctrl+C ends it. --dry-run makes and checks the same set up, prints
# how ccweb would be started, and starts nothing. No other argument is taken.
# Remove the temporary directory afterwards.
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
bin="$repo/ccweb/build/ccweb"
if [ -z "$dry" ] && [ ! -x "$bin" ]; then
  die "no program at $bin; run: make ccweb"
fi

[ -n "${HOME-}" ] || die "HOME is not set"
home=$(CDPATH= cd -- "$HOME" && pwd -P)
base=$(CDPATH= cd -- "${TMPDIR:-/tmp}" && pwd -P)
case $base/ in
  "$home/.claude/"* | "$home/.Trash/"* | "$home/Library/Application Support/ccweb/"* | "$home/Library/Application Support/CC Viewer/"*)
    die "TMPDIR is inside real data: $base" ;;
esac
# The path goes into a line of JSON as it is.
case $base in
  *\"* | *\\*) die "TMPDIR has a quote or a backslash: $base" ;;
esac

tmp=$(mktemp -d "$base/ccweb-manual.XXXXXX")
[ -n "$tmp" ] && [ -d "$tmp" ] || die "no temporary directory"
suffix=${tmp##*.}
# d: data, s: sessions, a: artifacts. cwd: what the session says it ran in.
sessions="$tmp/s"
cwd="$tmp/real-trash-check"
project="$sessions/real-trash-check"
id="ccweb-throwaway-$suffix"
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

# env -i: only what is listed reaches ccweb, so CC_TRASH_DIR is unset whatever
# the shell says. HOME stays real: /usr/bin/trash needs it to find the Trash.
set -- /usr/bin/env -i HOME="$HOME" USER="${USER:-$(id -un)}" LOGNAME="${LOGNAME:-$(id -un)}" \
  SHELL="${SHELL:-/bin/zsh}" TMPDIR="$base" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
  CCV_DATA_DIR="$tmp/d" CC_SESSIONS_DIR="$sessions" CC_ARTIFACTS_DIR="$tmp/a" \
  CC_VIEWER_DB="$tmp/d/ccviewer.sqlite" CCV_CONFIG="$config" \
  CCV_CLAUDE_PATH="$tmp/d/no-claude" CCWEB_PORT=0 "$bin"

echo "temporary directory: $tmp"
echo "session file:        $session"
echo "name in the Trash:   $id.jsonl"
if [ -n "$dry" ]; then
  echo "dry run: nothing was started. The command would be:"
  printf '  [%s]\n' "$@"
else
  echo "starting ccweb; end it with Ctrl+C"
  "$@"
fi
