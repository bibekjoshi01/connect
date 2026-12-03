# Deploy with Nginx and systemd

Ubuntu/Debian, Nginx workers running as `www-data`, and x86-64 Linux are assumed.
Replace `api.example.com` with your real domain. Point its DNS directly to this
server and allow public TCP 80/443. Do not enable a CDN proxy until its real-IP
trust policy is configured. PostgreSQL must already have a production database,
role and a working `sslmode=verify-full` URL; keep port 5432 private.

Nginx owns public HTTPS. systemd owns the private Unix socket and passes it to the
compiled Go process. Only Nginx's overwritten headers on that socket are trusted.
There is no public plain-HTTP backend listener or additional auth-disable flag.

## Files to keep on the server

```text
/var/www/projects/connect-server/
  bin/connect-api
  bin/connect-migrate
  .env                           Private production settings
  .env.example
  licenses/                      Required dependency notices
  infra/nginx/connect-server.http.conf
  infra/nginx/connect-server.conf
  infra/systemd/connect-server.service
  infra/systemd/connect-server.socket
  certs/postgres-ca.crt           Only if the database uses a private CA
```

The source tree, Go, Python and Make are not needed to run these binaries.
API certificates stay in `/etc/letsencrypt`; the application does not read them.
The runtime socket is `/run/connect-server/api.sock`, created by systemd.

## 1. Build and upload from your computer

From the repository root. For an ARM64 VPS, use `make release RELEASE_ARCH=arm64`
and upload the corresponding `arm64` archive:

```bash
make release
scp .build/connect-server-linux-amd64.tar.gz YOUR_SSH_USER@YOUR_SERVER_IP:/tmp/
```

Do not include your local `.env`, keys or database data in the archive.

## 2. Prepare the VPS

Run these commands on the server. The account-creation command is only needed once:

```bash
sudo apt-get update
sudo apt-get install -y nginx certbot ca-certificates
getent group connect || sudo groupadd --system connect
getent passwd connect || sudo useradd --system --gid connect --home-dir /nonexistent --shell /usr/sbin/nologin connect
sudo install -d -o root -g root -m 0755 /var/www/projects
sudo tar --no-same-owner -xzf /tmp/connect-server-linux-amd64.tar.gz -C /var/www/projects
cd /var/www/projects/connect-server
sudo install -o root -g connect -m 0640 .env.example .env
sudoedit .env
```

Set these values in `.env`; use your actual production database URL:

```dotenv
APP_ENV=production
API_LISTEN_ADDR=unix:/run/connect-server/api.sock
DATABASE_URL=postgres://connect_backend:URL_ENCODED_PASSWORD@DB_HOST:5432/connect_db?sslmode=verify-full
API_TLS_CERT_FILE=
API_TLS_KEY_FILE=
```

Keep the database pool/deadline defaults from the example. `TEST_DATABASE_URL`
is unused here. For a private database CA, add `&sslrootcert=/var/www/projects/connect-server/certs/postgres-ca.crt`
to the URL and install that CA certificate so `connect` can read it. With local
PostgreSQL, the database's TLS certificate must match the URL's hostname too.
Do not copy the development `sslmode=disable` URL into production.

## 3. Install the service and socket

```bash
sudo install -o root -g root -m 0644 infra/systemd/connect-server.service /etc/systemd/system/
sudo install -o root -g root -m 0644 infra/systemd/connect-server.socket /etc/systemd/system/
sudo systemd-analyze verify /etc/systemd/system/connect-server.service /etc/systemd/system/connect-server.socket
sudo systemctl daemon-reload
sudo systemd-run --wait --pipe --collect --unit=connect-server-migrate \
  -p User=connect -p Group=connect \
  -p WorkingDirectory=/var/www/projects/connect-server \
  -p EnvironmentFile=/var/www/projects/connect-server/.env \
  /var/www/projects/connect-server/bin/connect-migrate up
sudo systemctl enable --now connect-server.socket connect-server.service
sudo systemctl status connect-server.service --no-pager
sudo curl --fail --unix-socket /run/connect-server/api.sock http://localhost/readyz
```

Run the compiled API through systemd here; `make run` remains the local-development
command. systemd supplies the socket and environment file, and restarts crashes.

## 4. Install Nginx and obtain HTTPS

Set your domain in this server terminal:

```bash
DOMAIN=api.example.com
sudo install -d -o root -g root -m 0755 /var/www/letsencrypt
sed "s/api\.example\.com/$DOMAIN/g" infra/nginx/connect-server.http.conf | sudo tee /etc/nginx/sites-available/connect-server >/dev/null
sudo ln -sfn /etc/nginx/sites-available/connect-server /etc/nginx/sites-enabled/connect-server
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
sudo certbot certonly --webroot -w /var/www/letsencrypt -d "$DOMAIN" \
  --deploy-hook 'systemctl reload nginx'
sed "s/api\.example\.com/$DOMAIN/g" infra/nginx/connect-server.conf | sudo tee /etc/nginx/sites-available/connect-server >/dev/null
sudo nginx -t
sudo systemctl reload nginx
sudo systemctl enable --now certbot.timer
sudo certbot renew --dry-run
```

The bootstrap site serves only ACME challenges until the certificate exists.
Renewal reloads Nginx; no application certificate copying or restart is needed.
The final site forwards only `/v1/`. `/docs`, `/metrics`, `/readyz`, `/healthz`,
`.env` and all other paths are inaccessible publicly. Operational checks remain
available through the private socket. The safe Nginx access log includes only
status/timing, never raw request URIs, client addresses or headers; vhost error
logging is disabled because Nginx error messages can contain those values.

## 5. Verify and operate

```bash
curl -i "https://$DOMAIN/v1/me"       # 401: API is reachable and auth is enabled
curl -i "https://$DOMAIN/docs"        # 404
sudo curl --fail --unix-socket /run/connect-server/api.sock http://localhost/readyz
sudo curl --fail --unix-socket /run/connect-server/api.sock http://localhost/metrics
sudo journalctl -u connect-server.service -f
```

## Later updates

Upload the new archive, then stop **both** units before replacing binaries or
migrating. Leaving the socket active can restart the service on an incoming request.
Preserve the existing `.env`; the archive does not contain or replace it.

```bash
sudo systemctl stop connect-server.socket connect-server.service
sudo tar --no-same-owner -xzf /tmp/connect-server-linux-amd64.tar.gz -C /var/www/projects
sudo systemd-run --wait --pipe --collect --unit=connect-server-migrate \
  -p User=connect -p Group=connect \
  -p WorkingDirectory=/var/www/projects/connect-server \
  -p EnvironmentFile=/var/www/projects/connect-server/.env \
  /var/www/projects/connect-server/bin/connect-migrate up
sudo systemctl start connect-server.socket connect-server.service
sudo curl --fail --unix-socket /run/connect-server/api.sock http://localhost/readyz
```

When changing unit files, reinstall them and run `systemctl daemon-reload`.
When changing Nginx config, validate with `nginx -t` before reloading. Keep database
backups off the VPS and verify restores separately; updates never reset app data.

Implementation references: [Nginx Unix upstreams](https://nginx.org/en/docs/http/ngx_http_proxy_module.html),
[systemd inherited sockets](https://www.freedesktop.org/software/systemd/man/latest/sd_listen_fds.html),
[Certbot webroot and renewal](https://eff-certbot.readthedocs.io/en/stable/using.html#webroot).
