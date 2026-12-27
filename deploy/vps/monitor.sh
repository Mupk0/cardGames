#!/bin/bash
# Looks at the game once a minute and marks the result at an external service, which sends the alerts. It also sends
# one if the marks stop, so it notices that the whole machine is down. See docs/MONITORING.md.
# The addresses of the marks are in /etc/cardsgo/monitor. Runs as the user cardsgo.
set -uo pipefail

game=http://127.0.0.1:8080/ready
metrics=http://127.0.0.1:9090/metrics
backups=/var/backups/cardsgo
state=${STATE_DIRECTORY:?started by cardsgo-monitor.service}

# During an update the game is stopped on purpose
lock=/run/lock/cardsgo-update.lock
if [ -r "$lock" ] && ! flock --nonblock --shared "$lock" true; then
	exit 0
fi

# mark URL "" - everything is fine; mark URL "text" - a problem
mark() {
	[ -n "$1" ] || return 0
	[ -z "$2" ] || echo "Problem: $2"
	curl -fsS -m 8 -o /dev/null --data-raw "${2:-ok}" "$1${2:+/fail}" || echo "Could not reach the service of alerts"
}

# in_a_row NAME PROBLEM prints how many times in a row there was a problem
in_a_row() {
	local n=0
	[ -z "$2" ] || n=$(($(cat "$state/$1" 2> /dev/null || echo 0) + 1))
	echo "$n" > "$state/$1"
	echo "$n"
}

# grew NAME VALUE MINUTES: has the counter grown in the last minutes? After a restart it starts from zero.
grew() {
	local old at now
	now=$(date +%s)
	read -r old at 2> /dev/null < "$state/$1" || { old=$2 at=0; }
	if [ "$2" -gt "$old" ] || { [ "$2" -lt "$old" ] && [ "$2" -gt 0 ]; }; then at=$now; fi
	echo "$2 $at" > "$state/$1"
	[ $((now - at)) -lt $(($3 * 60)) ]
}

# metric NAME prints the sum over all its labels
metric() { awk -v name="$1" '$1 == name || index($1, name "{") == 1 { sum += $NF } END { printf "%d\n", sum }' <<< "$values"; }

# The game. One failure may be a restart: nothing is marked then
problem=
curl -fsS -m 5 -o /dev/null "$game" 2> /dev/null || problem="The game or its database does not answer"
times=$(in_a_row game "$problem")
if [ "$times" -ne 1 ]; then mark "${MARK_GAME:-}" "$problem"; fi

# These need the metrics. Without them there are no marks: the game itself is probably down, and that is marked above
if values=$(curl -fsS -m 5 "$metrics" 2> /dev/null); then
	problem=
	if grew save_errors "$(metric cardsgo_save_errors_total)" 10; then problem="A game could not be saved. "; fi
	overdue=$(metric cardsgo_games_overdue)
	stuck=
	if [ "$overdue" -gt 0 ]; then stuck="Games where the server did not move for the player: $overdue"; fi
	if [ "$(in_a_row overdue "$stuck")" -ge 2 ]; then problem+=$stuck; fi
	mark "${MARK_SAVES:-}" "$problem"

	problem=
	if grew panics "$(metric cardsgo_panics_total)" 30; then problem+="A bug in the server: Panic recovered in the log. "; fi
	if grew mail_errors "$(metric cardsgo_mail_errors_total)" 30; then problem+="A letter was not sent. "; fi
	if grew restarts "$(systemctl show cardsgo -p NRestarts --value)" 30; then problem+="The game has crashed and was started again. "; fi
	mark "${MARK_ERRORS:-}" "$problem"
fi

problem=
free=$(df --output=pcent / | tail -1 | tr -dc 0-9)
free=$((100 - free))
if [ "$free" -lt 15 ]; then problem+="Only $free% of the disk is free. "; fi
memory=$(awk '/^(MemAvailable|SwapFree):/ { free += $2 } /^(MemTotal|SwapTotal):/ { all += $2 } END { printf "%d", 100 * free / all }' /proc/meminfo)
if [ "$memory" -lt 15 ]; then problem+="Only $memory% of the memory with swap is free. "; fi
mark "${MARK_RESOURCES:-}" "$problem"

problem=
if [ -z "$(find "$backups" -name 'cardgame-*.dump' -mmin -1560 2> /dev/null | head -1)" ]; then
	problem="No backup for 26 hours"
fi
mark "${MARK_BACKUP:-}" "$problem"
