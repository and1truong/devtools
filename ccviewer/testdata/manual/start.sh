#!/bin/sh
# Starts the release app for docs/manual-checklist.md on fresh temporary
# directories that hold one invented session: never the real transcripts,
# database, artifacts or Trash. Build it first with `make release`. Extra
# arguments go to `open`. The temporary directory stays; remove it afterwards.
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd -P)
case $(uname -m) in
  x86_64) arch=amd64 ;;
  *) arch=arm64 ;;
esac
app="$repo/ccviewer/build/darwin-$arch/CC Viewer.app"
if [ ! -d "$app" ]; then
  echo "error: no app at $app; run: make release" >&2
  exit 1
fi

base=${TMPDIR:-/tmp}
tmp=$(mktemp -d "${base%/}/ccv-manual.XXXXXX")
project="$tmp/s/-Users-demo-work-toy-calculator"
# d: data, s: sessions, t: session trash, a: artifacts, saves: for downloads.
mkdir "$tmp/d" "$tmp/s" "$tmp/t" "$tmp/a" "$tmp/saves" "$project"
cp "$repo/ccviewer/smoke/testdata/invented.jsonl" "$project/"

# env -i: the app gets what a start from the Finder gives it, not the variables
# of this terminal (the PATH of the shell, keys, other CC_* settings).
env -i HOME="$HOME" USER="${USER:-$(id -un)}" LOGNAME="${LOGNAME:-$(id -un)}" \
  SHELL="${SHELL:-/bin/zsh}" TMPDIR="$base" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
  /usr/bin/open -n --stdout "$tmp/app.log" --stderr "$tmp/app.log" \
  --env CCV_DATA_DIR="$tmp/d" --env CC_SESSIONS_DIR="$tmp/s" \
  --env CC_TRASH_DIR="$tmp/t" --env CC_ARTIFACTS_DIR="$tmp/a" \
  --env CC_VIEWER_DB="$tmp/d/ccviewer.sqlite" --env CCV_CONFIG="$tmp/d/config.yaml" \
  "$@" "$app"

echo "started: $app"
echo "temporary directory: $tmp"
echo "save downloads in:   $tmp/saves"
echo "trashed sessions in: $tmp/t"
echo "fixtures to import:  $repo/ccviewer/testdata/manual"
