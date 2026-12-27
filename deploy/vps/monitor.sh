#!/bin/bash
# Looks at the game once a minute and writes its state to status.json, which nginx shows at <game>/status to who
# has the key. alerts.gs reads it from outside and sends messages to Telegram. See docs/MONITORING.md. Runs as the user cardsgo.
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

# number VALUE prints it for JSON
number() { if [[ ${1:-} =~ ^[0-9]+$ ]]; then echo "$1"; else echo null; fi; }

# problem ID CRITICAL TEXT [NUMBER]. No details about players, and no quotes, because the text goes to JSON. alerts.gs
# has its own texts for the known IDs. The number says how many times, or how many percent are free.
problems=
problem() {
	echo "Problem: $3"
	problems+="${problems:+,}{\"id\":\"$1\",\"critical\":$2,\"text\":\"$3\",\"value\":$(number "${4:-}")}"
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
# $grown is by how much since the problem began.
grew() {
	local old at now added
	now=$(date +%s)
	grown=0
	read -r old at grown 2> /dev/null < "$state/$1" || { old=$2 at=0; }
	if [ $((now - at)) -ge $(($3 * 60)) ]; then grown=0; fi
	added=$(($2 - old))
	if [ "$added" -lt 0 ]; then added=$2; fi
	if [ "$added" -gt 0 ]; then at=$now; fi
	grown=$((${grown:-0} + added))
	echo "$2 $at $grown" > "$state/$1"
	[ $((now - at)) -lt $(($3 * 60)) ]
}

# metric NAME prints the sum over all its labels
metric() { awk -v name="$1" '$1 == name || index($1, name "{") == 1 { sum += $NF } END { printf "%d\n", sum }' <<< "$values"; }

active=null
connections=null
answers() { curl -fsS -m 5 -o /dev/null "$game" 2> /dev/null; }
# One failure may be a restart
if in_a_row game answers; then problem game true "The game or its database does not answer"; fi

# Without the metrics the game itself is probably down, and that is checked above
if values=$(curl -fsS -m 5 "$metrics" 2> /dev/null); then
	if grew save_errors "$(metric cardsgo_save_errors_total)" 10; then
		problem saves true "A game could not be saved" "$grown"
	fi
	overdue=$(metric cardsgo_games_overdue)
	if in_a_row overdue [ "$overdue" -eq 0 ]; then
		problem stuck true "The server did not move for a player whose time is up" "$overdue"
	fi
	if grew panics "$(metric cardsgo_panics_total)" 30; then
		problem panic false "A bug in the server: Panic recovered in the log" "$grown"
	fi
	if grew mail_errors "$(metric cardsgo_mail_errors_total)" 30; then
		problem mail false "A letter was not sent" "$grown"
	fi
	active=$(metric cardsgo_games_active)
	connections=$(metric cardsgo_websocket_connections)
fi
if grew restarts "$(systemctl show cardsgo -p NRestarts --value)" 30; then
	problem crash false "The game has crashed and was started again" "$grown"
fi

used=$(df --output=pcent / | tail -1 | tr -dc 0-9)
if [ "$used" -gt 90 ]; then
	problem disk true "Less than 10% of the disk is free" $((100 - used))
elif [ "$used" -gt 80 ]; then
	problem disk_low false "Less than 20% of the disk is free" $((100 - used))
fi
memory=$(awk '/^(MemAvailable|SwapFree):/ { free += $2 } /^(MemTotal|SwapTotal):/ { all += $2 } END { printf "%d", 100 * free / all }' /proc/meminfo)
if [ "$memory" -lt 15 ]; then problem memory false "Less than 15% of the memory with swap is free" "$memory"; fi

# The time and the size of the newest backup
read -r backup_time backup_size <<< "$(find "$backups" -name 'cardgame-*.dump' -printf '%Ts %s\n' 2> /dev/null | sort -rn | head -1)"
if [ $(($(date +%s) - ${backup_time:-0})) -gt $((26 * 3600)) ]; then problem backup false "No backup for 26 hours"; fi

yes_no() { if "$@" > /dev/null 2>&1; then echo true; else echo false; fi; }
running=$(yes_no systemctl is-active --quiet cardsgo)
database=$(yes_no pg_isready -q -t 3 -h /var/run/postgresql)
started=$(systemctl show cardsgo -p ActiveEnterTimestamp --value --timestamp=unix | tr -dc 0-9)

# clean prints the standard input without what could break JSON
clean() { head -1 | LC_ALL=C tr -cd 'A-Za-z0-9 .,:;()/_+-'; }
version=$(clean 2> /dev/null < /opt/cardsgo/current/VERSION)

# Written by cardsgo-update
update=null
if read -r at result new 2> /dev/null < /opt/cardsgo/last-update && [[ $at =~ ^[0-9]+$ && $result =~ ^[a-z]+$ ]]; then
	update="{\"time\":$at,\"result\":\"$result\",\"version\":\"$(clean <<< "$new")\"}"
fi

# Numbers of the last 24 hours and of the 24 hours before them, counted every 15 minutes: they read whole tables
if [ -z "$(find "$state/stats.tried" -mmin -15 2> /dev/null)" ]; then
	touch "$state/stats.tried"
	PGCONNECT_TIMEOUT=3 PGOPTIONS='-c statement_timeout=10s' psql -h /var/run/postgresql -d cardgame -XqtA \
		-v ON_ERROR_STOP=1 > "$state/stats.new" 2> /dev/null <<- 'EOF' && mv "$state/stats.new" "$state/stats"
			WITH days(name, since, until) AS (
				VALUES ('day', now() - interval '1 day', now()), ('before', now() - interval '2 days', now() - interval '1 day')
			)
			SELECT json_object_agg(name, json_build_object(
				'games', (SELECT count(*) FROM games WHERE finished_at > since AND finished_at <= until),
				'give_up', (SELECT count(*) FROM games WHERE finished_at > since AND finished_at <= until AND finish_reason = 'give_up'),
				'missed_turns', (SELECT count(*) FROM games WHERE finished_at > since AND finished_at <= until AND finish_reason = 'missed_turns'),
				'players', (SELECT count(DISTINCT gp.player_id) FROM games g JOIN game_players gp ON gp.game_id = g.id
					WHERE g.finished_at > since AND g.finished_at <= until),
				'new_users', (SELECT count(*) FROM users WHERE created_at > since AND created_at <= until)
			))::text FROM days;
		EOF
fi
stats=null
# Old numbers are worse than none
if [ -n "$(find "$state/stats" -mmin -60 -size +0 2> /dev/null)" ]; then stats=$(tr -d '\n' < "$state/stats"); fi

cat > "$state/status.json.new" <<EOF
{"time":$(date +%s),"problems":[$problems],
"info":{"running":$running,"database":$database,"started":$(number "$started"),"version":"$version",
"disk_free":$(number $((100 - used))),"memory_free":$(number "$memory"),
"backup_time":$(number "${backup_time:-}"),"backup_size":$(number "${backup_size:-}"),
"games_active":$(number "$active"),"connections":$(number "$connections")},
"stats":$stats,"update":$update}
EOF
mv "$state/status.json.new" "$state/status.json"
