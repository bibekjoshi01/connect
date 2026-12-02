# Connect mobile

Android-only Flutter/Kotlin project generated with Flutter 3.47.8, Dart 3.13.7.
See [toolchains](../docs/development/toolchains.md) for the pinned SDKs.
This folder owns the complete Android app, including Flutter and Kotlin.

This is the application installed on the user's phone. Entry point:
`lib/main.dart`; Android platform host: `android/`. It has its own `pubspec.yaml`,
lockfile, tests and Gradle build. It does not contain or deploy the Go backend.
The native RTC library will eventually be packaged into this app; that bridge
is not implemented yet.

From this directory:

```bash
make run      # Resolve dependencies and launch on a device/emulator
make check    # Lockfile, format, analyzer and widget tests
make apk      # Android debug build
```

The debug APK is `build/app/outputs/flutter-apk/app-debug.apk`. Future Google Play
distribution needs a signed release app bundle and a separate approved release
pipeline. See [deployment boundaries](../docs/architecture/deployment.md).

## Local configuration

This preview does not read `.env` files or call the backend. No mobile-specific
`.env` or API base URL is required yet. The repository-root `.env.example` is for
the backend and local services; database passwords and server private keys do not
belong in the app. Client configuration will be added with backend integration.

## UI preview

The preview now follows the classic iPhone Phone layout: large bold titles,
flat separator lists, blue actions, circular keypad buttons and a compact
Favorites/Recents/Contacts/Keypad tab bar. It defaults to light appearance;
dark and system modes remain available in Settings. It is still an Android app.

Typography uses bundled **Inter 4.1** (Regular, Medium, SemiBold, Bold) on Android,
from the [official release](https://github.com/rsms/inter/releases/tag/v4.1), under
the included `assets/fonts/Inter-LICENSE.txt` SIL Open Font License. Font loading
is offline; no runtime font service is used. Apple platforms select the OS-provided
system font, but no iOS target or iOS validation is part of this change. Apple's
SF font is not embedded: [Apple's font license](https://developer.apple.com/fonts/)
restricts embedding and non-Apple use. Android typography is a close visual
alternative, not a claim of exact SF rendering. Cupertino icon assets are pinned
to `cupertino_icons` 1.0.8. Page text follows accessibility scaling; native-style
tab labels and keypad glyphs retain their compact sizes.

The finishing pass uses shared title spacing, compact contextual toolbar actions,
aligned list separators, grouped recents, lighter contact section labels, inset
settings groups, and Cupertino confirmation dialogs. Call controls distribute
across the available height and scroll on shorter screens. The hex keypad stays
balanced on 320-pixel-wide phones. Preview notices are placed where they clarify
sample data without repeating a banner on every screen.

Screens and flows:

- Welcome and locally validated profile setup/editing.
- Searchable synthetic call history, call details, missed filter and clear-history confirmation from Edit.
- Searchable contacts, add/validation/duplicate detection, details, favorites,
  local blocking/unblocking and removal confirmation.
- Hexadecimal Call ID keypad (0–9 and A–F), paste, delete, hold-to-clear and format errors.
- Call preview with mute/speaker controls and a menu for outgoing, incoming,
  active, reconnecting, ended, failed and busy scenarios. Accept/decline/end/retry
  only change the preview state; the displayed duration is a fixed sample.
- Settings, sample My Call ID/copy, appearance, notification/sound preferences,
  blocked contacts, privacy/device information, help and preview reset confirmation.

All state stays in memory and resets on restart or Reset preview. Sample contacts,
Call IDs and call records are fictional. Username validation does not check
availability or register an account. Notification, sound and blocking controls only
update local design state. No backend requests, authentication, Android permissions,
notifications, sounds, audio, calling or native engine integration are implemented.
Recovery and device transfer remain outside this increment.

Widget tests cover navigation, validation, search/filtering, contact mutations,
keypad limits, clipboard errors, call states, profile editing/reset,
appearance and small screens at 1×, 2× and 3× text sizes, including auxiliary
settings pages. Every call scenario is also checked at 3× text and in landscape.

`dev.connect.connect_mobile` is a provisional identifier. Native RTC packaging
and OS facilities will be introduced in their approved stages. Release signing
is unconfigured; debug keys cannot stand in for production signing.

`lib/app/` contains navigation and local app state; `lib/screens/` contains the
screens; `lib/models/` holds synthetic preview data; `lib/ui/` contains shared styling and widgets. `android/` contains the Kotlin host
and Android lifecycle/build resources; `test/` contains widget tests.
`.flutter-version`, `pubspec.yaml` and `pubspec.lock` belong to this component.
The backend lives in `../backend/` and is a separate process. Shared API schemas
live in `../contracts/`; portable media implementation belongs in
`../native-engine/`. The native bridge will be introduced in a later stage.
