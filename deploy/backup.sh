#!/bin/sh
# Saves the database to backups/ and deletes copies older than BACKUP_DAYS (14) days.
set -eu
cd "$(dirname "$0")/.."
umask 077
mkdir -p backups

file="backups/cardgame-$(date +%Y%m%d-%H%M%S).dump"
trap 'rm -f "$file.part"' EXIT
docker compose exec -T postgres pg_dump -U postgres -Fc cardgame > "$file.part"
mv "$file.part" "$file"
find backups -name 'cardgame-*.dump' -mtime "+${BACKUP_DAYS:-14}" -delete
echo "Saved $file"
