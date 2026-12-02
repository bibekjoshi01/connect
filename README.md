# Connect

An Android-first app-to-app voice project with a Flutter app, Go backend and
portable C++ engine. The mobile app and backend are built and run separately.

Currently, the backend supports password/CIDN accounts, seven-day sessions and
recovery codes through its [v2 API](contracts/rest/accounts-v2.openapi.yaml). The mobile
app has a local UI preview; account integration and calling are still pending.

## Repository structure

```text
mobile-app/       Flutter UI and Kotlin Android host
backend/          Go API, database migrations and backend tests
native-engine/    Portable C++ engine foundation
infrastructure/   Manual database setup and future TURN reference
contracts/        Shared API definitions for backend and mobile
docs/            Architecture, setup and development guides
```

## Requirements

- **Backend:** Go 1.26.11, Python 3.10+, manually installed PostgreSQL and Make.
- **Mobile:** Flutter 3.47.8, JDK 21, Android SDK and a device or emulator.
- **Native engine:** C++20 compiler and CMake.

See [toolchain setup](docs/development/toolchains.md) for details.

## Run locally

Run these commands from the repository root.

**Start the backend:** install/start PostgreSQL and configure `.env` using the
[manual setup](infrastructure/README.md). On first setup run `make env` and
`make backend-migrate`. Then start the API:

```bash
make backend-run
```

The API uses HTTPS at `API_LISTEN_ADDR` from the environment or `.env`
(default `127.0.0.1:8443`), with authentication always enabled.
Use the same `make backend-run` command and `.env` keys in development and
production. Database URL and TLS paths are required before startup; see the
[backend README](backend/README.md). Check `/healthz` and `/readyz` using trusted HTTPS.

**Run the Android app** in another terminal with a device or emulator connected:

```bash
make mobile-run
```

Explore welcome, profile setup, calls, Call ID entry and appearance settings.
Preview data resets on app restart; no account or call is created.

To build a debug APK, use `make mobile-apk`. The APK is written to
`mobile-app/build/app/outputs/flutter-apk/app-debug.apk`.

Stop the backend with `Ctrl+C`. Manage PostgreSQL with your system service manager.
The generated root `.env` contains local credentials and must stay out of Git.
[.env.example](.env.example) contains backend settings and the optional test database URL.
No separate backend/mobile `.env` is currently loaded; the mobile preview needs
no environment configuration. `make env` preserves existing files, so apply
new template settings to an existing `.env` manually.

## Checks

```bash
make backend-check backend-integration backend-security
make mobile-check
make native-test
```

Buildable components have their own README and Makefile. Database tests require
an empty local `connect_test` database configured as `TEST_DATABASE_URL`. Run `make help` for more commands.
