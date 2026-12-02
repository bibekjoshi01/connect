# Separate app and server deployment

Status: current component boundaries and proposed future deployment flow.
The Stage 2 backend and mobile development shell build separately. Production
deployment remains unimplemented and requires later approval.

## Projects and runtime locations

[connect-client](https://github.com/bibekjoshi01/connect-client) owns the Android application. Flutter/Dart and Kotlin run on the
phone. Its `native-engine` is a portable native library intended for inclusion in that
application later; it is not a remotely hosted RTC processing service.

This `connect-server` repository owns the separate Go server in `backend/`. It implements account operations;
authenticated signaling remains a future stage. PostgreSQL stores server data, Redis is optional and
needs a demonstrated use, and coturn provides standard STUN/TURN infrastructure.
Server components do not require a Flutter installation in their release image.

`contracts` holds shared API definitions used by the server and mobile client;
it has no runtime process. `infrastructure` owns independently managed dependency
services. Both live at the repository root, outside application source.
The two repositories have independent builds and deployments. The server owns
the canonical contract and the client pins a reviewed revision.

## Android release flow — future

In the client repository, build the app using the Android SDK/NDK and package its native libraries inside
the application. For development, `make mobile-apk` builds a debug APK that can be
installed directly. For Google Play, configure reviewed release signing and
produce a signed Android App Bundle, then use an approved Play release process.
The release build is not configured in Stage 0.

The app will receive the appropriate environment's public HTTPS/WSS endpoint as
application configuration. A server hostname is not a secret; database passwords,
FCM server credentials and TURN shared secrets must never be packaged in the app.

Reference: [Flutter Android release guide](https://docs.flutter.dev/deployment/android).

## Backend and infrastructure release flow — proposal

Build only the Go module into a host executable. Containerization is deferred
at the reviewer's request; current commands use manually managed PostgreSQL.
Deploy it on separately approved server infrastructure behind HTTPS/WSS ingress.
Configure the API listening address explicitly for the approved host; the current
loopback default is for host development.

Keep PostgreSQL, optional Redis and operational endpoints on private networks;
supply runtime secrets through the approved server configuration mechanism.
Define migrations, readiness checks, backups, monitoring and rollback procedures
before staging. No Compose files or container workflow are currently provided.

coturn needs a separately configured reachable address and UDP relay ports.
It may share an initial approved host or run on another host, subject to capacity,
network and security review. An ordinary HTTP reverse proxy does not provide UDP
TURN relay connectivity. The retained TURN configuration reference does not
establish physical-device or public NAT traversal acceptance.

The intended control path is phone → HTTPS/WSS ingress → Go API → private storage.
The intended media path is encrypted phone-to-phone UDP, or encrypted packets
through TURN. The Go API does not process plaintext audio. These are future
capabilities, not Stage 0 behavior.

## Independent updates

An Android release updates the installed app; an API release updates the server.
A compatible server fix need not require a new Android release, and a UI-only
change need not redeploy the backend. Version contracts and preserve compatibility
for installed app versions; coordinated breaking changes need an explicit plan.

Each repository owns its CI: Go checks here, mobile/native checks in the client. Artifact signing,
environment-specific deployment pipelines, hosting selection, DNS/TLS and public
TURN belong to approved later work. Evaluate costs before selecting or provisioning
hosting or distribution accounts. No paid provider is selected by this proposal.
