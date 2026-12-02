#!/bin/bash
# Copy and paste in the desktop window's SSH panel, with a real mouse and
# real keys: out of the terminal (a selection on its own, Cmd+C, the Edit
# menu, the right-click menu) and into it (Cmd+V, the Edit menu, the
# right-click menu, a middle click, the Paste button). Run from the repository
# root by .github/workflows/gui-macos-e2e.yml, on a macOS runner.
#
#   test/gui-macos-e2e/ssh.sh
#
# The terminal is connected to an sshd of the run's own, started as the
# runner's user on loopback, with keys made for the run. The runner's own
# ~/.localcode/config.json and ~/.ssh/config are written and its pasteboard
# is used, so it refuses to run without RUNNER_TEMP, which only a CI runner
# sets. Logs, screenshots and what each case left on the pasteboard go to
# $RUNNER_TEMP/gui-macos-ssh/out.
#
# Exit status: 0 every check passed, 1 a check failed, 3 the runner did
# not allow what the run needs (Accessibility trust, posted events).
set -u
if [ -z "${RUNNER_TEMP:-}" ] || [ "$(uname)" != Darwin ]; then
  echo "this runs on a macOS CI runner only: it overwrites ~/.localcode/config.json and ~/.ssh/config" >&2
  exit 2
fi
HERE="$(pwd)/test/gui-macos-e2e"
W="$RUNNER_TEMP/gui-macos-ssh"
OUT="$W/out"
rm -rf "$W"
mkdir -p "$OUT" "$HOME/.localcode" "$HOME/.ssh"
chmod 700 "$HOME/.ssh"
SEED_PORT=4198
SSHD_PORT=2299
TOKEN="t$(date +%s)$$"
bad=0
check() {
  if [ "$2" = ok ]; then echo "ok   $1"; else echo "FAIL $1"; bad=$((bad + 1)); fi
}
shot() { screencapture -x "$OUT/$1.png" 2> /dev/null || true; }

go build -o "$W/localcode" ./cmd/localcode || { echo "console build failed"; exit 1; }
CGO_ENABLED=1 go build -tags gui -o "$W/localcode-gui" ./cmd/localcode || { echo "window build failed"; exit 1; }
swiftc -O "$HERE/ax.swift" -o "$W/ax" || { echo "ax build failed"; exit 1; }
AX="$W/ax"

echo "--- what the runner allows"
if ! "$AX" probe; then
  echo "INFRASTRUCTURE: this runner does not let a process post mouse events. Nothing was verified."
  exit 3
fi

echo "--- an sshd for the panel"
S="$W/sshd"
mkdir -p "$S"
ssh-keygen -q -t ed25519 -N '' -f "$S/host_key"
ssh-keygen -q -t ed25519 -N '' -f "$W/client_key"
cp "$W/client_key.pub" "$S/authorized_keys"
cat > "$S/shell.sh" << 'SH'
#!/bin/sh
export SHELL=/bin/bash
export PS1='lc$ '
export BASH_SILENCE_DEPRECATION_WARNING=1
if [ -n "$SSH_ORIGINAL_COMMAND" ]; then exec /bin/sh -c "$SSH_ORIGINAL_COMMAND"; fi
exec /bin/bash --norc -i
SH
chmod 700 "$S/shell.sh"
cat > "$S/sshd_config" << CFG
Port $SSHD_PORT
ListenAddress 127.0.0.1
HostKey $S/host_key
AuthorizedKeysFile $S/authorized_keys
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
StrictModes no
PidFile $S/sshd.pid
ForceCommand $S/shell.sh
CFG
/usr/sbin/sshd -D -e -f "$S/sshd_config" > "$OUT/sshd.log" 2>&1 &
SSHD_PID=$!
for i in $(seq 1 50); do nc -z 127.0.0.1 "$SSHD_PORT" 2> /dev/null && break; sleep 0.2; done
nc -z 127.0.0.1 "$SSHD_PORT" || { cat "$OUT/sshd.log"; echo "FAIL sshd did not start"; exit 1; }
echo "[127.0.0.1]:$SSHD_PORT $(cut -d' ' -f1,2 "$S/host_key.pub")" > "$W/known_hosts"
cat >> "$HOME/.ssh/config" << CFG

Host lc-e2e
  HostName 127.0.0.1
  Port $SSHD_PORT
  User $(whoami)
  IdentityFile $W/client_key
  IdentitiesOnly yes
  UserKnownHostsFile $W/known_hosts
CFG

cat > "$HOME/.localcode/config.json" << JSON
{
  "auto_update": false,
  "ssh": true,
  "providers": {"fake": {"type": "openai-compat", "base_url": "http://127.0.0.1:9/v1"}},
  "profiles": {"scripted": {"provider": "fake", "model": "scripted", "vision": false}},
  "default_profile": "scripted"
}
JSON

api() { # method base path [json]
  if [ $# -ge 4 ]; then
    curl -s -X "$1" -H 'Content-Type: application/json' -d "$4" "$2$3"
  else
    curl -s -X "$1" "$2$3"
  fi
}
jsonget() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }

echo "--- a conversation, made by a headless daemon on the same home"
"$W/localcode" --headless --listen "127.0.0.1:$SEED_PORT" > "$OUT/seed.log" 2>&1 &
SEED_PID=$!
SEED="http://127.0.0.1:$SEED_PORT"
for i in $(seq 1 100); do curl -s -o /dev/null "$SEED/api/version" && break; sleep 0.2; done
SID="$(api POST "$SEED" /api/sessions '{}' | jsonget 'd.get("id") or d["session"]["id"]')"
api POST "$SEED" "/api/sessions/$SID/rename" '{"title":"ssh-card"}' > /dev/null
sleep 1
api POST "$SEED" /api/daemon/shutdown '{}' > /dev/null
for i in $(seq 1 50); do kill -0 "$SEED_PID" 2> /dev/null || break; sleep 0.2; done
kill "$SEED_PID" 2> /dev/null

echo "--- the window"
"$W/localcode-gui" > "$OUT/gui.log" 2>&1 &
GUI_PID=$!
BASE=""
for i in $(seq 1 150); do
  port="$(lsof -nP -a -p "$GUI_PID" -iTCP -sTCP:LISTEN 2> /dev/null | awk 'NR>1 {sub(/.*:/, "", $9); print $9; exit}')"
  if [ -n "$port" ] && curl -s -o /dev/null "http://127.0.0.1:$port/api/version"; then BASE="http://127.0.0.1:$port"; break; fi
  sleep 0.2
done
echo "window pid $GUI_PID, daemon at $BASE"
[ -n "$BASE" ] || { cat "$OUT/gui.log"; echo "FAIL the window's daemon never answered"; exit 1; }
"$AX" place "$GUI_PID" 40 40
"$AX" front "$GUI_PID"
sleep 3

center() { # text -> "x y"
  local f
  f="$("$AX" find "$GUI_PID" "$1")" || return 1
  set -- $f
  echo "$(($1 + $3 / 2)) $(($2 + $4 / 2))"
}
# across: a drag over the whole of the element showing text.
across() {
  local f
  f="$("$AX" find "$GUI_PID" "$1")" || return 1
  set -- $f
  "$AX" drag $(($1 + 1)) $(($2 + $4 / 2)) $(($1 + $3 - 1)) $(($2 + $4 / 2))
}
if p="$(center ssh-card)"; then "$AX" click $p; fi
sleep 2

echo "--- a terminal in the panel"
api POST "$BASE" "/api/sessions/$SID/ssh/connect" '{"target":"lc-e2e"}' > "$OUT/connect.json"
cat "$OUT/connect.json"; echo
TERM_ID="$(jsonget 'd["terminal"]' < "$OUT/connect.json")"
for i in $(seq 1 100); do
  api GET "$BASE" "/api/sessions/$SID/ssh" | jsonget 'd["terminals"][0].get("integrated", False)' 2> /dev/null | grep -q True && break
  sleep 0.2
done
api GET "$BASE" "/api/sessions/$SID/ssh" > "$OUT/state.json"
check "the terminal is connected" "$(jsonget 'd["terminals"][0]["state"]' < "$OUT/state.json" | grep -q connected && echo ok)"
input() { api POST "$BASE" "/api/sessions/$SID/ssh/$TERM_ID/input" "$1" > /dev/null; }
input "{\"text\":\"echo COPY-ME-$TOKEN\"}"
input '{"key":{"key":"Enter"}}'
sleep 2
shot 1-terminal

cases() {
IN="$1"
# Each case starts from a pasteboard holding something else, and says what
# it ended with. A selection is copied as it is made, so a case that tests
# a way of copying puts the sentinel back after the drag.
sentinel() { printf 'before-%s-%s' "$1" "$IN" | pbcopy; }
clip() { pbpaste > "$OUT/clip-$IN-$1.txt"; cat "$OUT/clip-$IN-$1.txt"; }
has() { grep -q "COPY-ME-$TOKEN" "$OUT/clip-$IN-$1.txt" && echo ok; }
ROW="echo COPY-ME-$TOKEN"

echo "--- [$IN] out: a drag alone, as a terminal copies"
sentinel drag-alone
across "$ROW"
sleep 1
shot "$IN-2-selected"
echo "pasteboard: $(clip drag-alone)"
check "[$IN] a drag alone copies what was selected" "$(has drag-alone)"

echo "--- [$IN] out: a drag, then Cmd+C"
across "$ROW"
sleep 0.5
sentinel drag-cmdc
"$AX" key 8 cmd
sleep 1
echo "pasteboard: $(clip drag-cmdc)"
check "[$IN] Cmd+C copies what is selected" "$(has drag-cmdc)"

echo "--- [$IN] out: a drag, then Edit > Copy"
across "$ROW"
sleep 0.5
sentinel drag-menu
"$AX" menu "$GUI_PID" Edit Copy
sleep 1
echo "pasteboard: $(clip drag-menu)"
check "[$IN] Edit > Copy copies what is selected" "$(has drag-menu)"

echo "--- [$IN] out: a drag, then Copy in the right-click menu"
across "$ROW"
sleep 0.5
sentinel drag-right
p="$(center "$ROW")"
"$AX" rclick $p
sleep 1
shot "$IN-3-right-click-selection"
"$AX" menuitems "$GUI_PID" > "$OUT/native-menu-$IN-selection.txt"
# Escape only for a menu still open: once closed, Escape goes to the shell,
# and readline takes it as the start of the next key, which mangled the
# paste after it.
if c="$(center "Copy the selected text")"; then
  "$AX" click $c
  sleep 1
else
  "$AX" key 53
  sleep 0.5
fi
echo "pasteboard: $(clip drag-right)"
check "[$IN] the right-click menu's Copy copies what is selected" "$(has drag-right)"

# In: what the shell runs makes a file, so what arrived is read off the
# disk rather than off the screen.
pasted() { [ -f "$W/pasted-$IN-$1" ] && echo ok; }
runs() { printf 'touch %s/pasted-%s-%s' "$W" "$IN" "$1" | pbcopy; }
enter() { sleep 0.5; "$AX" key 36; sleep 1.5; }

echo "--- [$IN] in: a click, then Cmd+V"
runs click-cmdv
p="$(center "$ROW")"
"$AX" click $p
sleep 0.5
"$AX" key 9 cmd
enter
shot "$IN-4-after-cmdv"
check "[$IN] a click and Cmd+V paste into the shell" "$(pasted click-cmdv)"

echo "--- [$IN] in: a click, then Edit > Paste"
runs click-menu
"$AX" click $p
sleep 0.5
"$AX" menu "$GUI_PID" Edit Paste
enter
check "[$IN] a click and Edit > Paste paste into the shell" "$(pasted click-menu)"

echo "--- [$IN] in: Cmd+V right after a selection, with no click"
across "$ROW"
sleep 0.5
runs select-cmdv
"$AX" key 9 cmd
enter
check "[$IN] Cmd+V after a selection pastes into the shell" "$(pasted select-cmdv)"

echo "--- [$IN] in: Paste in the right-click menu"
runs right-paste
"$AX" click $p
sleep 0.5
"$AX" rclick $p
sleep 1
shot "$IN-5-right-click-empty"
"$AX" menuitems "$GUI_PID" > "$OUT/native-menu-$IN-empty.txt"
if c="$(center "Paste what is on the clipboard")"; then
  "$AX" click $c
else
  "$AX" key 53
fi
enter
check "[$IN] the right-click menu's Paste pastes into the shell" "$(pasted right-paste)"

echo "--- [$IN] in: a middle click"
runs middle
"$AX" mclick $p
enter
check "[$IN] a middle click pastes into the shell" "$(pasted middle)"

echo "--- [$IN] in: the Paste button"
runs button
if c="$(center "Paste the clipboard into this terminal")"; then "$AX" click $c; fi
enter
check "[$IN] the Paste button pastes into the shell" "$(pasted button)"

}

# The cases with the English input source, then with Korean 2-Set, which
# makes Cmd+V type a jamo and can make it an input method's key.
cases us
now="$("$AX" input com.apple.inputmethod.Korean.2SetKorean)"
echo "$now"
check "the Korean input source is the one selected" "$(echo "$now" | tail -1 | grep -qx com.apple.inputmethod.Korean.2SetKorean && echo ok)"
"$AX" front "$GUI_PID"
sleep 1
if p="$(center "echo COPY-ME-$TOKEN")"; then "$AX" click $p; fi
sleep 0.5
cases ko

kill "$GUI_PID" 2> /dev/null
kill "$SSHD_PID" 2> /dev/null
tail -20 "$OUT/gui.log"
[ "$bad" = 0 ] && echo "all checks passed" || echo "$bad check(s) failed"
[ "$bad" = 0 ]
