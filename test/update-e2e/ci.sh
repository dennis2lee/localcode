#!/bin/bash
# The update at startup end to end, from releases served through
# update_url, as a headless daemon does it. Run from the repository root
# by .github/workflows/update-e2e.yml.
#
#   test/update-e2e/ci.sh
#
# Three builds of this tree: 0.0.1 is installed, 0.0.2 is a good update,
# and 0.0.3 passes its version check and exits before it serves. Checked:
#
#   * every platform: a start of 0.0.1 with 0.0.2 published comes up
#     serving 0.0.2, and the installed binary is 0.0.2;
#   * Windows, where the startup update is a supervised handoff: a start
#     with 0.0.3 published undoes the update when 0.0.3 does not start
#     (the binary is 0.0.1 again, 0.0.3 is listed as not started), and
#     the next start passes 0.0.3 over and serves 0.0.1.
#
# macOS and Linux exec into the new version at startup, which leaves
# nobody to see it fail, so the second check does not apply there (see
# internal/update/rollback.go).
#
# It overwrites the runner's own ~/.localcode/config.json, so it refuses
# to run without RUNNER_TEMP, which only a CI runner sets. Logs go to
# $RUNNER_TEMP/update-e2e/out. It prints one ok or FAIL line per check and
# exits 1 when any check fails.
set -u
if [ -z "${RUNNER_TEMP:-}" ]; then
  echo "RUNNER_TEMP is not set: this overwrites ~/.localcode/config.json, so it runs on a CI runner only" >&2
  exit 2
fi

OS="$(go env GOOS)"
ARCH="$(go env GOARCH)"
unixpath() { if [ "$OS" = windows ]; then cygpath -u "$1"; else echo "$1"; fi; }
W="$(unixpath "$RUNNER_TEMP")/update-e2e"
EXE=localcode
[ "$OS" = windows ] && EXE=localcode.exe
PY=python3
command -v python3 > /dev/null 2>&1 || PY=python
HTTP_PORT=8765
PORT=4197
BASE="http://127.0.0.1:$PORT"

case "$OS" in
  windows)
    H="$(cygpath -u "$USERPROFILE")"
    CACHE="$(cygpath -u "$LOCALAPPDATA")/localcode"
    ;;
  darwin)
    H="$HOME"
    CACHE="$HOME/Library/Caches/localcode"
    ;;
  *)
    H="$HOME"
    CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/localcode"
    ;;
esac
DID_NOT_START="$CACHE/did-not-start"

rm -rf "$W"
mkdir -p "$W/build" "$W/serve" "$W/bin" "$W/out" "$H/.localcode"
bad=0
check() {
  if [ "$2" = ok ]; then echo "ok   $1"; else echo "FAIL $1"; bad=$((bad + 1)); fi
}

build() {
  mkdir -p "$W/build/$1"
  go build -ldflags "-X main.version=$1" -o "$W/build/$1/$EXE" ./cmd/localcode || { echo "build $1 failed"; exit 1; }
}
build 0.0.1
build 0.0.2
# 0.0.3: answers "version" and exits before it serves anything else.
cp cmd/localcode/main.go "$W/main.go.orig"
"$PY" - << 'PYEOF'
p = 'cmd/localcode/main.go'
s = open(p).read()
old = 'func main() {\n'
assert s.count(old) == 1
s = s.replace(old, old + '\tif len(os.Args) < 2 || os.Args[1] != "version" {\n\t\tfmt.Fprintln(os.Stderr, "update-e2e: a build that does not start")\n\t\tos.Exit(3)\n\t}\n')
open(p, 'w').write(s)
PYEOF
build 0.0.3
cp "$W/main.go.orig" cmd/localcode/main.go
git diff --quiet -- cmd/localcode/main.go || { echo "main.go was not restored"; exit 1; }

asset() {
  case "$OS" in
    windows) echo "localcode-$1-windows-$ARCH.zip" ;;
    darwin) echo "localcode-$1-darwin-universal.tar.gz" ;;
    *) echo "localcode-$1-linux-$ARCH.tar.gz" ;;
  esac
}
publish() {
  rm -f "$W/serve/"*
  local name
  name="$(asset "$1")"
  if [ "$OS" = windows ]; then
    "$PY" -c "import zipfile,sys; z=zipfile.ZipFile(sys.argv[1],'w'); z.write(sys.argv[2],'localcode.exe'); z.close()" \
      "$(cygpath -w "$W/serve/$name")" "$(cygpath -w "$W/build/$1/$EXE")"
  else
    tar -czf "$W/serve/$name" -C "$W/build/$1" localcode
  fi
}

cat > "$H/.localcode/config.json" << JSON
{
  "auto_update": true,
  "update_url": "http://127.0.0.1:$HTTP_PORT/",
  "providers": {"local": {"type": "openai-compat", "base_url": "http://127.0.0.1:9/v1"}},
  "profiles": {"main": {"provider": "local", "model": "test-model"}},
  "default_profile": "main"
}
JSON

(cd "$W/serve" && "$PY" -m http.server "$HTTP_PORT" --bind 127.0.0.1 > "$W/out/http.log" 2>&1 &)
for i in $(seq 1 50); do curl -s -o /dev/null "http://127.0.0.1:$HTTP_PORT/" && break; sleep 0.2; done

install_v1() {
  stop
  rm -rf "$W/bin"
  mkdir -p "$W/bin"
  cp "$W/build/0.0.1/$EXE" "$W/bin/$EXE"
}
stop() {
  if [ "$OS" = windows ]; then
    taskkill //F //IM localcode.exe > /dev/null 2>&1
  else
    pkill -f "$W/bin/localcode" > /dev/null 2>&1
  fi
  for i in $(seq 1 50); do curl -s -o /dev/null "$BASE/api/version" || break; sleep 0.2; done
  sleep 1
}
start() {
  (cd "$W" && "$W/bin/$EXE" --headless --listen "127.0.0.1:$PORT" > "$W/out/$1.log" 2>&1 &)
}
serving() {
  for i in $(seq 1 600); do
    v="$(curl -s "$BASE/api/version" | "$PY" -c 'import json,sys; print(json.load(sys.stdin)["version"])' 2> /dev/null)"
    [ -n "$v" ] && { echo "$v"; return; }
    sleep 0.2
  done
  echo none
}
on_disk() { "$W/bin/$EXE" version 2> /dev/null; }

echo "--- a good update at startup"
rm -f "$DID_NOT_START"
publish 0.0.2
install_v1
start good
v="$(serving)"
echo "serving: $v"
check "a start with 0.0.2 published serves 0.0.2" "$([ "$v" = 0.0.2 ] && echo ok)"
check "the installed binary is 0.0.2" "$([ "$(on_disk)" = 0.0.2 ] && echo ok)"
if [ "$OS" != windows ]; then
  check "no copy of the previous binary is left beside it" "$([ ! -e "$W/bin/$EXE.previous" ] && echo ok)"
fi
stop
cat "$W/out/good.log"

if [ "$OS" = windows ]; then
  echo "--- an update that does not start"
  rm -f "$DID_NOT_START"
  publish 0.0.3
  install_v1
  # In the foreground: this start ends on its own once the update is
  # undone. It was started in the background and waited on by polling
  # for the process to be gone, which passed at once when the poll ran
  # before the process had appeared: the checks then ran on a start that
  # had not happened, and it still held the port for the next one.
  (cd "$W" && timeout 300 "$W/bin/$EXE" --headless --listen "127.0.0.1:$PORT" > "$W/out/broken.log" 2>&1)
  echo "the start ended with status $?"
  cat "$W/out/broken.log"
  check "the start says the update was undone" "$(grep -q 'The update was undone' "$W/out/broken.log" && echo ok)"
  check "the installed binary is 0.0.1 again" "$([ "$(on_disk)" = 0.0.1 ] && echo ok)"
  check "0.0.3 is listed as not started" "$(grep -qx '0.0.3' "$DID_NOT_START" 2> /dev/null && echo ok)"

  echo "--- the next start"
  start again
  v="$(serving)"
  echo "serving: $v"
  cat "$W/out/again.log"
  check "the next start serves 0.0.1" "$([ "$v" = 0.0.1 ] && echo ok)"
  check "the next start passes 0.0.3 over and says so" "$(grep -q 'did not start here after an earlier update' "$W/out/again.log" && echo ok)"
  check "the installed binary is still 0.0.1" "$([ "$(on_disk)" = 0.0.1 ] && echo ok)"
  stop
fi

[ "$bad" = 0 ] && echo "all checks passed" || echo "$bad check(s) failed"
[ "$bad" = 0 ]
