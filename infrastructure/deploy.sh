#!/bin/bash
# Switches the server to the version of the repo that is checked out, and back to
# the previous version if the new one doesn't work.
#
# Run on the server by .github/workflows/deploy.yml, which has already built the
# images. Usage: infrastructure/deploy.sh <commit to go back to>

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
PREVIOUS=${1:?usage: deploy.sh <commit to go back to>}

compose() {
    docker-compose -f docker-compose.prod.yml -f docker-compose.cloudwatch.yml --env-file .env.prod "$@"
}

# Waits up to two minutes for every service to respond
wait_until_healthy() {
    local url attempt
    for url in localhost:8080/actuator/health localhost:8000/health localhost:3000/health; do
        for attempt in {1..60}; do
            curl -sf -m 3 -o /dev/null "$url" && continue 2
            sleep 2
        done
        echo "ERROR: no healthy response from $url" >&2
        return 1
    done
}

# The running version is untouched until all new images have been downloaded
update() {
    infrastructure/fetch-secrets.sh &&
        compose pull --quiet api data-acq frontend &&
        compose up -d --remove-orphans &&
        wait_until_healthy
}

roll_back() {
    echo "ERROR: deploy failed, going back to $PREVIOUS" >&2
    compose logs --tail 30 api data-acq frontend >&2 || true
    git reset --hard "$PREVIOUS"
    mv .env.prod.previous .env.prod
    compose up -d --remove-orphans
    wait_until_healthy
    echo "The previous version is running again" >&2
}

# A function, so bash has read all of it before roll_back changes this file
main() {
    # Keeps health-check.sh from restarting containers while they are being replaced
    exec 9<.
    flock 9

    cp -p .env.prod .env.prod.previous
    if ! update; then
        roll_back
        exit 1
    fi
    rm .env.prod.previous

    # Install cron jobs and nginx config from the repo
    sudo infrastructure/setup-host.sh

    # Older versions stay available on ghcr.io
    docker image prune -af >/dev/null

    echo "Deploy complete:"
    compose ps
    exit
}

main
