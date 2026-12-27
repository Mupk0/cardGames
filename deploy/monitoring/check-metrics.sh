#!/bin/sh
# Checks that a running Prometheus gets the metrics that the alerts need: a rule about a missing one is silent.
set -eu
cd "$(dirname "$0")/../.."

query() {
	docker compose exec -T prometheus promtool query instant http://127.0.0.1:9090 "$1"
}

check() {
	for _ in $(seq 30); do
		if [ -n "$(query "$1")" ]; then
			echo "ok: $1"
			return
		fi
		sleep 2
	done
	echo "No result: $1" >&2
	exit 1
}

for job in cardsgo node alertmanager; do
	check "up{job=\"$job\"} == 1"
done
for metric in \
	cardsgo_games_active cardsgo_games_overdue cardsgo_panics_total cardsgo_mail_errors_total \
	'cardsgo_save_errors_total{operation="move"}' 'cardsgo_save_errors_total{operation="finish"}' \
	'cardsgo_save_errors_total{operation="create"}' 'process_start_time_seconds{job="cardsgo"}' \
	disk:free:ratio cardsgo_backup_last_success_timestamp_seconds \
	'alertmanager_notifications_failed_total{integration="telegram"}' \
	'ALERTS{alertname="Heartbeat",alertstate="firing"}'; do
	check "$metric"
done
