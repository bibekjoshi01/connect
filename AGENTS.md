# Server development guidance

Read [README.md](README.md) for setup and [docs/development.md](docs/development.md)
for auth invariants, migrations and testing.

- This repo owns the Go backend and canonical OpenAPI contracts. Flutter/Android and the native engine live in `connect-client`.
- Keep the server a modular monolith. Add packages when behavior requires them; keep storage behind account-owned interfaces.
- Update implementation, contracts and relevant tests together when API behavior changes. Coordinate compatibility with the client team.
- Preserve permanent CIDNs, renameable unique usernames, one active session, seven-day absolute expiry and atomic recovery/revocation.
- Keep authentication enabled. Development HTTP must stay on loopback; production/test require HTTPS directly or via Nginx on the permission-restricted systemd Unix socket. Trust proxy headers only on that socket. Never disable TLS verification or invent cryptography/handshakes.
- Never commit or log secrets, passwords, tokens, recovery codes, private keys or production configuration. Only `certs/.gitkeep` belongs in Git.
- Validate inputs, bound resources and use timeouts. Keep generic authentication errors and existing abuse limits.
- PostgreSQL is managed manually. Do not add Docker or reset application databases automatically.
- Integration tests may mutate only a dedicated empty local `connect_test` database.
- Run `make check` for Go changes and `make integration` for database/auth behavior. Run `make security` for dependency changes. Report checks that could not run.
- Do not claim deployment, mobile integration or manual acceptance based on backend tests.

- Foreground signaling lives in `src/signaling`; maintain `contracts/signaling/v1.md` with behavior. Use server-derived identity and live session checks. Keep bounded queues, deadlines, single-process ownership and participant-only transitions. Never equate acceptance with connected audio.
- Connect implements its own native VoIP pipeline; do not add WebRTC or a complete calling SDK. Use reviewed protocol/crypto libraries rather than inventing cryptography.
