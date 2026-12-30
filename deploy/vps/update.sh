#!/bin/bash
# Installs a release (`make release`) from the standard input: backup, migrations, new version. If something fails,
# the previous version is started again. Installed as /usr/local/sbin/cardsgo-update; GitHub runs it over SSH.
set -euo pipefail
# If the connection breaks, the update must still be finished
trap '' PIPE HUP

root=/opt/cardsgo
say() { echo "$@" || true; }

# record RESULT: cardsgo-monitor shows it, and alerts.gs tells about it in Telegram
version=
record() {
	if echo "$(date +%s) $1 $version" > "$root/last-update.new"; then
		chmod 644 "$root/last-update.new"
		mv "$root/last-update.new" "$root/last-update" || true
	fi
}

exec 9> /run/lock/cardsgo-update.lock
flock --wait 600 9

free=$(df --output=avail -m "$root" | tail -1)
if [ "$free" -lt 500 ]; then
	say "Only $free MB are free on the disk: 500 are needed"
	record untouched
	exit 1
fi

previous=$(readlink "$root/current" || true)
release=$root/releases/$(date +%Y%m%d-%H%M%S)
stopped=

# shellcheck disable=SC2317,SC2329 # called by the trap; the code depends on the version
finish() {
	code=$?
	trap - EXIT
	set +e
	if [ "$code" -ne 0 ]; then
		if [ -n "$stopped" ]; then
			systemctl stop cardsgo
			if [ -n "$previous" ]; then
				use "$previous"
				systemctl start cardsgo
				record returned
				say "The update failed. The previous version is started again: $previous"
			else
				rm -f "$root/current"
				record down
				say "The update failed, and there is no previous version"
			fi
		else
			record untouched
			say "The update failed. The game was not touched"
		fi
		rm -rf "$release"
	fi
	exit "$code"
}
trap finish EXIT

# Replaces the link at once: there is no moment without it
use() {
	ln -sfn "$1" "$root/current.new"
	mv -T "$root/current.new" "$root/current"
}

# The archive comes from outside, so root does not unpack it
install -d -o cardsgo-deploy -g cardsgo-deploy "$release"
runuser -u cardsgo-deploy -- tar -xzf - -C "$release"
for file in server migrate web/dist/index.html migrations/000001_initial_schema.up.sql; do
	if [ ! -f "$release/$file" ]; then
		say "Not a release: there is no $file"
		exit 1
	fi
done
# Not as root: VERSION may be a link to a file that only root can read, and its first line is shown
version=$(runuser -u cardsgo-deploy -- head -1 "$release/VERSION" | head -c 100)
say "Installing $version"

# Stopped before the backup and the migrations: a move saved by the old version in between could be lost
stopped=yes
systemctl stop cardsgo
cd "$release"
output=$(runuser -u cardsgo -- /usr/local/sbin/cardsgo-backup 2>&1) || { say "$output"; exit 1; }
say "$output"
output=$(runuser -u cardsgo -- ./migrate -path migrations \
	-database 'postgres://cardsgo@/cardgame?host=/var/run/postgresql&sslmode=disable' up 2>&1) || { say "$output"; exit 1; }
say "$output"
use "$release"
systemctl start cardsgo

for _ in $(seq 30); do
	if curl -fsS -m 3 -o /dev/null http://127.0.0.1:8080/ready 2> /dev/null && systemctl is-active --quiet cardsgo; then
		stopped=
		# Three versions are enough to return to
		find "$root/releases" -mindepth 1 -maxdepth 1 -type d | sort | head -n -3 | xargs -r rm -rf
		record installed
		say "The new version works"
		exit 0
	fi
	sleep 1
done
say "The new version does not answer:"
say "$(journalctl -u cardsgo -n 20 --no-pager -o cat 2>&1)"
exit 1
