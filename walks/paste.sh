#!/usr/bin/env bash
# walks/paste.sh - walk the paste feature on the real relay-tui binary.
#
# Checks (README "Pasting"), driven through tmux against the fake hub:
#   a. a 1-line paste goes in as text, sends as that text
#   b. a 10-line paste is held (placeholder + status hint); send expands it
#   c. ctrl+r right after a placeholder shows it; typing lands after it
#   d. two placeholders: ctrl+r in the first reveals only the first
#   e. ctrl+r with no placeholder says so and changes nothing
#   f. pasting the same long text again shows its placeholder in full
#   g. a 900-character one-line paste is held
#   h. LF, CR and CRLF line breaks all count as lines and send as LF
#
# Run from the repo root:  walks/paste.sh
# Needs tmux, go and make. Uses its own tmux server (socket name has $$),
# temp dirs, and no network ports. Exits 0 only if every check passes.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
TMP=$(mktemp -d "${TMPDIR:-/tmp}/pastewalk.XXXXXX")
SOCK="pastewalk-$$"
SESS=walk
TIMEOUT=10
FAILS=0

t() { tmux -L "$SOCK" "$@"; }
cleanup() { t kill-server >/dev/null 2>&1 || true; rm -rf "$TMP"; }
trap cleanup EXIT

command -v tmux >/dev/null || { echo "tmux is required" >&2; exit 2; }

mkdir -p "$TMP/state" "$TMP/bin"
(cd "$ROOT" && go build -o "$TMP/bin/relay-tui" ./cmd/relay-tui && go build -o "$TMP/bin/fakehub" ./cmd/fakehub)
echo '{"roles":[{"id":"dev","title":"Dev","live":{"history":[{"user":"hi"},{"agent":"hello from dev"}]}}]}' > "$TMP/hub.json"
: > "$TMP/hub.log"

screen() { t capture-pane -p -t "$SESS" 2>/dev/null || true; }
# the input area and status line only (bottom of the conversation pane)
wait_screen() { # wait_screen <fixed string> : poll until it is on screen
  local end=$((SECONDS + TIMEOUT))
  while (( SECONDS < end )); do
    screen | grep -qF -- "$1" && return 0
    sleep 0.2
  done
  return 1
}
wait_input() {
  local end=$((SECONDS + TIMEOUT))
  while (( SECONDS < end )); do
    input_area | grep -qF -- "$1" && return 0
    sleep 0.2
  done
  return 1
}
wait_gone() {
  local end=$((SECONDS + TIMEOUT))
  while (( SECONDS < end )); do
    screen | grep -qF -- "$1" || return 0
    sleep 0.2
  done
  return 1
}
nprompts() { grep -c '^prompt ' "$TMP/hub.log" || true; }
last_prompt() { grep '^prompt ' "$TMP/hub.log" | tail -1 | sed -E 's/^prompt [^ ]+ //'; }
send_and_get() { # press enter, wait for a new prompt, set SENT (json)
  local n; n=$(nprompts)
  t send-keys -t "$SESS" Enter
  local end=$((SECONDS + TIMEOUT))
  while (( SECONDS < end )); do
    (( $(nprompts) > n )) && { SENT=$(last_prompt); return 0; }
    sleep 0.2
  done
  SENT="<nothing sent>"; return 1
}
paste_text() { # paste_text <file> [extra paste-buffer flags]
  local f=$1; shift
  t load-buffer -b walkp "$f"
  t paste-buffer -p -d -b walkp "$@" -t "$SESS"
}
type_text() { t send-keys -t "$SESS" -l "$1"; }
key() { t send-keys -t "$SESS" "$@"; }

PH='\[pasted [0-9]+ lines? #[0-9]+\]'
# the input box: from the last "║  ›" line down (sent bubbles keep their placeholder text above it)
input_area() { screen | awk '/║  › /{buf=""} {buf=buf $0 "\n"} END{printf "%s", buf}'; }
has_ph() { input_area | grep -qE "$PH"; }
count_ph() { input_area | grep -oE "$PH" | wc -l | tr -d ' '; }
wait_ph() { # wait for N placeholders on screen
  local end=$((SECONDS + TIMEOUT))
  while (( SECONDS < end )); do
    [[ $(count_ph) == "$1" ]] && return 0
    sleep 0.2
  done
  return 1
}

fail() { # fail <name> <why>
  FAILS=$((FAILS + 1))
  echo "FAIL $1: $2"
  echo "--- screen ---"; screen
  echo "--- hub.log ---"; cat "$TMP/hub.log"
  echo "--------------"
}
pass() { echo "PASS $1: $2"; }

# lines "a" N -> "a1\na2\n...aN" without a trailing newline
lines() { local i; for ((i = 1; i <= $2; i++)); do printf '%s%d' "$1" "$i"; ((i < $2)) && printf '\n'; done; true; }
json() { local s=${1//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\n'/\\n}; printf '"%s"' "$s"; }

# ---- start ----
t new-session -d -s "$SESS" -x 120 -y 40 \
  "$TMP/bin/relay-tui --open dev --state-dir $TMP/state -- $TMP/bin/fakehub -log $TMP/hub.log $TMP/hub.json"
wait_screen "hello from dev" || { fail start "conversation never appeared"; exit 1; }
key i
wait_screen "TYPING" || { fail start "did not enter typing mode"; exit 1; }

P10=$(lines "line " 10); printf '%s' "$P10" > "$TMP/p10.txt"
J10=$(json "$P10")

# ---- a: short paste ----
printf 'one short line' > "$TMP/short.txt"
paste_text "$TMP/short.txt"
if wait_screen "› one short line" && ! has_ph; then
  send_and_get || true
  if [[ $SENT == '"one short line"' ]]; then pass a "short paste typed in, sent $SENT"
  else fail a "sent $SENT, want \"one short line\""; fi
else fail a "short paste not shown as text, or got a placeholder"; fi

# ---- b: long paste held ----
paste_text "$TMP/p10.txt"
if wait_ph 1 && wait_screen "ctrl+r, or paste it again, shows it in full" && ! input_area | grep -qF "line 5"; then
  send_and_get || true
  if [[ $SENT == "$J10" ]]; then pass b "placeholder + hint shown, send expanded to the 10 lines"
  else fail b "sent $SENT, want $J10"; fi
else fail b "no placeholder/hint for a 10-line paste"; fi

# ---- c: ctrl+r after placeholder, type, send ----
paste_text "$TMP/p10.txt"
wait_ph 1 || fail c "no placeholder"
key C-r
if wait_ph 0 && wait_input "line 10"; then
  type_text "X"
  if wait_input "line 10X"; then
    send_and_get || true
    if [[ $SENT == "$(json "${P10}X")" ]]; then pass c "revealed, X typed right after, sent $SENT"
    else fail c "sent $SENT, want $(json "${P10}X")"; fi
  else fail c "typed X did not land right after the revealed text"; fi
else fail c "ctrl+r did not reveal the paste"; fi

# ---- d: two placeholders, ctrl+r in the first ----
lines "a" 10 > "$TMP/pa.txt"; lines "b" 10 > "$TMP/pb.txt"
type_text "A "
paste_text "$TMP/pa.txt"; wait_ph 1 || true
type_text " B "
paste_text "$TMP/pb.txt"; wait_ph 2 || fail d "expected two placeholders"
key Home; key Right Right Right Right Right
key C-r
if wait_input "a10" && wait_ph 1 && ! input_area | grep -qF "b10"; then
  send_and_get || true
  WANT=$(json "A $(lines a 10) B $(lines b 10)")
  if [[ $SENT == "$WANT" ]]; then pass d "first revealed, second still held, both sent in full"
  else fail d "sent $SENT, want $WANT"; fi
else fail d "ctrl+r in the first placeholder did not reveal only the first"; fi

# ---- e: ctrl+r with no placeholder ----
type_text "abc"
wait_screen "› abc" || true
key C-r
if wait_screen "no paste to show" && screen | grep -qF "› abc" && ! has_ph; then
  pass e "status says: $(screen | grep -F 'no paste to show' | sed -E 's/^[^a-zA-Z!]*//; s/[ ║│╯═╰]+$//')"
else fail e "no 'no paste to show' note, or the input changed"; fi
key BSpace BSpace BSpace
wait_gone "› abc" || true

# ---- f: paste the same text again ----
paste_text "$TMP/p10.txt"; wait_ph 1 || fail f "no placeholder"
paste_text "$TMP/p10.txt"
if wait_ph 0 && wait_input "line 10"; then
  send_and_get || true
  if [[ $SENT == "$J10" ]]; then pass f "second paste showed it in full, sent the text once"
  else fail f "sent $SENT, want $J10"; fi
else fail f "pasting the same text again did not reveal it"; fi

# ---- g: 900 chars on one line ----
LONG=$(printf 'x%.0s' $(seq 1 900))
printf '%s' "$LONG" > "$TMP/long.txt"
paste_text "$TMP/long.txt"
if wait_ph 1; then
  send_and_get || true
  if [[ $SENT == "\"$LONG\"" ]]; then pass g "900-char line held, sent in full"
  else fail g "sent ${SENT:0:60}..., want 900 x's"; fi
else fail g "900-char one-line paste was not held"; fi

# ---- h: line break flavours (LF via -r, CR default, CRLF) ----
for flavour in LF CR CRLF; do
  case $flavour in
    LF) paste_text "$TMP/p10.txt" -r ;;
    CR) paste_text "$TMP/p10.txt" ;;
    CRLF) printf '%s' "${P10//$'\n'/$'\r\n'}" > "$TMP/p10crlf.txt"; paste_text "$TMP/p10crlf.txt" -r ;;
  esac
  if wait_ph 1; then
    send_and_get || true
    if [[ $SENT == "$J10" ]]; then pass "h-$flavour" "held as 10 lines, sent with LF"
    else fail "h-$flavour" "sent $SENT, want $J10"; fi
  else fail "h-$flavour" "no placeholder"; fi
done

if (( FAILS )); then echo "$FAILS check(s) FAILED"; exit 1; fi
echo "all checks passed"
