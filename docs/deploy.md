# Deployment

Deploy Connect Server to the VPS behind Nginx using a systemd socket and a Unix socket.

## Prerequisites

- Nginx, systemd service/socket files and `/var/www/projects/connect-server` are already set up on the VPS.
- `/var/www/projects/connect-server/.env` exists on the VPS.
- The `connect` system user and group exist.
- The `~/connect-deploy/` directory exists on the VPS. Create it once if missing:

  ```bash
  ssh finora@200.234.39.3 'mkdir -p ~/connect-deploy'
  ```

## 1. Build and upload (local machine)

From the `connect-server` repository root on your Mac:

```bash
make release

scp .build/connect-server-linux-amd64.tar.gz \
  finora@200.234.39.3:connect-deploy/
```

## 2. Stop the service and replace binaries (VPS)

```bash
ssh finora@200.234.39.3
```

Stop the socket first, then the service, so no new connections start during the update:

```bash
sudo systemctl stop connect-server.socket connect-server.service
```

Extract only `bin/` and `licenses/`. Your `.env` and other server files are not touched:

```bash
sudo tar --no-same-owner \
  -xzf "$HOME/connect-deploy/connect-server-linux-amd64.tar.gz" \
  -C /var/www/projects \
  --wildcards \
  'connect-server/bin/*' \
  'connect-server/licenses/*'
```

## 3. Apply database migrations (VPS)

Run the migration as the `connect` user with the production `.env`:

```bash
sudo systemd-run --wait --pipe --collect \
  --unit=connect-server-migrate \
  -p User=connect \
  -p Group=connect \
  -p WorkingDirectory=/var/www/projects/connect-server \
  -p EnvironmentFile=/var/www/projects/connect-server/.env \
  /var/www/projects/connect-server/bin/connect-migrate up
```

> If this step fails, do **not** start the service. Fix the error and run this step again.

## 4. Start the service and verify (VPS)

```bash
sudo systemctl start connect-server.socket connect-server.service

sudo curl --fail \
  --unix-socket /run/connect-server/api.sock \
  http://localhost/readyz
```

`curl --fail` exits with an error if `/readyz` does not return a success status.

## Troubleshooting

```bash
# Service status and recent logs
sudo systemctl status connect-server.socket connect-server.service
sudo journalctl -u connect-server.service -n 100 --no-pager

# Migration logs
sudo journalctl -u connect-server-migrate -n 100 --no-pager
```
