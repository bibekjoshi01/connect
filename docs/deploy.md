# Update the existing VPS

Existing manual PostgreSQL, systemd service/socket and HTTPS Nginx setup is assumed.
Build from the current local checkout. This VPS uses the Linux amd64 archive.
The archive contains binaries, public notices and `.env.example`; Nginx/systemd
files are managed on the VPS. Never upload the local `.env` or private keys.

## 1. Build and upload from your Mac

From `connect-server`:

```bash
make release
ssh finora@200.234.39.3 'mkdir -p ~/connect-deploy'
scp .build/connect-server-linux-amd64.tar.gz finora@200.234.39.3:connect-deploy/
ssh finora@200.234.39.3
```

## 2. Replace binaries on the VPS

Keep the existing `.env`, certificates, database and service files:

```bash
sudo systemctl stop connect-server.socket connect-server.service
sudo cp -p /var/www/projects/connect-server/bin/connect-api /var/www/projects/connect-server/bin/connect-api.previous
sudo tar --no-same-owner \
  -xzf "$HOME/connect-deploy/connect-server-linux-amd64.tar.gz" \
  -C /var/www/projects \
  --wildcards \
  'connect-server/bin/*' \
  'connect-server/licenses/*'
sudo systemctl start connect-server.socket connect-server.service
sudo systemctl status connect-server.service --no-pager -l
sudo curl --fail --unix-socket /run/connect-server/api.sock http://localhost/readyz
```

This voice-relay update needs no new migration or `.env` setting. For future schema
updates, apply migrations before restarting; never reset the application database.

## 3. Enable WebSocket forwarding in Nginx

Edit `/etc/nginx/conf.d/connect-server.conf`. Replace the old signaling WebSocket location with this location inside the existing
HTTPS `server` block for `connect.bibekjoshi01.com.np`, next to the REST location.
Keep the existing REST and TLS configuration:

```nginx
location ~ ^/v1/(signaling|calls/[0-9a-f-]+/media)$ {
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
curl --max-time 10 -i https://connect.bibekjoshi01.com.np/v1/signaling
```

The unauthenticated request should return JSON `401` with `{"error":"unauthorized"}`.
This proves routing/auth are reachable, not that a WebSocket upgrade or a full call
works. If needed, inspect `sudo journalctl -u connect-server.service -n 30 --no-pager`.

## 4. Test the current app on two phones

From `connect-client` on your Mac, build `make apk` and install
`app/build/app/outputs/flutter-apk/app-debug.apk` on both phones. Use different
accounts. Keep both apps open and both phones unlocked. If a connection banner
appears, tap Connect. Dial the other CIDN; the receiver should see an incoming-call
screen. Test accept/reject, caller cancellation and hang-up in both directions.

The updated native app supports foreground two-way voice through the trusted TLS
relay. No audible ringtone/vibration is implemented. Acceptance alone is not an
audio connection; both sides must grant microphone permission and attach media. Background/locked-screen delivery is not implemented. Test these
phone behaviors explicitly; local interoperability tests do not establish them.
Run one API process for this milestone: presence/call state is in memory and a
restart ends existing calls. Redis and TURN are not required for this stage.
