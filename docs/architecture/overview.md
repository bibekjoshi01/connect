# Server architecture

Current backend: Go password/CIDN authentication, PostgreSQL account/session/
recovery storage, versioned API contracts and bounded HTTPS operations.
Backend auth is approved; manual acceptance and client integration remain pending.
See [stages](../development/stages.md) and
[auth design/approval](../development/password-auth.md).

## Ownership

`backend/` owns the Go process, accounts module, module-owned repository interface,
PostgreSQL adapter, explicit migrations and tests. `contracts/` is the canonical
API boundary. `infrastructure/` provides manual database guidance and future
network-service references. No Docker, Flutter or native engine is required here.

[connect-client](https://github.com/bibekjoshi01/connect-client) owns Flutter UI,
Android Kotlin code and the portable C++ engine foundation. UI stays in Flutter;
Android lifecycle/Keystore/audio routing stays behind Kotlin interfaces; continuous
media work belongs in portable native code. Those implementation details and
builds are owned by the client repository, independently of this server.

## Backend boundaries

`cmd/api` composes validated configuration and Go's HTTP server. Account behavior
owns its storage interface; PostgreSQL implements it. Account/auth code never
depends on the media engine. Add domain modules only with implemented behavior.
Keep the backend a modular monolith.

Account routes are always registered and require HTTPS. Startup requires valid
TLS files. PostgreSQL checks session expiry/revocation on every authenticated
request. Account locks and a unique active-session index serialize replacement,
logout and recovery. Bound requests, KDF work, database deadlines and throttle state.

Migration `00001_auth_accounts.sql` is the fresh-database baseline. Existing
histories need their separately reviewed transition. Migrations run explicitly
with the API stopped; project commands never reset application data. Database
services are installed/managed manually and selected through `DATABASE_URL`.

## Identity and future calling

Keep immutable internal account IDs and permanent unique ten-digit CIDNs excluding
all-identical digits. Usernames are unique and renameable. Login uses CIDN/password;
one active session lasts seven days absolutely. Code-only recovery resets password,
replaces recovery codes and revokes all sessions. No email/SIM/admin bypass.

Account auth and media identity are distinct. Future signaling belongs to the Go
control plane; native encrypted media belongs to the phones and possibly TURN.
No plaintext audio or media keys may enter ordinary signaling. Peer trust,
encryption protocols and key changes need documented approval before implementation.
Redis is deferred. Public TURN, FCM, hosting and Play publishing remain stage-gated.
No guaranteed Android incoming-call delivery claim is supported under force-stop
or other platform restrictions.

Contracts are coordinated with the client team through versioned OpenAPI. Preserve
compatibility for installed clients and review breaking boundaries before publishing.
See [repository separation](../decisions/0004-repository-separation.md) and
[deployment boundaries](deployment.md).
