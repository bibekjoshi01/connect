# Server project rules

- Work stage by stage. Follow `docs/development/stages.md`; current backend auth is approved, manual acceptance remains pending, and later stages require review. The repository split authorizes no new features.
- Read `docs/architecture/overview.md` and `docs/development/stages.md` before changing architecture.
- This repository owns the Go backend, canonical contracts and server operations. Flutter/Kotlin and the portable C++ engine live in `connect-client`; backend builds must not depend on them.
- Keep the Go backend a modular monolith; add domain modules only when implemented.
- Account/auth code must not depend on the media engine. Storage uses module-owned interfaces.
- Version shared contracts in `contracts`. Coordinate boundary changes with the client team; signaling must never carry plaintext audio or media keys.
- Never invent crypto or compose an ad hoc handshake. Protocols, trust models and security changes require documented human approval before implementation.
- Never commit secrets, private keys, credentials, tokens, audio or production configuration. Never disable TLS verification.
- Preserve the one-active-device/session invariant and atomic revocation in future identity work.
- Keep authentication always enabled and retain mandatory verified HTTPS.
- Do not claim guaranteed incoming-call delivery under Android force-stop or platform restrictions.
- Pin dependencies, keep logs free of sensitive data, validate inputs, bound resources and use timeouts.
- Run relevant Makefile checks; report checks that could not run honestly.
- PostgreSQL setup is manual. Do not reintroduce Docker or automatically reset databases.
- Integration tests may mutate only the dedicated empty local `connect_test` database, never the application database.
- Avoid placeholder modules and speculative abstractions. Document non-obvious decisions.
- Do not provision paid services, deploy or add account-takeover bypasses.
