#!/bin/bash
# The desktop window on macOS with a real mouse: a link in the model's
# reply opens in the system browser, a card and a group are dragged to
# new places, and text selected in the conversation and in the prompt box
# is translated from the right-click menu. Run from the repository root by
# .github/workflows/gui-macos-e2e.yml, on a macOS runner.
#
#   test/gui-macos-e2e/ci.sh
#
# It writes the runner's own ~/.localcode/config.json, so it refuses to
# run without RUNNER_TEMP, which only a CI runner sets. Logs and
# screenshots go to $RUNNER_TEMP/gui-macos-e2e/out.
#
# Exit status: 0 every check passed, 1 a check failed, 3 the runner did
# not allow what the run needs (Accessibility trust, posted events). 3 is
# a failure of the run, never a pass: nothing was verified.
set -u
if [ -z "${RUNNER_TEMP:-}" ] || [ "$(uname)" != Darwin ]; then
  echo "this runs on a macOS CI runner only: it overwrites ~/.localcode/config.json" >&2
  exit 2
fi
HERE="$(pwd)/test/gui-macos-e2e"
W="$RUNNER_TEMP/gui-macos-e2e"
OUT="$W/out"
rm -rf "$W"
mkdir -p "$OUT" "$HOME/.localcode"
MODEL_PORT=9125
PAGE_PORT=8766
SEED_PORT=4199
TOKEN="t$(date +%s)$$"
bad=0
check() {
  if [ "$2" = ok ]; then echo "ok   $1"; else echo "FAIL $1"; bad=$((bad + 1)); fi
}
shot() { screencapture -x "$OUT/$1.png" 2> /dev/null || true; }

go build -o "$W/localcode" ./cmd/localcode || { echo "console build failed"; exit 1; }
CGO_ENABLED=1 go build -tags gui -o "$W/localcode-gui" ./cmd/localcode || { echo "window build failed"; exit 1; }
swiftc -O "$HERE/ax.swift" -o "$W/ax" || { echo "ax build failed"; exit 1; }

echo "--- what the runner allows"
if ! "$W/ax" probe; then
  echo "INFRASTRUCTURE: this runner does not let a process post mouse events. Nothing was verified."
  exit 3
fi

python3 "$HERE/servers.py" "$MODEL_PORT" "$PAGE_PORT" "$TOKEN" "$OUT" > "$OUT/servers.log" 2>&1 &
for i in $(seq 1 50); do grep -q 'servers on' "$OUT/servers.log" 2> /dev/null && break; sleep 0.2; done

cat > "$HOME/.localcode/config.json" << JSON
{
  "auto_update": false,
  "providers": {"fake": {"type": "openai-compat", "base_url": "http://127.0.0.1:$MODEL_PORT/v1"}},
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

echo "--- the conversations, made by a headless daemon on the same home"
"$W/localcode" --headless --listen "127.0.0.1:$SEED_PORT" > "$OUT/seed.log" 2>&1 &
SEED_PID=$!
SEED="http://127.0.0.1:$SEED_PORT"
for i in $(seq 1 100); do curl -s -o /dev/null "$SEED/api/version" && break; sleep 0.2; done
# macOS's own bash is 3.2, with no associative arrays: one line per card.
newcard() { # title -> id
  local id
  id="$(api POST "$SEED" /api/sessions '{}' | jsonget 'd.get("id") or d["session"]["id"]')"
  api POST "$SEED" "/api/sessions/$id/rename" "{\"title\":\"$1\"}" > /dev/null
  sleep 0.2
  echo "$id"
}
RED="$(newcard red-card)"
GREEN="$(newcard green-card)"
BLUE="$(newcard blue-card)"
CYAN="$(newcard cyan-card)"
api POST "$SEED" /api/sessions/groups '{"names":["Alpha-group","Beta-group"]}' > /dev/null
for id in "$RED" "$GREEN" "$BLUE"; do
  api POST "$SEED" "/api/sessions/$id/group" '{"group":"Alpha-group"}' > /dev/null
done
api POST "$SEED" "/api/sessions/$CYAN/group" '{"group":"Beta-group"}' > /dev/null
LINKER="$(api POST "$SEED" /api/sessions '{}' | jsonget 'd.get("id") or d["session"]["id"]')"
api POST "$SEED" "/api/sessions/$LINKER/rename" '{"title":"linker"}' > /dev/null
api POST "$SEED" "/api/sessions/$LINKER/messages" '{"text":"give me the link"}' > "$OUT/send.json"
for i in $(seq 1 100); do grep -q answered "$OUT/model.log" 2> /dev/null && break; sleep 0.2; done
sleep 2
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
# All of it on the screen, whatever size the runner's display is.
"$W/ax" place "$GUI_PID" 40 40
"$W/ax" front "$GUI_PID"
sleep 3
shot 1-window

center() { # pid text -> "x y"
  local f
  f="$("$W/ax" find "$1" "$2")" || return 1
  set -- $f
  echo "$(($1 + $3 / 2)) $(($2 + $4 / 2))"
}

echo "--- a link in the reply"
if p="$(center "$GUI_PID" "the callback page")"; then
  "$W/ax" click $p
  for i in $(seq 1 150); do grep -q "clicked-$TOKEN" "$OUT/page.log" 2> /dev/null && break; sleep 0.2; done
  shot 2-after-link
  check "the link reached its page" "$(grep -q "clicked-$TOKEN" "$OUT/page.log" 2> /dev/null && echo ok)"
  check "a browser opened it, not the window" "$(grep "clicked-$TOKEN" "$OUT/page.log" 2> /dev/null | grep -vq 'LocalcodeBrowser' && echo ok)"
  check "the window still shows the conversation" "$("$W/ax" find "$GUI_PID" "the callback page" > /dev/null && echo ok)"
else
  shot 2-no-link
  check "the link is in the window" ""
fi
# The browser the link opened is in front of the window now: what is
# dragged next has to land in the window. A click on the person's own
# message, which nothing answers, gives the window the focus.
killall Safari > /dev/null 2>&1
sleep 2
"$W/ax" front "$GUI_PID"
if p="$(center "$GUI_PID" "give me the link")"; then "$W/ax" click $p; fi
sleep 1
shot 2b-window-again

alpha() { api GET "$BASE" /api/sessions | python3 -c "import json,sys; print(','.join(s['title'] for s in json.load(sys.stdin) if s.get('group')=='Alpha-group'))"; }
groups() { api GET "$BASE" /api/sessions/groups | jsonget '",".join(d["names"])'; }

echo "--- a card dragged inside its group"
before="$(alpha)"
if a="$(center "$GUI_PID" "red-card")" && b="$(center "$GUI_PID" "blue-card")"; then
  "$W/ax" drag $a $b
  sleep 2
  shot 3-after-card
  after="$(alpha)"
  echo "Alpha: $before -> $after"
  check "the card moved" "$([ -n "$after" ] && [ "$before" != "$after" ] && echo ok)"
else
  check "the cards are in the window" ""
fi

echo "--- a group dragged above another"
before="$(groups)"
# The last header can sit half under the list's bottom edge, which moves
# by a few pixels from run to run, and a press there selects text instead
# of dragging. Asked to scroll itself into view, WebKit counts half shown
# as shown, so the wheel turns the list instead. Which way a posted turn
# goes depends on the runner's scroll setting: a header that went down is
# turned back twice as far.
y_of() { local c; c="$(center "$GUI_PID" "$1")" || return 1; set -- $c; echo "$2"; }
y0=""
if y0="$(y_of "Beta-group")" && b="$(center "$GUI_PID" "Alpha-group")"; then
  "$W/ax" scroll $b 40 || true
  y1="$(y_of "Beta-group")" || y1="$y0"
  if [ "$y1" -gt "$y0" ]; then "$W/ax" scroll $b -80 || true; fi
fi
if a="$(center "$GUI_PID" "Beta-group")" && b="$(center "$GUI_PID" "Alpha-group")"; then
  echo "Beta-group at $a, Alpha-group at $b (Beta-group was at y $y0)"
  "$W/ax" drag $a $b
  sleep 2
  shot 4-after-group
  after="$(groups)"
  echo "groups: $before -> $after"
  check "the group moved" "$([ -n "$after" ] && [ "$before" != "$after" ] && echo ok)"
else
  check "the group headers are in the window" ""
fi

echo "--- Translate in the right-click menu"
# translate_menu <case> <x> <y> <expected text>: a right click at x, y on
# what is selected, Translate to English chosen with the mouse, and then
# the model asked to translate text that starts with the expected text
# (servers.py writes it down), and the balloon showing what it answered.
translate_menu() {
  "$W/ax" rclick "$2" "$3"
  sleep 1.5
  "$W/ax" menuitems "$GUI_PID" > "$OUT/menu-$1.txt"
  echo "[$1] menu: $(cat "$OUT/menu-$1.txt")"
  local item
  if item="$(center "$GUI_PID" "Translate to English")"; then
    check "[$1] the menu has Translate to English" ok
    "$W/ax" click $item
    for i in $(seq 1 100); do grep -qF "translate: $4" "$OUT/model.log" 2> /dev/null && break; sleep 0.2; done
    sleep 1
    shot "5-translate-$1"
    check "[$1] the model was asked to translate \"$4\"" "$(grep -qF "translate: $4" "$OUT/model.log" 2> /dev/null && echo ok)"
    check "[$1] the balloon shows the translation" "$("$W/ax" find "$GUI_PID" "TRANSLATED[$4" > /dev/null && echo ok)"
    "$W/ax" key 53 # Escape puts the balloon away
  else
    shot "5-no-item-$1"
    "$W/ax" key 53 # Escape closes the menu
    check "[$1] the menu has Translate to English" ""
  fi
  sleep 1
}
"$W/ax" front "$GUI_PID"
if f="$("$W/ax" find "$GUI_PID" "give me the link")"; then
  set -- $f
  # The person's message, selected with a drag from just before its first
  # letter to just past its last.
  y=$(($2 + $4 / 2))
  "$W/ax" drag $(($1 - 2)) $y $(($1 + $3 + 2)) $y
  sleep 0.5
  translate_menu conversation $(($1 + $3 / 2)) $y "give me the link"
else
  check "[conversation] the person's message is in the window" ""
fi
if p="$(center "$GUI_PID" "Type a message")"; then
  "$W/ax" click $p
  sleep 0.5
  "$W/ax" type "hola mundo"
  "$W/ax" key 0 cmd # Command-A: all of the box's text
  sleep 0.5
  if f="$("$W/ax" find "$GUI_PID" "hola mundo")"; then
    set -- $f
    # On the text, which starts at the box's left edge.
    translate_menu prompt-box $(($1 + 40)) $(($2 + $4 / 2)) "hola mundo"
  else
    check "[prompt-box] the typed text is in the box" ""
  fi
else
  check "[prompt-box] the prompt box is in the window" ""
fi

kill "$GUI_PID" 2> /dev/null
cat "$OUT/gui.log" | tail -20
[ "$bad" = 0 ] && echo "all checks passed" || echo "$bad check(s) failed"
[ "$bad" = 0 ]
