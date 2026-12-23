#!/bin/bash
# Brings the production server's own configuration in line with this repo: cron
# jobs and nginx. Run by every deploy, as root. Safe to run repeatedly.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

# --- Cron jobs ---

# Amazon Linux 2023 has no cron daemon by default, so without this the job files
# are silently ignored
if ! rpm -q cronie >/dev/null; then
    dnf install -y -q cronie
fi
systemctl enable --now crond

install -m 644 -o root -g root cron/tradingsandbox /etc/cron.d/tradingsandbox
# Replaced by the single file above
rm -f /etc/cron.d/tradingsandbox-{backup,canary,cleanup,watchdog}

# --- nginx ---

CONF=/etc/nginx/conf.d/tradingsandbox.conf

if [ ! -d /etc/letsencrypt/live/bhargavguntupalli.com ]; then
    echo "No certificate yet, skipping nginx. See infrastructure/README.md to create one."
    exit 0
fi

install -m 644 nginx/502.html /usr/share/nginx/html/502.html

if ! cmp -s nginx/tradingsandbox.conf "$CONF"; then
    BACKUP=$(mktemp)
    [ -f "$CONF" ] && cp "$CONF" "$BACKUP"
    install -m 644 nginx/tradingsandbox.conf "$CONF"
    if nginx -t; then
        systemctl reload nginx
        echo "nginx config updated"
    else
        # Leave the working config in place so a later reload can't take the site down
        cp "$BACKUP" "$CONF"
        echo "ERROR: new nginx config is invalid, kept the old one" >&2
        exit 1
    fi
fi
