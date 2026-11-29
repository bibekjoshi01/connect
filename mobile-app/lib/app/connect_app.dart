import 'package:flutter/material.dart';
import 'package:flutter/cupertino.dart';

import '../models/preview_data.dart';
import '../screens/calls_screen.dart';
import '../screens/contacts_screen.dart';
import '../screens/new_call_screen.dart';
import '../screens/profile_screen.dart';
import '../screens/profile_setup_screen.dart';
import '../screens/welcome_screen.dart';
import '../screens/settings_pages.dart';
import '../ui/app_theme.dart';
import '../ui/components.dart';

/// Presentation-only prototype. All state is discarded on restart.
class ConnectApp extends StatefulWidget {
  const ConnectApp({super.key});
  @override
  State<ConnectApp> createState() => _ConnectAppState();
}

class _ConnectAppState extends State<ConnectApp> {
  String? _username;
  ThemeMode _themeMode = ThemeMode.light;
  int _generation = 0;
  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'Connect',
    debugShowCheckedModeBanner: false,
    theme: AppTheme.light(),
    darkTheme: AppTheme.dark(),
    themeMode: _themeMode,
    home: Builder(
      builder: (context) => _username == null
          ? WelcomeScreen(onStart: () => _editProfile(context))
          : _AppHome(
              key: ValueKey(_generation),
              username: _username!,
              themeMode: _themeMode,
              onEditProfile: () => _editProfile(context),
              onThemeChanged: (mode) => setState(() => _themeMode = mode),
              onReset: () => setState(() {
                _username = null;
                _themeMode = ThemeMode.light;
                _generation++;
              }),
            ),
    ),
  );
  Future<String?> _editProfile(BuildContext context) async {
    final name = await Navigator.of(context).push<String>(
      MaterialPageRoute(
        builder: (_) => ProfileSetupScreen(initialName: _username ?? ''),
      ),
    );
    if (mounted && name != null) setState(() => _username = name);
    return name;
  }
}

class _AppHome extends StatefulWidget {
  const _AppHome({
    super.key,
    required this.username,
    required this.themeMode,
    required this.onEditProfile,
    required this.onThemeChanged,
    required this.onReset,
  });
  final String username;
  final ThemeMode themeMode;
  final Future<String?> Function() onEditProfile;
  final ValueChanged<ThemeMode> onThemeChanged;
  final VoidCallback onReset;
  @override
  State<_AppHome> createState() => _AppHomeState();
}

class _AppHomeState extends State<_AppHome> {
  int _selectedPage = 1;
  final _contacts = sampleContacts();
  final _preferences = PreviewPreferences();
  late final List<PreviewRecent> _recents = [
    PreviewRecent(
      _contacts[0],
      'Today, 10:42',
      '12 min 08 sec',
      incoming: true,
    ),
    PreviewRecent(
      _contacts[1],
      'Today, 09:16',
      'Not answered',
      missed: true,
      incoming: true,
    ),
    PreviewRecent(_contacts[2], 'Yesterday, 18:24', '4 min 32 sec'),
    PreviewRecent(
      _contacts[3],
      'Yesterday, 12:08',
      '18 min 12 sec',
      incoming: true,
    ),
    PreviewRecent(_contacts[0], 'Monday, 20:36', '8 min 41 sec'),
  ];
  Future<void> _clearHistory() async {
    final clear = await confirmAction(
      context,
      title: 'Clear sample history?',
      message: 'Remove sample calls until you reset the preview?',
      action: 'Clear',
    );
    if (clear == true && mounted) setState(_recents.clear);
  }

  void _settings() => Navigator.of(context).push<void>(
    MaterialPageRoute(
      builder: (_) => _SettingsRoute(
        username: widget.username,
        themeMode: widget.themeMode,
        contacts: _contacts,
        preferences: _preferences,
        onContactsChanged: () => setState(() {}),
        onEditProfile: widget.onEditProfile,
        onThemeChanged: widget.onThemeChanged,
        onReset: () {
          Navigator.of(context).popUntil((route) => route.isFirst);
          widget.onReset();
        },
      ),
    ),
  );

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: _selectedPage == 1,
    onPopInvokedWithResult: (didPop, result) {
      if (!didPop && _selectedPage != 1) setState(() => _selectedPage = 1);
    },
    child: Scaffold(
      appBar: _selectedPage == 3
          ? null
          : AppBar(
              leadingWidth: 76,
              leading: _selectedPage == 1
                  ? PopupMenuButton<String>(
                      key: const ValueKey('open-menu'),
                      tooltip: 'Edit and more',
                      onSelected: (value) {
                        if (value == 'clear') {
                          _clearHistory();
                        } else {
                          Navigator.of(context).push<void>(
                            MaterialPageRoute(
                              builder: (_) => const HelpScreen(),
                            ),
                          );
                        }
                      },
                      itemBuilder: (_) => [
                        const PopupMenuItem(
                          value: 'clear',
                          child: Text('Clear call history'),
                        ),
                        const PopupMenuItem(
                          value: 'help',
                          child: Text('Help & feedback'),
                        ),
                      ],
                      child: Center(
                        child: Text(
                          'Edit',
                          style: TextStyle(
                            fontSize: 17,
                            color: Theme.of(context).colorScheme.primary,
                          ),
                        ),
                      ),
                    )
                  : IconButton(
                      tooltip: 'About this preview',
                      icon: const Icon(CupertinoIcons.info_circle, size: 21),
                      onPressed: () => showInfoSheet(
                        context,
                        title: 'Connect design preview',
                        message: 'Explore sample contacts and call screens. No account or call is created, and changes reset on restart.',
                      ),
                    ),
              actions: [
                if (_selectedPage != 1)
                  IconButton(
                    key: const ValueKey('add-contact'),
                    tooltip: 'Add contact',
                    icon: const Icon(CupertinoIcons.add),
                    onPressed: () => showAddContact(
                      context,
                      _contacts,
                      () => setState(() {}),
                    ),
                  ),
                IconButton(
                  key: const ValueKey('profile-tab'),
                  tooltip: 'Settings',
                  icon: const Icon(CupertinoIcons.person_crop_circle),
                  onPressed: _settings,
                ),
                const SizedBox(width: 8),
              ],
            ),
      body: SafeArea(
        child: IndexedStack(
          index: _selectedPage,
          children: [
            ContactsScreen(
              contacts: _contacts,
              favoritesOnly: true,
              onChanged: () => setState(() {}),
            ),
            CallsScreen(recents: _recents),
            ContactsScreen(
              contacts: _contacts,
              onChanged: () => setState(() {}),
            ),
            const NewCallScreen(embedded: true),
          ],
        ),
      ),
      // Native iPhone tabs keep compact labels while page content follows text scaling.
      bottomNavigationBar: MediaQuery.withClampedTextScaling(
        maxScaleFactor: 1,
        child: CupertinoTabBar(
          iconSize: 25,
          height: 52,
          border: Border(
            top: BorderSide(
              color: Theme.of(context).colorScheme.outlineVariant
                  .withValues(alpha: .5),
              width: .5,
            ),
          ),
          currentIndex: _selectedPage,
          activeColor: Theme.of(context).colorScheme.primary,
          inactiveColor: const Color(0xFF8E8E93),
          backgroundColor: Theme.of(context).colorScheme.surface
              .withValues(alpha: .96),
          onTap: (index) => setState(() => _selectedPage = index),
          items: const [
            BottomNavigationBarItem(
              icon: Icon(
                CupertinoIcons.star_fill,
                key: ValueKey('favorites-tab'),
              ),
              label: 'Favorites',
            ),
            BottomNavigationBarItem(
              icon: Icon(CupertinoIcons.clock_fill, key: ValueKey('calls-tab')),
              label: 'Recents',
            ),
            BottomNavigationBarItem(
              icon: Icon(
                CupertinoIcons.person_2_fill,
                key: ValueKey('contacts-tab'),
              ),
              label: 'Contacts',
            ),
            BottomNavigationBarItem(
              icon: Icon(
                CupertinoIcons.circle_grid_3x3_fill,
                key: ValueKey('new-call'),
              ),
              label: 'Keypad',
            ),
          ],
        ),
      ),
    ),
  );
}

// A route keeps settings synchronized while the app theme rebuilds above it.
class _SettingsRoute extends StatefulWidget {
  const _SettingsRoute({
    required this.username,
    required this.themeMode,
    required this.contacts,
    required this.preferences,
    required this.onContactsChanged,
    required this.onEditProfile,
    required this.onThemeChanged,
    required this.onReset,
  });
  final String username;
  final ThemeMode themeMode;
  final List<PreviewContact> contacts;
  final PreviewPreferences preferences;
  final VoidCallback onContactsChanged;
  final Future<String?> Function() onEditProfile;
  final ValueChanged<ThemeMode> onThemeChanged;
  final VoidCallback onReset;
  @override
  State<_SettingsRoute> createState() => _SettingsRouteState();
}

class _SettingsRouteState extends State<_SettingsRoute> {
  late ThemeMode _mode = widget.themeMode;
  late String _name = widget.username;
  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
    appBar: AppBar(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      title: const Text('Settings'),
    ),
    body: SafeArea(
      child: ProfileScreen(
        username: _name,
        themeMode: _mode,
        contacts: widget.contacts,
        preferences: widget.preferences,
        onContactsChanged: widget.onContactsChanged,
        onEditProfile: () async {
          final name = await widget.onEditProfile();
          if (name != null && mounted) setState(() => _name = name);
        },
        onThemeChanged: (mode) {
          setState(() => _mode = mode);
          widget.onThemeChanged(mode);
        },
        onReset: widget.onReset,
      ),
    ),
  );
}
