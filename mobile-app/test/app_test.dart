import 'package:connect_mobile/app/connect_app.dart';
import 'package:connect_mobile/screens/call_preview_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

const sampleCallId = '0123456789abcdef0123456789abcdef';
Future<void> tapVisible(WidgetTester tester, Finder finder) async {
  await tester.pumpAndSettle();
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

Future<void> enterPreview(WidgetTester tester, {String name = 'alice'}) async {
  await tapVisible(tester, find.byKey(const ValueKey('get-started')));
  await tester.enterText(find.byKey(const ValueKey('username-field')), name);
  await tapVisible(tester, find.byKey(const ValueKey('continue-profile')));
}

Future<void> menu(WidgetTester tester, String key) async {
  final target = find.byKey(ValueKey(key));
  if (target.evaluate().isEmpty) {
    await tapVisible(tester, find.byKey(const ValueKey('calls-tab')));
  }
  await tapVisible(tester, target);
}

Future<void> dial(WidgetTester tester, String value) async {
  for (final character in value.split('')) {
    await tapVisible(tester, find.byKey(ValueKey('dial-$character')));
  }
}

void main() {
  testWidgets('welcome validates a local profile without registering it', (
    tester,
  ) async {
    await tester.pumpWidget(const ConnectApp());
    expect(
      find.text('Explore the design. No account or calls will be created.'),
      findsOneWidget,
    );
    await tapVisible(tester, find.byKey(const ValueKey('get-started')));
    for (final name in ['', 'bad name', '12alice']) {
      await tester.enterText(
        find.byKey(const ValueKey('username-field')),
        name,
      );
      await tapVisible(tester, find.byKey(const ValueKey('continue-profile')));
      expect(find.textContaining('Use 3–32'), findsOneWidget);
    }
    await tester.enterText(
      find.byKey(const ValueKey('username-field')),
      'Alice_7',
    );
    await tapVisible(tester, find.byKey(const ValueKey('continue-profile')));
    expect(find.byKey(const ValueKey('calls-tab')), findsOneWidget);
    await menu(tester, 'profile-tab');
    expect(find.text('@alice_7'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('home filters, search and sample history details work', (
    tester,
  ) async {
    await tester.pumpWidget(const ConnectApp());
    await enterPreview(tester);
    await tapVisible(tester, find.byKey(const ValueKey('filter-missed')));
    expect(find.text('Oliver James'), findsOneWidget);
    expect(find.text('Sofia Rivera'), findsNothing);
    await tester.enterText(
      find.byKey(const ValueKey('home-search')),
      'missing',
    );
    await tester.pumpAndSettle();
    expect(find.text('No matching calls'), findsOneWidget);
    await tester.enterText(find.byKey(const ValueKey('home-search')), '');
    await tapVisible(tester, find.byTooltip('Call details for Oliver James'));
    expect(
      find.text('Sample call record. No call took place.'),
      findsOneWidget,
    );
    await tapVisible(tester, find.text('Preview call'));
    expect(find.text('Calling…'), findsOneWidget);
    await tapVisible(tester, find.byKey(const ValueKey('end-call')));
    expect(find.text('Call ended'), findsOneWidget);
    await tapVisible(tester, find.byKey(const ValueKey('close-call-preview')));
    expect(find.text('Oliver James'), findsOneWidget);
  });

  testWidgets('Call ID validation, clipboard failures and local controls', (
    tester,
  ) async {
    await tester.pumpWidget(const ConnectApp());
    await enterPreview(tester);
    await tapVisible(tester, find.byKey(const ValueKey('new-call')));
    expect(find.byType(TextField), findsNothing);
    await dial(tester, '12345');
    await tapVisible(tester, find.byKey(const ValueKey('preview-call')));
    expect(find.text('Enter a 32-character Call ID.'), findsOneWidget);
    String? clipboard = 'g' * 32;
    bool fails = false;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method != 'Clipboard.getData') return null;
        if (fails) throw PlatformException(code: 'unavailable');
        return clipboard == null ? null : {'text': clipboard};
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        null,
      ),
    );
    for (final value in ['g' * 32, '${sampleCallId}0', null]) {
      clipboard = value;
      await tapVisible(tester, find.byKey(const ValueKey('paste-call-id')));
      expect(
        find.text('Paste a 32-character Call ID using 0–9 and A–F.'),
        findsOneWidget,
      );
      expect(find.text('5/32'), findsOneWidget);
    }
    fails = true;
    await tapVisible(tester, find.byKey(const ValueKey('paste-call-id')));
    expect(find.textContaining('Unable to paste.'), findsOneWidget);
    fails = false;
    clipboard = '  ${sampleCallId.toUpperCase()}  ';
    await tapVisible(tester, find.byKey(const ValueKey('paste-call-id')));
    await tapVisible(tester, find.byKey(const ValueKey('preview-call')));
    expect(find.text('Not connected'), findsOneWidget);
    await tapVisible(tester, find.byKey(const ValueKey('mute-control')));
    expect(find.text('Unmute'), findsOneWidget);
    await tapVisible(tester, find.byKey(const ValueKey('speaker-control')));
    expect(
      tester
          .widget<IconButton>(find.byKey(const ValueKey('speaker-control')))
          .isSelected,
      isTrue,
    );
    await tapVisible(tester, find.byKey(const ValueKey('close-call-preview')));
    expect(find.text('0/32'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'hex keypad caps, deletes and clears; tab switching retains input',
    (tester) async {
      await tester.pumpWidget(const ConnectApp());
      await enterPreview(tester);
      await tapVisible(tester, find.byKey(const ValueKey('new-call')));
      await dial(tester, sampleCallId);
      await dial(tester, '0');
      expect(find.text('32/32'), findsOneWidget);
      expect(
        tester.widget<Text>(find.byKey(const ValueKey('call-id-display'))).data,
        '01234567 89ABCDEF 01234567 89ABCDEF',
      );
      await tapVisible(tester, find.byKey(const ValueKey('calls-tab')));
      await tapVisible(tester, find.byKey(const ValueKey('new-call')));
      expect(find.text('32/32'), findsOneWidget);
      await tapVisible(tester, find.byKey(const ValueKey('delete-call-id')));
      expect(find.text('31/32'), findsOneWidget);
      await tester.longPress(find.byKey(const ValueKey('delete-call-id')));
      await tester.pumpAndSettle();
      expect(find.text('0/32'), findsOneWidget);
    },
  );

  testWidgets(
    'contacts validate, deduplicate, favorite, block and remove locally',
    (tester) async {
      await tester.pumpWidget(const ConnectApp());
      await enterPreview(tester);
      await menu(tester, 'contacts-tab');
      await tapVisible(tester, find.byKey(const ValueKey('add-contact')));
      await tapVisible(tester, find.byKey(const ValueKey('save-contact')));
      expect(find.text('Enter a name.'), findsOneWidget);
      expect(find.text('Enter a valid 32-character Call ID.'), findsOneWidget);
      await tester.enterText(
        find.byKey(const ValueKey('contact-name')),
        'Test Friend',
      );
      await tester.enterText(
        find.byKey(const ValueKey('contact-id')),
        sampleCallId,
      );
      await tapVisible(tester, find.byKey(const ValueKey('save-contact')));
      expect(find.widgetWithText(ListTile, 'Test Friend'), findsOneWidget);
      await tapVisible(tester, find.byKey(const ValueKey('add-contact')));
      await tester.enterText(
        find.byKey(const ValueKey('contact-name')),
        'Duplicate',
      );
      await tester.enterText(
        find.byKey(const ValueKey('contact-id')),
        sampleCallId,
      );
      await tapVisible(tester, find.byKey(const ValueKey('save-contact')));
      expect(
        find.text('This Call ID is already in your contacts.'),
        findsOneWidget,
      );
      expect(find.widgetWithText(ListTile, 'Duplicate'), findsNothing);
      await tester.enterText(
        find.byKey(const ValueKey('contact-search')),
        'Test Friend',
      );
      await tester.pumpAndSettle();
      await tapVisible(tester, find.widgetWithText(ListTile, 'Test Friend'));
      await tapVisible(tester, find.widgetWithText(SwitchListTile, 'Favorite'));
      await tapVisible(
        tester,
        find.widgetWithText(SwitchListTile, 'Block contact'),
      );
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(find.text('No matching contacts'), findsOneWidget);
      await menu(tester, 'profile-tab');
      await tapVisible(tester, find.text('Blocked contacts'));
      expect(find.text('Test Friend'), findsOneWidget);
      await tapVisible(tester, find.text('Unblock'));
      expect(find.text('No blocked contacts'), findsOneWidget);
      await tester.pageBack();
      await tester.pumpAndSettle();
      await tester.pageBack();
      await tester.pumpAndSettle();
      await menu(tester, 'contacts-tab');
      await tester.enterText(
        find.byKey(const ValueKey('contact-search')),
        'Test Friend',
      );
      await tester.pumpAndSettle();
      await tapVisible(tester, find.widgetWithText(ListTile, 'Test Friend'));
      await tapVisible(tester, find.text('Remove contact'));
      await tapVisible(tester, find.text('Remove'));
      expect(find.text('No matching contacts'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('profile editing, themes, auxiliary pages and reset', (
    tester,
  ) async {
    await tester.pumpWidget(const ConnectApp());
    await enterPreview(tester);
    await menu(tester, 'profile-tab');
    await tapVisible(tester, find.byKey(const ValueKey('appearance')));
    await tapVisible(tester, find.byKey(const ValueKey('theme-light')));
    expect(
      tester.widget<MaterialApp>(find.byType(MaterialApp)).themeMode,
      ThemeMode.light,
    );
    await tapVisible(tester, find.byKey(const ValueKey('edit-profile')));
    await tester.enterText(
      find.byKey(const ValueKey('username-field')),
      'new_name',
    );
    await tapVisible(tester, find.byKey(const ValueKey('continue-profile')));
    expect(find.text('@new_name'), findsOneWidget);
    for (final page in [
      'My Call ID',
      'Notifications & sounds',
      'Privacy & device',
      'Help & feedback',
    ]) {
      await tapVisible(tester, find.text(page));
      expect(tester.takeException(), isNull);
      await tester.pageBack();
      await tester.pumpAndSettle();
    }
    await tapVisible(tester, find.text('Notifications & sounds'));
    await tapVisible(
      tester,
      find.widgetWithText(SwitchListTile, 'Call notifications'),
    );
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    await menu(tester, 'profile-tab');
    await tapVisible(tester, find.text('Notifications & sounds'));
    expect(
      tester
          .widget<SwitchListTile>(
            find.widgetWithText(SwitchListTile, 'Call notifications'),
          )
          .value,
      isFalse,
    );
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tapVisible(tester, find.byKey(const ValueKey('reset-preview')));
    await tapVisible(tester, find.text('Cancel'));
    expect(find.text('@new_name'), findsOneWidget);
    await tapVisible(tester, find.byKey(const ValueKey('reset-preview')));
    await tapVisible(tester, find.byKey(const ValueKey('confirm-action')));
    expect(find.byKey(const ValueKey('get-started')), findsOneWidget);
    await enterPreview(tester);
    await menu(tester, 'profile-tab');
    expect(find.text('@alice'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('history clear can be cancelled and confirmed', (tester) async {
    await tester.pumpWidget(const ConnectApp());
    await enterPreview(tester);
    await tapVisible(tester, find.byKey(const ValueKey('open-menu')));
    await tapVisible(tester, find.text('Clear call history'));
    await tapVisible(tester, find.text('Cancel'));
    expect(find.text('No calls yet'), findsNothing);
    await tapVisible(tester, find.byKey(const ValueKey('open-menu')));
    await tapVisible(tester, find.text('Clear call history'));
    await tapVisible(tester, find.text('Clear'));
    expect(find.text('No calls yet'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  for (final state in PreviewCallState.values) {
    testWidgets('call scenario ${state.name} stays presentation-only', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          home: CallPreviewScreen(callId: sampleCallId, initialState: state),
        ),
      );
      expect(find.text('Not connected'), findsOneWidget);
      if (state == PreviewCallState.incoming) {
        await tapVisible(tester, find.byKey(const ValueKey('accept-call')));
        expect(find.text('00:24 · Sample duration'), findsOneWidget);
      }
      expect(tester.takeException(), isNull);
    });
  }

  for (final layout in [
    (const Size(320, 568), 3.0),
    (const Size(740, 360), 1.0),
  ]) {
    testWidgets('call states remain usable at ${layout.$1} and ${layout.$2}x', (
      tester,
    ) async {
      tester.view.physicalSize = layout.$1;
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = layout.$2;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      for (final state in PreviewCallState.values) {
        await tester.pumpWidget(
          MaterialApp(
            home: CallPreviewScreen(
              key: ValueKey(state),
              callId: sampleCallId,
              name: 'Maya Chen',
              initialState: state,
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(find.text('Not connected'), findsOneWidget);
      }
    });
  }

  for (final scale in [1.0, 2.0, 3.0]) {
    testWidgets('small screen supports main flows at ${scale}x text', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(320, 568);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await tester.pumpWidget(const ConnectApp());
      await enterPreview(tester);
      expect(tester.takeException(), isNull);
      await tapVisible(tester, find.byKey(const ValueKey('new-call')));
      await dial(tester, sampleCallId);
      await tapVisible(tester, find.byKey(const ValueKey('preview-call')));
      await tapVisible(
        tester,
        find.byKey(const ValueKey('close-call-preview')),
      );
      await tapVisible(tester, find.byKey(const ValueKey('calls-tab')));
      await menu(tester, 'profile-tab');
      await tapVisible(tester, find.byKey(const ValueKey('appearance')));
      await tapVisible(tester, find.byKey(const ValueKey('theme-light')));
      for (final page in [
        'My Call ID',
        'Notifications & sounds',
        'Privacy & device',
        'Help & feedback',
        'Blocked contacts',
      ]) {
        await tapVisible(tester, find.text(page));
        expect(tester.takeException(), isNull);
        await tester.pageBack();
        await tester.pumpAndSettle();
      }
      expect(tester.takeException(), isNull);
    });
  }
}
