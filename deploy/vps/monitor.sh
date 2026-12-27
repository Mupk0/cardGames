#!/bin/bash
# Looks at the game once a minute and writes its state to status.json, which nginx shows at <game>/status. alerts.gs
# reads it from outside and sends messages to Telegram. See docs/MONITORING.md. Runs as the user cardsgo.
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

# problem ID CRITICAL TEXT. The page is public: no details about players, and no quotes, because the text goes to JSON
problems=
problem() {
	echo "Problem: $3"
	problems+="${problems:+,}{\"id\":\"$1\",\"critical\":$2,\"text\":\"$3\"}"
}

# in_a_row NAME COMMAND...: has the command failed at least twice in a row?
in_a_row() {
	local name=$1 n=0
	shift
	"$@" || n=$(($(cat "$state/$name" 2> /dev/null || echo 0) + 1))
	echo "$n" > "$state/$name"
	[ "$n" -ge 2 ]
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

answers() { curl -fsS -m 5 -o /dev/null "$game" 2> /dev/null; }
# One failure may be a restart
if in_a_row game answers; then problem game true "The game or its database does not answer"; fi

# Without the metrics the game itself is probably down, and that is checked above
if values=$(curl -fsS -m 5 "$metrics" 2> /dev/null); then
	if grew save_errors "$(metric cardsgo_save_errors_total)" 10; then problem saves true "A game could not be saved"; fi
	if in_a_row overdue [ "$(metric cardsgo_games_overdue)" -eq 0 ]; then
		problem stuck true "The server did not move for a player whose time is up"
	fi
	if grew panics "$(metric cardsgo_panics_total)" 30; then problem panic false "A bug in the server: Panic recovered in the log"; fi
	if grew mail_errors "$(metric cardsgo_mail_errors_total)" 30; then problem mail false "A letter was not sent"; fi
fi
if grew restarts "$(systemctl show cardsgo -p NRestarts --value)" 30; then
	problem crash false "The game has crashed and was started again"
fi

used=$(df --output=pcent / | tail -1 | tr -dc 0-9)
if [ "$used" -gt 90 ]; then
	problem disk true "Less than 10% of the disk is free"
elif [ "$used" -gt 80 ]; then
	problem disk_low false "Less than 20% of the disk is free"
fi
memory=$(awk '/^(MemAvailable|SwapFree):/ { free += $2 } /^(MemTotal|SwapTotal):/ { all += $2 } END { printf "%d", 100 * free / all }' /proc/meminfo)
if [ "$memory" -lt 15 ]; then problem memory false "Less than 15% of the memory with swap is free"; fi

if [ -z "$(find "$backups" -name 'cardgame-*.dump' -mmin -1560 2> /dev/null | head -1)" ]; then
	problem backup false "No backup for 26 hours"
fi

echo "{\"time\":$(date +%s),\"problems\":[$problems]}" > "$state/status.json.new"
mv "$state/status.json.new" "$state/status.json"
