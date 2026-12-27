#!/bin/bash
# Saves the database to /var/backups/cardsgo and deletes copies older than 14 days. Runs as the user cardsgo.
set -euo pipefail
umask 077

dir=/var/backups/cardsgo
file=$dir/cardgame-$(date +%Y%m%d-%H%M%S).dump
trap 'rm -f "$file.part"' EXIT
pg_dump -Fc cardgame > "$file.part"
mv "$file.part" "$file"
find "$dir" -name 'cardgame-*.dump' -mtime +14 -delete
echo "Saved $file"
