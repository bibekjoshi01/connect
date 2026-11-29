import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models/preview_data.dart';
import '../ui/components.dart';
import 'call_preview_screen.dart';

class ContactDetailScreen extends StatefulWidget {
  const ContactDetailScreen({
    super.key,
    required this.contact,
    required this.onChanged,
    required this.onRemove,
  });
  final PreviewContact contact;
  final VoidCallback onChanged;
  final VoidCallback onRemove;
  @override
  State<ContactDetailScreen> createState() => _ContactDetailScreenState();
}

class _ContactDetailScreenState extends State<ContactDetailScreen> {
  Future<void> _remove() async {
    final remove = await confirmAction(
      context,
      title: 'Remove contact?',
      message: 'This removes the contact from this preview.',
      action: 'Remove',
    );
    if (remove == true && mounted) {
      widget.onRemove();
      Navigator.pop(context);
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.contact;
    return Scaffold(
      backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
      appBar: AppBar(
        backgroundColor: Theme.of(context).colorScheme.surfaceContainerLowest,
        title: const Text('Contact details'),
      ),
      body: SafeArea(
        child: PageContent(
          children: [
            const SizedBox(height: 16),
            Center(child: PersonAvatar(c.name, radius: 48, tint: c.tint)),
            const SizedBox(height: 20),
            Text(
              c.name,
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.headlineMedium,
            ),
            const SizedBox(height: 6),
            Text(
              'Connect contact',
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 24),
            FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: Theme.of(context).colorScheme.primary
                    .withValues(alpha: .1),
                foregroundColor: Theme.of(context).colorScheme.primary,
              ),
              onPressed: c.blocked
                  ? null
                  : () => Navigator.of(context).push<void>(
                      MaterialPageRoute(
                        builder: (_) =>
                            CallPreviewScreen(callId: c.callId, name: c.name),
                      ),
                    ),
              icon: const Icon(CupertinoIcons.phone),
              label: const Text('Preview voice call'),
            ),
            const SectionLabel('Call ID'),
            SurfaceCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SelectableText(
                    groupedCallId(c.callId),
                    style: Theme.of(context).textTheme.bodyLarge
                        ?.copyWith(height: 1.6, letterSpacing: .2),
                  ),
                  const SizedBox(height: 8),
                  TextButton.icon(
                    onPressed: () async {
                      try {
                        await Clipboard.setData(ClipboardData(text: c.callId));
                        if (context.mounted) {
                          showFeedback(context, 'Call ID copied');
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
                    icon: const Icon(CupertinoIcons.doc_on_doc, size: 18),
                    label: const Text('Copy Call ID'),
                  ),
                ],
              ),
            ),
            const SectionLabel('Preferences'),
            SurfaceCard(
              padding: EdgeInsets.zero,
              child: Column(
                children: [
                  SwitchListTile.adaptive(
                    title: const Text('Favorite'),
                    subtitle: const Text('Show in the Favorites tab'),
                    value: c.favorite,
                    onChanged: (value) {
                      setState(() => c.favorite = value);
                      widget.onChanged();
                    },
                  ),
                  const Divider(indent: 16, height: .5),
                  SwitchListTile.adaptive(
                    title: const Text('Block contact'),
                    subtitle: const Text('Local preview setting only'),
                    value: c.blocked,
                    onChanged: (value) {
                      setState(() => c.blocked = value);
                      widget.onChanged();
                    },
                  ),
                ],
              ),
            ),
            const SizedBox(height: 24),
            TextButton(
              onPressed: _remove,
              child: Text(
                'Remove contact',
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
