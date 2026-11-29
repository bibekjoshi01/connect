import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models/preview_data.dart';
import '../ui/components.dart';

class MyCallIdScreen extends StatelessWidget {
  const MyCallIdScreen({super.key, required this.username});
  final String username;
  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
    appBar: AppBar(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      title: const Text('My Call ID'),
    ),
    body: SafeArea(
      child: PageContent(
        children: [
          const SizedBox(height: 24),
          Center(child: PersonAvatar(username, radius: 44)),
          const SizedBox(height: 20),
          Text(
            '@$username',
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.headlineMedium,
          ),
          const SizedBox(height: 8),
          Text(
            'Sample identity',
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SectionLabel('Sample Call ID'),
          SurfaceCard(
            child: Column(
              children: [
                const SelectableText(
                  'c04ec710 5a6b4f63\n8c9e2031 d7a82b06',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 19,
                    height: 1.6,
                    letterSpacing: .2,
                  ),
                ),
                const SizedBox(height: 20),
                FilledButton.icon(
                  onPressed: () async {
                    try {
                      await Clipboard.setData(
                        const ClipboardData(text: previewCallId),
                      );
                      if (context.mounted) {
                        showFeedback(context, 'Sample Call ID copied');
                      }
                    } on PlatformException {
                      if (context.mounted) {
                        showFeedback(
                          context,
                          'Could not copy. Select the ID to copy it.',
                        );
                      }
                    }
                  },
                  icon: const Icon(CupertinoIcons.doc_on_doc, size: 20),
                  label: const Text('Copy sample ID'),
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),
          const SupportingText(
            'This ID is an example for the design. It does not identify a real account. In Connect, a Call ID is how people reach you; it is not a password.',
          ),
        ],
      ),
    ),
  );
}

class PreferencesScreen extends StatelessWidget {
  const PreferencesScreen({
    super.key,
    required this.notifications,
    required this.sounds,
    required this.onNotifications,
    required this.onSounds,
  });
  final bool notifications;
  final bool sounds;
  final ValueChanged<bool> onNotifications;
  final ValueChanged<bool> onSounds;
  @override
  Widget build(BuildContext context) => _PreferencesBody(
    notifications: notifications,
    sounds: sounds,
    onNotifications: onNotifications,
    onSounds: onSounds,
  );
}

class _PreferencesBody extends StatefulWidget {
  const _PreferencesBody({
    required this.notifications,
    required this.sounds,
    required this.onNotifications,
    required this.onSounds,
  });
  final bool notifications;
  final bool sounds;
  final ValueChanged<bool> onNotifications;
  final ValueChanged<bool> onSounds;
  @override
  State<_PreferencesBody> createState() => _PreferencesBodyState();
}

class _PreferencesBodyState extends State<_PreferencesBody> {
  late bool _notifications = widget.notifications;
  late bool _sounds = widget.sounds;
  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
    appBar: AppBar(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      title: const Text('Notifications & sounds'),
    ),
    body: SafeArea(
      child: PageContent(
        children: [
          const SupportingText('Choose how Connect should get your attention.'),
          const SectionLabel('Preferences'),
          SurfaceCard(
            padding: EdgeInsets.zero,
            child: Column(
              children: [
                SwitchListTile.adaptive(
                  title: const Text('Call notifications'),
                  subtitle: const Text('Show incoming and missed calls'),
                  value: _notifications,
                  onChanged: (value) {
                    setState(() => _notifications = value);
                    widget.onNotifications(value);
                  },
                ),
                const Divider(indent: 16, height: .5),
                SwitchListTile.adaptive(
                  title: const Text('Keypad sounds'),
                  subtitle: const Text('Play a tone when entering a Call ID'),
                  value: _sounds,
                  onChanged: (value) {
                    setState(() => _sounds = value);
                    widget.onSounds(value);
                  },
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),
          const SupportingText(
            'Preview preferences only. No sounds, notifications or Android permissions are used. Delivery will depend on Android settings and platform restrictions.',
          ),
        ],
      ),
    ),
  );
}

class HelpScreen extends StatelessWidget {
  const HelpScreen({super.key});
  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
    appBar: AppBar(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      title: const Text('Help & feedback'),
    ),
    body: SafeArea(
      child: PageContent(
        children: [
          Text(
            'How can we help?',
            style: Theme.of(context).textTheme.headlineMedium,
          ),
          const SizedBox(height: 16),
          for (final item in const [
            (
              'What is a Call ID?',
              'A Call ID has 32 characters using 0–9 and a–f. Save someone’s shared ID as a contact or enter it on the keypad. IDs do not authorize account access.',
            ),
            (
              'How do I make a call?',
              'Open Keypad, enter or paste a Call ID, then tap the call button. In this design preview, this opens sample call controls without contacting anyone.',
            ),
            (
              'Why are there letters on the keypad?',
              'Connect uses hexadecimal Call IDs instead of phone numbers. The A–F keys are part of the ID, alongside 0–9.',
            ),
            (
              'Where is my data saved?',
              'This preview keeps profile edits, contacts, preferences and history in memory. Restarting the app discards changes. Sample people and calls are fictional.',
            ),
            (
              'Can I move to another device?',
              'Device transfer and account recovery are not available in this preview. They require a separately reviewed design.',
            ),
          ])
            ExpansionTile(
              tilePadding: EdgeInsets.zero,
              title: Text(item.$1),
              children: [
                Padding(
                  padding: const EdgeInsets.only(bottom: 20),
                  child: SupportingText(item.$2),
                ),
              ],
            ),
          const SectionLabel('Feedback'),
          const SupportingText(
            'Use this design review to flag confusing screens, missing actions or layout issues. Nothing is sent from this app.',
          ),
          const SectionLabel('About Connect'),
          const Text('Version 0.1.0 · Design preview'),
          const SizedBox(height: 8),
          const SupportingText(
            'Presentation only. Account services, calling and media are not connected.',
          ),
        ],
      ),
    ),
  );
}

class PrivacyScreen extends StatelessWidget {
  const PrivacyScreen({super.key});
  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
    appBar: AppBar(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      title: const Text('Privacy & device'),
    ),
    body: const SafeArea(
      child: PageContent(
        children: [
          SectionLabel('This preview'),
          SurfaceCard(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('Everything stays local'),
                SizedBox(height: 12),
                SupportingText(
                  'No account is created and no audio is recorded. The preview does not request contacts, microphone or notification access. All changes reset on restart.',
                ),
              ],
            ),
          ),
          SectionLabel('Device access'),
          SurfaceCard(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('No trusted device enrolled'),
                SizedBox(height: 12),
                SupportingText(
                  'Device authentication is not connected. Account access, recovery and device transfer are outside this preview.',
                ),
              ],
            ),
          ),
        ],
      ),
    ),
  );
}

class BlockedContactsScreen extends StatefulWidget {
  const BlockedContactsScreen({
    super.key,
    required this.contacts,
    required this.onChanged,
  });
  final List<PreviewContact> contacts;
  final VoidCallback onChanged;
  @override
  State<BlockedContactsScreen> createState() => _BlockedContactsScreenState();
}

class _BlockedContactsScreenState extends State<BlockedContactsScreen> {
  @override
  Widget build(BuildContext context) {
    final blocked = widget.contacts.where((c) => c.blocked).toList();
    return Scaffold(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      appBar: AppBar(
        backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
        title: const Text('Blocked contacts'),
      ),
      body: SafeArea(
        child: PageContent(
          children: [
            const SupportingText(
              'A local preview list. No actual call blocking is active.',
            ),
            const SizedBox(height: 24),
            if (blocked.isEmpty)
              const EmptyState(
                icon: CupertinoIcons.nosign,
                title: 'No blocked contacts',
                message: 'You can block a contact from their details.',
              ),
            for (final c in blocked)
              ListTile(
                leading: PersonAvatar(c.name, tint: c.tint),
                title: Text(c.name),
                trailing: TextButton(
                  onPressed: () {
                    setState(() => c.blocked = false);
                    widget.onChanged();
                  },
                  child: const Text('Unblock'),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
