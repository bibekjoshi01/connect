1. On your Mac, inside connect-server:

make release

scp .build/connect-server-linux-amd64.tar.gz \
  finora@200.234.39.3:connect-deploy/


2. Connect to the VPS and replace the binaries:

ssh finora@200.234.39.3

sudo systemctl stop connect-server.socket connect-server.service

sudo tar --no-same-owner \
  -xzf "$HOME/connect-deploy/connect-server-linux-amd64.tar.gz" \
  -C /var/www/projects \
  --wildcards \
  'connect-server/bin/*' \
  'connect-server/licenses/*'

3. Apply migrations and start again:

sudo systemd-run --wait --pipe --collect \
  --unit=connect-server-migrate \
  -p User=connect \
  -p Group=connect \
  -p WorkingDirectory=/var/www/projects/connect-server \
  -p EnvironmentFile=/var/www/projects/connect-server/.env \
  /var/www/projects/connect-server/bin/connect-migrate up

4. 

sudo systemctl start connect-server.socket connect-server.service

sudo curl --fail \
  --unix-socket /run/connect-server/api.sock \
  http://localhost/readyz


## WebSocket signaling

Before using mobile signaling, add this exact location inside the existing HTTPS
`server` block in `/etc/nginx/conf.d/connect-server.conf`. Keep the existing REST
location and TLS configuration. This location must use the same private socket:

```nginx
location = /v1/signaling {
    proxy_pass http://unix:/run/connect-server/api.sock;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For "";
    proxy_set_header Forwarded "";
    proxy_buffering off;
    proxy_read_timeout 60s;
    proxy_send_timeout 60s;
}
```

Validate and reload on the VPS:

```bash
sudo nginx -t && sudo systemctl reload nginx
```

Run one API process for this milestone. Presence/call state is in memory; a
restart ends existing calls. No new `.env` settings or migration are required.
This enables foreground signaling only, not audio, TURN or background notifications.
