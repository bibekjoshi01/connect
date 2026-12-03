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

