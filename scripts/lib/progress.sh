#!/usr/bin/env bash
# scripts/lib/progress.sh — run a long command behind one progress line.
#
# Sourced, never executed. The command's output goes to a log; what it is doing comes from marker lines it prints itself:
#   @@progress <percent> <what happens now>
# (scripts/build.sh prints them when BUILD_PROGRESS=1). On a terminal the line is a bar that is redrawn in place; anywhere else (a log, CI)
# each stage is one plain line, so nothing is lost and nothing repeats.
#
# The caller may set PROGRESS_ACCENT / PROGRESS_DIM / PROGRESS_NC (colours) before drawing.

# shellcheck shell=bash

PROGRESS_MARK='@@progress'
PROGRESS_WIDTH=28
# A stage is drawn as half done after this many seconds, and never as done before the next one starts.
PROGRESS_HALF=20

progress_mark() { # $1 = percent, $2 = label — for the command being watched
  [[ "${BUILD_PROGRESS:-0}" != 1 ]] || printf '%s %d %s\n' "$PROGRESS_MARK" "$1" "$2"
}

# progress_percent <start of the stage> <seconds in it> — where the bar stands. A stage's end is not known, so it is approached, at most
# PROGRESS_SPAN further, and never reaches 100 by itself.
PROGRESS_SPAN=35
progress_percent() {
  local at=$(( $1 + PROGRESS_SPAN * $2 / ($2 + PROGRESS_HALF) ))
  (( at > 99 )) && at=99
  printf '%d' "$at"
}

# progress_stage <log file> — the last stage a command named; nothing when it named none.
progress_stage() { sed -n "s/^$PROGRESS_MARK [0-9]* //p" "$1" 2>/dev/null | tail -n 1; }

progress_bar() { # $1 = percent
  local full=$(( $1 * PROGRESS_WIDTH / 100 )) i done="" left=""
  for ((i = 0; i < PROGRESS_WIDTH; i++)); do
    if (( i < full )); then done+="━"; else left+="·"; fi
  done
  printf '%s%s%s%s%s' "${PROGRESS_ACCENT:-}" "$done" "${PROGRESS_DIM:-}" "$left" "${PROGRESS_NC:-}"
}

progress_draw() { # $1 = percent, $2 = label, $3 = seconds
  printf '\r\033[K  %s %3d%%  %s %s%d:%02d%s' "$(progress_bar "$1")" "$1" "$2" "${PROGRESS_DIM:-}" $(($3 / 60)) $(($3 % 60)) "${PROGRESS_NC:-}"
}

# progress_run <log file> <shell command> — run it and show how far it is. Returns the command's status; Ctrl-C ends the command too.
progress_run() {
  local log="$1" pid rc=0 line seen="" percent=0 label="Starting" shown=0 began=$SECONDS stage=$SECONDS live=0
  [[ -t 1 && "${TERM:-dumb}" != dumb ]] && live=1
  : > "$log"
  setsid bash -c "$2" >"$log" 2>&1 </dev/null &
  pid=$!
  trap 'kill -TERM -- "-$pid" 2>/dev/null; [[ $live == 1 ]] && printf "\033[?25h\n"; exit 130' INT TERM
  [[ $live == 1 ]] && printf '\033[?25l'
  while :; do
    local running=1
    kill -0 "$pid" 2>/dev/null || running=0
    line="$(grep "^$PROGRESS_MARK " "$log" 2>/dev/null | tail -n 1 || true)"
    if [[ -n "$line" && "$line" != "$seen" ]]; then
      seen="$line"; line="${line#"$PROGRESS_MARK" }"
      percent="${line%% *}"; label="${line#* }"; stage=$SECONDS
      [[ $live == 1 ]] || printf '  %3d%%  %s\n' "$percent" "$label"
    fi
    if [[ $live == 1 ]]; then
      # Never backwards: the next stage may start below where the last one was drawn.
      local at; at="$(progress_percent "$percent" $((SECONDS - stage)))"
      (( at < shown )) && at=$shown
      shown=$at
      progress_draw "$at" "$label" $((SECONDS - began))
    fi
    [[ $running == 1 ]] || break
    sleep 0.3
  done
  wait "$pid" || rc=$?
  trap - INT TERM
  if [[ $live == 1 ]]; then printf '\r\033[K\033[?25h'; fi
  return "$rc"
}
