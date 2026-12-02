# Manual PostgreSQL setup

Install and start PostgreSQL yourself using your system's service manager.
The backend requires a running PostgreSQL server and its connection URL.
No container tooling or infrastructure Make commands are required.

Connect with `psql` as your PostgreSQL administrator. For a new application
role/database, run these once (use existing ones if already configured):

```sql
CREATE ROLE connect LOGIN;
\password connect
CREATE DATABASE connect OWNER connect;
```

`\password` prompts for the password without putting it in a command argument.
Set `DATABASE_URL` in the root `.env` using that role, password, host, port and
database name. URL-encode reserved characters in the username/password. Native
PostgreSQL normally listens on port 5432; use your actual server's port.
Non-production loopback connections may use `sslmode=disable`; production and
remote connections require `sslmode=verify-full` with a trusted matching server.

Configure the API TLS certificate/key paths, then from the repository root:

```bash
make backend-migrate
make backend-run
```

## Integration test database

Integration tests require their own **empty** local database. As an administrator:

```sql
CREATE ROLE connect_test LOGIN;
\password connect_test
CREATE DATABASE connect_test OWNER connect_test;
```

Set `TEST_DATABASE_URL` in the ignored root `.env` to that database's connection
URL, then run `make backend-integration`. Its name must be `connect_test`, its
host must be loopback, and it must differ from `DATABASE_URL`. Tests refuse an
existing schema or a concurrent test run. Successful runs remove their own schema
and migration history, leaving the manually created database available for reuse.
Failed runs retain fixtures for inspection; use a fresh empty test database for
another run. No command creates, stops or deletes your PostgreSQL server.

## Other services

Redis and TURN are not required by backend authentication. The retained coturn
reference belongs to a later media stage. Docker setup is deferred; no Compose
files, service bootstrap scripts or container-based CI remain.
