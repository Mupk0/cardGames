#!/bin/bash
# Prepares Ubuntu 24.04 for the game without Docker: PostgreSQL, users, the service, backups. See docs/DEPLOYMENT.md.
#   sudo deploy/vps/install.sh https://example.com/games [public key for updates]
# It can be run again: the data and /etc/cardsgo/env stay.
set -euo pipefail
cd "$(dirname "$0")"

url=${1:-}
key=${2:-}
if ! [[ $url =~ ^(https://[A-Za-z0-9.:-]+)((/[A-Za-z0-9._-]+)*)$ ]]; then
	echo "Usage: $0 https://example.com/games [file with the public key for updates]" >&2
	exit 1
fi
origin=${BASH_REMATCH[1]}
path=${BASH_REMATCH[2]}
if [ "$(id -u)" -ne 0 ]; then
	echo "Run it as root" >&2
	exit 1
fi
if [ -n "$key" ] && ! ssh-keygen -l -f "$key" > /dev/null; then
	echo "$key is not a public key" >&2
	exit 1
fi
if [ -n "$(dpkg --audit)" ]; then
	echo "Some packages are not installed completely. Fix them first: dpkg --configure -a && apt-get -f install" >&2
	exit 1
fi

# Settings of a PostgreSQL that already works for something else are not changed
tune=yes
if compgen -G '/etc/postgresql/*/main' > /dev/null && ! compgen -G '/etc/postgresql/*/main/conf.d/cardsgo.conf' > /dev/null; then
	tune=
	echo "PostgreSQL is already here: its settings stay as they are"
fi

# needrestart would restart other services of the machine
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_SUSPEND=1
apt-get update -q
apt-get install -qy --no-install-recommends postgresql curl ca-certificates sudo

if [ -n "$tune" ]; then
	for dir in /etc/postgresql/*/main; do
		install -D -m 644 postgresql.conf "$dir/conf.d/cardsgo.conf"
	done
	systemctl restart postgresql
fi

id cardsgo > /dev/null 2>&1 || useradd --system --home-dir /nonexistent --shell /usr/sbin/nologin cardsgo
id cardsgo-deploy > /dev/null 2>&1 || useradd --system --home-dir /var/lib/cardsgo-deploy --shell /bin/sh cardsgo-deploy
install -d /opt/cardsgo /opt/cardsgo/releases /etc/cardsgo /var/lib/cardsgo-deploy /var/lib/cardsgo-deploy/.ssh
install -d -m 700 -o cardsgo -g cardsgo /var/backups/cardsgo

# The game signs in to the database as the system user cardsgo, without a password
sql() { (cd / && runuser -u postgres -- psql -v ON_ERROR_STOP=1 -tAc "$1"); }
[ -n "$(sql "SELECT 1 FROM pg_roles WHERE rolname = 'cardsgo'")" ] || sql "CREATE ROLE cardsgo LOGIN"
[ -n "$(sql "SELECT 1 FROM pg_database WHERE datname = 'cardgame'")" ] || sql "CREATE DATABASE cardgame OWNER cardsgo"

if [ ! -f /etc/cardsgo/env ]; then
	(
		umask 077
		cat > /etc/cardsgo/env <<EOF
# Settings of the game, see docs/CONFIGURATION.md. After a change: systemctl restart cardsgo
ENV=production
HTTP_ADDR=127.0.0.1:8080
DATABASE_URL=postgres://cardsgo@/cardgame?host=/var/run/postgresql&sslmode=disable
DB_MAX_OPEN_CONNS=10
JWT_SECRET=$(openssl rand -hex 32)
ALLOWED_ORIGINS=$origin
PUBLIC_URL=$url
HTTPS_ONLY=true
TRUST_PROXY=1
METRICS_ADDR=127.0.0.1:9090

# Mail server for resetting forgotten passwords; port 465 or 587
#SMTP_ADDR=smtp.example.com:587
#SMTP_USERNAME=
#SMTP_PASSWORD=''
#MAIL_FROM='Cards for Two <game@example.com>'
EOF
	)
elif ! grep -qxF "PUBLIC_URL=$url" /etc/cardsgo/env; then
	echo "/etc/cardsgo/env has another PUBLIC_URL and is not changed" >&2
fi

# Added later than the rest: an older file does not have it
if ! grep -q '^METRICS_ADDR=' /etc/cardsgo/env; then
	printf '\n# For cardsgo-monitor\nMETRICS_ADDR=127.0.0.1:9090\n' >> /etc/cardsgo/env
	echo "The metrics are turned on. They will work after: systemctl restart cardsgo"
fi

install -m 755 update.sh /usr/local/sbin/cardsgo-update
install -m 755 backup.sh /usr/local/sbin/cardsgo-backup
install -m 755 monitor.sh /usr/local/sbin/cardsgo-monitor
install -m 644 ./*.service ./*.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --quiet cardsgo
systemctl enable --quiet --now cardsgo-backup.timer cardsgo-monitor.timer

# The key for updates can run only cardsgo-update, whatever it asks for
echo 'cardsgo-deploy ALL=(root) NOPASSWD: /usr/local/sbin/cardsgo-update ""' > /etc/sudoers.d/cardsgo.new
visudo -cqf /etc/sudoers.d/cardsgo.new
chmod 440 /etc/sudoers.d/cardsgo.new
mv /etc/sudoers.d/cardsgo.new /etc/sudoers.d/cardsgo
if [ -n "$key" ]; then
	echo "restrict,command=\"sudo -n /usr/local/sbin/cardsgo-update\" $(head -1 "$key")" > /var/lib/cardsgo-deploy/.ssh/authorized_keys
fi

if [ -d /etc/nginx/snippets ]; then
	# Without the key nginx does not show the state of the server; alerts.gs has the same one
	key_file=/etc/nginx/snippets/cardsgo-status-key.conf
	if [ ! -f "$key_file" ]; then
		(umask 077 && echo "set \$cardsgo_status_key $(openssl rand -hex 32);" > "$key_file")
	fi
	echo "STATUS_KEY for the alerts (docs/MONITORING.md) is in $key_file"
	if [ -n "$path" ]; then
		sed "s#/games#$path#g" ../nginx/cardsgo-path.conf > /etc/nginx/snippets/cardsgo-path.conf
		echo "Now add to the server block of $origin in nginx, if it is not there yet: include snippets/cardsgo-path.conf;"
	else
		echo "Now set up nginx for the whole domain with deploy/nginx/cardsgo.conf, if you have not yet: see docs/DEPLOYMENT.md"
	fi
	echo "Then: nginx -t && systemctl reload nginx"
fi
echo "Ready for the first release"
