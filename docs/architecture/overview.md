# Architecture review — Stage 0

Status: Stage 1 reviewed on 2026-10-28. The previous WebAuthn backend was
approved/implemented on 2026-11-18. On 2026-12-02 the reviewer authorized its
replacement with the [password/CIDN backend](../development/password-auth.md),
including code-only recovery and automated tests. Manual/mobile acceptance is
pending. This supersedes the former passwordless and delayed-recovery policies
for account authentication only; media security remains separately gated.

## Technology choices

- Flutter/Dart: UI, navigation, and application state. Pin the SDK and commit
  `pubspec.lock`. No UDP or continuous media processing in the UI isolate.
- Kotlin: Android lifecycle, Keystore, audio focus/routing, FCM delivery, and
  Telecom integration through explicit platform interfaces in later stages.
  Android recommends self-managed Core-Telecom for standalone calling apps:
  https://developer.android.com/develop/connectivity/telecom
- C++20/CMake: portable native RTC library. Stage 0 compiles build metadata only;
  it is not an audio or networking implementation. Opus, Android audio, reviewed
  crypto, and STUN/TURN will be integrated separately after approval.
- Go: standard-library HTTP process in a modular monolith; no framework required.
  `connect.local/api` is a local module name, not an internet domain dependency.
- PostgreSQL: bounded pgx/database/sql connectivity, explicit Goose migrations,
  and read-only dependency readiness. The single `00001_auth_accounts.sql`
  migration creates the schema, password accounts, sessions, recovery codes and
  bounded shared throttle buckets on a fresh database. Earlier migration histories
  require a separate reviewed transition; existing data is not automatically reset.
  PostgreSQL is installed/started manually and selected through `DATABASE_URL`.
- Redis: deferred and not connected to the API. Its later use must be justified;
  it cannot be the source of truth for device revocation.
- coturn: retained configuration reference for later STUN/TURN work. No current
  service bootstrap or custom relay.
- FCM and HTTPS/WSS ingress: deferred until their stages. Caddy versus Nginx is
  undecided; Stage 0 HTTP is loopback development only.

## Repository components

The independent source projects are `mobile-app/`, `backend/` and `native-engine/`.
Shared API definitions live in top-level `contracts/`; manual service setup
guidance and future network references live in top-level `infrastructure/`. Mobile and backend
follow the same versioned API definitions. Each buildable component owns its
Makefile and README; the root coordinates them. See the
[component layout decision](../decisions/0003-component-layout.md) for ownership
and how the app/library/server fit together.

## Boundaries and dependencies

`mobile-app/lib` owns presentation: `app/` handles navigation and local state,
`screens/` contains views and `ui/` holds shared styling/widgets. Future feature modules depend on narrow
application/native interfaces. Kotlin platform code owns OS concerns; a future
FFI/JNI bridge delegates media to `native-engine`. The engine has no Flutter,
account database, or backend dependency. The bridge and packaging are deferred.

`backend/cmd/api` composes configuration and HTTP transport. The accounts
module owns its repository interface; its PostgreSQL adapter implements it.
Password authentication uses pinned Argon2id, without a media-engine dependency.
Account routes are always registered and require HTTPS; the API cannot start
without a valid TLS certificate/key pair. Session expiry/revocation are checked
in PostgreSQL on every authenticated request. Account locks and a unique session
index enforce atomic replacement of the previous session on successful login.
Future domain modules follow the same storage ownership boundary.
REST and authenticated WebSockets form the control plane. Direct UDP/TURN carries
encrypted media; the server and relay must never obtain media decryption keys.

Versioned shared contracts live in `contracts/`. Add domain directories and
protocol contracts only with real implementations. No empty speculative modules.
See `../decisions/0002-backend-foundation.md` for Stage 1 configuration, timeouts,
pooling, migration locking, error redaction and operational endpoint boundaries.

## Identity invariants carried forward

Immutable internal account ID; renameable unique username; random permanent
unique ten-digit CIDN excluding all-identical digits. Registration uses a password;
login uses CIDN/password. Exactly one active session, seven-day absolute expiry,
atomic replacement on successful login. Ten single-use recovery codes authorize
password reset without knowing CIDN; successful reset returns CIDN/new codes and
revokes every session. No SIM/email/SMS or administrator recovery bypass.
Bearer-session authority does not prove physical device possession. Mobile
persistence must be Keystore-protected behind Kotlin interfaces; it is not yet
integrated. Account authentication does not establish future E2EE peer identity.

## Risks and approval gates

- Custom RTC increases engineering and validation effort: pacing, audio deadlines,
  jitter, loss, NAT, congestion, battery, and Android lifecycle require real-device
  measurements. No WebRTC engine is allowed.
- App-to-app lookup needs abuse prevention without turning random Call IDs into
  an account enumeration API. Numeric CIDN allocation is approved; public lookup remains deferred.
- An untrusted signaling server can substitute first-contact identity keys unless
  users authenticate them independently. See `../security/review-gates.md`.
- Android force-stop, disabled notifications, OEM restrictions, and unavailable
  networks prevent delivery guarantees. FCM is a coordination aid, not delivery
  proof. Review current platform requirements again before Stage 11.
- Audio reconstruction will eventually expose a receiver-local observer interface
  with bounded work outside the playback deadline. No AI or detector is added now.
- Minimum Android version and final package identifier need product review. The
  generated identifier is provisional; release signing is not configured.

No paid infrastructure or external account is required for Stage 0. Later FCM
needs a Firebase project; GitHub-hosted CI needs a repository/account and may use
billable minutes beyond allowances. Public TURN needs reachable infrastructure,
bandwidth, DNS/TLS and monitoring; staging and Play distribution need separate
cost/account approval. Nothing is provisioned or purchased by this bootstrap.
