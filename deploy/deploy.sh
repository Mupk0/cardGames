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
	# Before the backup: the longest step, and a failed build changes nothing
	docker compose build --pull server
	# Stopped before the backup and the migrations: a move saved by the old version in between could be lost
	trap 'echo "The update failed and the server is stopped. Fix the error above and run this script again." >&2' EXIT
	docker compose stop server
	if [ -n "$(docker compose ps --quiet --all postgres)" ]; then
		docker compose up -d --wait postgres
		./deploy/backup.sh
	fi
	docker compose up -d --wait server
	trap - EXIT
	docker image prune --force --filter label=com.docker.compose.project=cardsgo
	docker compose ps
}

main "$@"
exit
