#!/bin/sh
# Installs or updates the game on this server: new code, a database backup, build, migrations, start.
set -eu

# A function, so that the shell reads all of it before git replaces this file
main() {
	cd "$(dirname "$0")/.."
	if [ ! -f .env ]; then
		echo "No .env: copy deploy/env.production.example to .env and fill it in" >&2
		exit 1
	fi
	docker compose config --quiet
	if ! docker compose config | grep -q 'HTTPS_ONLY: "true"'; then
		echo "COMPOSE_FILE in .env must include compose.prod.yaml" >&2
		exit 1
	fi

	git pull --ff-only
	monitoring=
	if docker compose config --services | grep -qx prometheus; then
		monitoring=yes
	fi
	# Before the backup: the longest step, and a failed build changes nothing
	docker compose build --pull server
	# Stopped before the backup and the migrations: a move saved by the old version in between could be lost
	trap 'echo "The update failed and the server is stopped. Fix the error above and run this script again." >&2' EXIT
	pause_alert
	docker compose stop server
	if [ -n "$(docker compose ps --quiet --all postgres)" ]; then
		docker compose up -d --wait postgres
		./deploy/backup.sh
	fi
	docker compose up -d --wait server
	trap - EXIT
	if [ -n "$monitoring" ]; then
		docker compose up -d --wait prometheus alertmanager node-exporter
		# They do not notice changed files themselves
		docker compose kill --signal HUP prometheus alertmanager
		resume_alert
	fi
	docker image prune --force --filter label=com.docker.compose.project=cardsgo
	docker compose ps
}

# The server is stopped on purpose. If the update takes longer than 15 minutes, the alert is right.
pause_alert() {
	silence=
	if [ -n "$monitoring" ] && [ -n "$(docker compose ps --quiet alertmanager)" ]; then
		silence=$(docker compose exec -T alertmanager amtool --alertmanager.url=http://127.0.0.1:9093 \
			silence add --author=deploy.sh --comment=Update --duration=15m alertname=ServerDown) ||
			echo "Could not pause the alert about the stopped server" >&2
	fi
}

resume_alert() {
	if [ -n "$silence" ]; then
		docker compose exec -T alertmanager amtool --alertmanager.url=http://127.0.0.1:9093 silence expire "$silence" ||
			echo "The alert about a stopped server is paused for up to 15 minutes" >&2
	fi
}

main "$@"
exit
