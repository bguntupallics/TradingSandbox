# Production server

One EC2 instance (Amazon Linux 2023, us-west-2) runs everything. nginx on the host
handles HTTPS and forwards to the Docker containers in `docker-compose.prod.yml`.

Everything that runs on the server is in this repo. Each deploy runs
`setup-host.sh`, which overwrites the server's copies, so make changes here.

| What | In this repo | On the server |
|---|---|---|
| Website routing and HTTPS | `nginx/tradingsandbox.conf` | `/etc/nginx/conf.d/` |
| "Updating" page shown during deploys | `nginx/502.html` | `/usr/share/nginx/html/` |
| Job schedule | `cron/tradingsandbox` | `/etc/cron.d/` |
| The jobs themselves | `*.sh` in this folder | run from `/opt/tradingsandbox` |
| Server, permissions, firewall, backup bucket | `terraform/environments/minimal` | AWS |

The other Terraform environments (`gamma`, `prod`, `data-acq`) describe an
ECS setup that isn't in use.

## Deploys

Every push to `main` runs `.github/workflows/deploy.yml`:

1. All unit tests, type checks and lint must pass.
2. GitHub builds an image for each service that changed and stores it on ghcr.io.
3. `deploy.sh` on the server downloads the images, switches to them, and waits for
   every service to respond. If one doesn't, it goes back to the previous version and
   the deploy is marked as failed.

Services that didn't change keep running. Going back doesn't undo database changes, so
`db/migrate.go` must only make changes the previous version can live with.

To undo a deploy that works but has a bug, `git revert` the commit and push. To run a
deploy again: `gh workflow run deploy.yml`.

## Scheduled jobs (UTC)

| Job | When | Where to look |
|---|---|---|
| `health-check.sh`: restarts unhealthy containers | every minute | `/var/log/tradingsandbox-watchdog.log` |
| `canary.sh`: records whether the public site is up | hourly | CloudWatch `/tradingsandbox/canary` |
| `backup-db.sh`: database backup, kept 7 days | hourly at :20 | `/var/log/tradingsandbox-backup.log`, `s3://tradingsandbox-backups/db-backups/` |
| `disk-cleanup.sh`: clears old Docker data | Sunday 03:00 | `/var/log/tradingsandbox-cleanup.log` |
| Certificate renewal | daily | `certbot-renew.timer`, installed with certbot |

The Go API also runs its own market-hours jobs; see `scheduler/scheduler.go`.

## Not in this repo, on purpose

- **Secrets:** in AWS SSM Parameter Store under `/tradingsandbox/prod/`. Each deploy
  writes them to `.env.prod` on the server with `fetch-secrets.sh`, along with the image tags.
- **HTTPS certificates and keys:** in `/etc/letsencrypt`, issued on the server.
- **SSH keys:** the deploy key is a GitHub Actions secret.
- **The database:** in the `postgres_data` Docker volume, on the server's disk. The disk is
  kept if the server is deleted, and the server can't be deleted without first turning
  off termination protection.

## Common tasks

Get a shell without SSH:

    aws ssm start-session --region us-west-2 --target <instance-id>

Restore a backup (this replaces current data):

    aws s3 cp s3://tradingsandbox-backups/db-backups/<file>.sql.gz .
    docker stop api
    docker exec postgres dropdb -U tradingsandbox tradingsandbox
    docker exec postgres createdb -U tradingsandbox tradingsandbox
    gunzip -c <file>.sql.gz | docker exec -i postgres psql -U tradingsandbox tradingsandbox
    docker start api

Create the HTTPS certificate on a new server, once DNS points to it, then deploy:

    sudo certbot certonly --nginx -d bhargavguntupalli.com -d www.bhargavguntupalli.com
