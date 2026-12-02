# Shared API contracts

This folder is the single source of truth for the API boundary between backend
and mobile client. The backend implements these definitions; mobile integration
must follow them. Keep the schemas here instead of duplicating them in either
component. Specifications have no separate running process or deployment.

Operational endpoints are specified in `rest/health-v1.openapi.yaml`:
`/healthz` (liveness), `/readyz` (PostgreSQL/schema readiness), and `/metrics`.
These paths are stable; their schema version is tracked in the contract. Keep
operational endpoints on private ingress; no public operational access is approved.

Current account APIs are specified in `rest/accounts-v2.openapi.yaml`: password
registration, CIDN/password login, profile/rename, logout, password change,
recovery-code replacement and code-only recovery. Account routes are always present and require verified HTTPS; opaque sessions
expire absolutely after seven days.
Successful login revokes the previous session atomically. Recovery resets the
password and returns CIDN/new codes, revokes all sessions and requires normal login.
The v1 WebAuthn contract remains a historical record; its account routes are
retired. See [design and migration boundaries](../docs/development/password-auth.md).

Future reviewed contracts go in `rest/`, `signaling/`, and `media/` when needed.
Use explicit protocol/schema versions, compatibility rules, and golden vectors.
Signaling and media are separate protocols. No session media keys or plaintext audio
may be placed in ordinary signaling. No media wire format is approved yet.

## Repository ownership

These schemas are canonical in `connect-server`. The separate
[client repository](https://github.com/bibekjoshi01/connect-client) references a
pinned revision in its `contracts/README.md`; do not edit a second master copy.
Coordinate request/response and version changes with the client team.
