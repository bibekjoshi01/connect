# 0004 — Separate client and server repositories

Date: 2026-12-02. Approved by the reviewer supplying the two GitHub URLs and
instructing: "now push respective codes to them".

## Decision

- `connect-server` retains the existing repository history and owns `backend/`,
  `contracts/`, manual infrastructure guidance and backend CI.
- `connect-client` owns `mobile-app/`, `native-engine/`, client guidance and
  mobile/native CI. Flutter and the portable C++ project keep their independent
  component boundaries; native packaging is still pending.
- Client history is extracted from the existing mobile/native paths using Git's
  path-filtered export/import. The extracted source trees are checked against the
  original before editing repository documentation.
- Keep `contracts/` authoritative in the server repository. The client references
  a pinned server revision instead of editing a second master specification.
- Root Make commands and CI only build/test the components owned by their repo.
  The server needs no Flutter/Android/C++ tools; client builds need no Go/PostgreSQL.
- Server private `.env`, TLS keys, certificates and database configuration are
  not copied to the client repository. Existing local server paths are preserved.
  Remaining ignored client build/local state is retained in an ignored client backup.

## Scope

This is a source/build/ownership split, not new mobile auth integration, media,
public hosting, release publication or a security protocol change. Existing stage
approvals and pending acceptance still apply. Both teams coordinate contract changes
before implementation. The backend team will own separately approved server/TURN
operations; the client team owns Android and native-media integration.

## Repositories

- https://github.com/bibekjoshi01/connect-server
- https://github.com/bibekjoshi01/connect-client

No existing server branch history is rewritten or force-pushed. Private local state
stays ignored. Validation and publication results are recorded after the split checks.


## Validation — 2026-12-02

- Server: `make backend-check`, isolated native PostgreSQL/HTTPS integration and
  `make backend-security` passed. No reachable/imported-package vulnerability was
  reported; one unrelated required-module advisory remains in the scanner output.
- Client: lockfile enforcement, Dart formatting/analyzer and all 19 widget tests
  passed. A debug Android APK built from the new checkout.
- Portable native library: formatter, host CMake build/CTest and Android arm64
  cross-compilation with the pinned NDK passed. Android `lintDebug` also passed.
- Both CI workflows parsed with only the owning repository's jobs. Shell/embedded
  Python syntax, documentation links, source ownership and diff checks passed.
- Extracted client/native source matched the original trees exactly before
  documentation edits; runtime source and lockfiles remain byte-identical.
- Private environment, TLS keys, SDK local properties and generated build state
  remain excluded from both publication trees. The private server setup was not
  moved or changed, and the application database was not used by the tests.

The existing Android toolchain emits SDK XML/Gradle/Kotlin deprecation warnings;
these did not fail checks and were not changed as part of the source split.
No physical-device auth/calling acceptance or remote CI execution is claimed.

Client extraction/publication commit: [eb750cb](https://github.com/bibekjoshi01/connect-client/commit/eb750cb4f62eee5edd146d6ecbac9b83246cfbf5).
