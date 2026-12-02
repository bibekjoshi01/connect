# Server toolchains

- Go language floor **1.26.0**, pinned build toolchain **1.26.11**.
- Python **3.10+** for the shared environment launcher and its standard-library tests.
- Manually installed PostgreSQL; native integration is verified with major version 16.
- Make, Bash, Git and curl for build commands and manual HTTPS verification.

Direct Go dependencies/checksums are pinned in `backend/go.mod` and `backend/go.sum`:
UUID, pgx, Goose, x/crypto (Argon2id) and x/text (NFC).
The vulnerability scanner is pinned in `backend/Makefile`.
Use `make backend-check backend-integration backend-security`.

The API always requires HTTPS and valid TLS files. PostgreSQL roles/databases and
server lifecycle are manual; [setup](../../infrastructure/README.md) describes the
application database and separate empty `connect_test` fixture.

Server CI uses host PostgreSQL on Ubuntu 24.04 and generates a CI-only database
role/password. GitHub Actions and Go are pinned in `.github/workflows/validate.yml`.
Remote CI execution is distinct from local validation.

Flutter, Kotlin/Android, NDK and C++ toolchains are owned by
[connect-client](https://github.com/bibekjoshi01/connect-client/blob/main/docs/development/toolchains.md)
and are not prerequisites for backend builds. No Docker is required.
