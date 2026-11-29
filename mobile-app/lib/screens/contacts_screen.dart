import 'package:flutter/material.dart';
import 'package:flutter/cupertino.dart';

import '../models/preview_data.dart';
import '../ui/components.dart';
import 'contact_detail_screen.dart';

class ContactsScreen extends StatefulWidget {
  const ContactsScreen({
    super.key,
    required this.contacts,
    required this.onChanged,
    this.favoritesOnly = false,
  });
  final List<PreviewContact> contacts;
  final bool favoritesOnly;
  final VoidCallback onChanged;
  @override
  State<ContactsScreen> createState() => _ContactsScreenState();
}

class _ContactsScreenState extends State<ContactsScreen> {
  String _query = '';
  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final contacts =
        widget.contacts
            .where(
              (c) =>
                  !c.blocked &&
                  (!widget.favoritesOnly || c.favorite) &&
                  c.name.toLowerCase().contains(_query.toLowerCase()),
            )
            .toList()
          ..sort((a, b) => a.name.compareTo(b.name));
    return PageContent(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 28),
      children: [
        PageHeading(widget.favoritesOnly ? 'Favorites' : 'Contacts'),
        CupertinoSearchTextField(
          key: const ValueKey('contact-search'),
          placeholder: widget.favoritesOnly
              ? 'Search favorites'
              : 'Search contacts',
          style: Theme.of(context).textTheme.bodyLarge,
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
          onChanged: (value) => setState(() => _query = value),
        ),
        if (contacts.isEmpty)
          EmptyState(
            icon: widget.favoritesOnly
                ? CupertinoIcons.star
                : CupertinoIcons.person_2,
            title: _query.isNotEmpty
                ? 'No matching contacts'
                : widget.favoritesOnly
                ? 'Your favorites belong here'
                : 'Your people, in one place',
            message: _query.isNotEmpty
                ? 'Try a different name or clear your search.'
                : widget.favoritesOnly
                ? 'Mark someone as a favorite in their contact details.'
                : 'Tap + to save your first Call ID.',
          ),
        if (widget.favoritesOnly) const SizedBox(height: 16),
        for (var i = 0; i < contacts.length; i++) ...[
          if (!widget.favoritesOnly &&
              (i == 0 ||
                  contacts[i].name.characters.first.toUpperCase() !=
                      contacts[i - 1].name.characters.first.toUpperCase()))
            Padding(
              padding: const EdgeInsets.only(top: 20, bottom: 2),
              child: Text(
                contacts[i].name.characters.first.toUpperCase(),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: colors.onSurfaceVariant,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
          Material(
            color: colors.surface,
            child: ListTile(
              contentPadding: EdgeInsets.zero,
              minTileHeight: widget.favoritesOnly ? 76 : 56,
              leading: widget.favoritesOnly
                  ? PersonAvatar(
                      contacts[i].name,
                      radius: 22,
                      tint: contacts[i].tint,
                    )
                  : null,
              title: Text(
                contacts[i].name,
                style: Theme.of(context).textTheme.titleMedium,
              ),
              subtitle: widget.favoritesOnly
                  ? Text(
                      'Connect Audio',
                      style: Theme.of(context).textTheme.bodySmall
                          ?.copyWith(color: colors.onSurfaceVariant),
                    )
                  : null,
              trailing: Icon(
                CupertinoIcons.chevron_right,
                size: 14,
                color: colors.onSurfaceVariant.withValues(alpha: .5),
              ),
              onTap: () async {
                final c = contacts[i];
                await Navigator.of(context).push<void>(
                  MaterialPageRoute(
                    builder: (_) => ContactDetailScreen(
                      contact: c,
                      onChanged: widget.onChanged,
                      onRemove: () {
                        widget.contacts.remove(c);
                        widget.onChanged();
                      },
                    ),
                  ),
                );
                if (mounted) setState(() {});
              },
            ),
          ),
          if (i < contacts.length - 1 &&
              (widget.favoritesOnly ||
                  contacts[i].name.characters.first.toUpperCase() ==
                      contacts[i + 1].name.characters.first.toUpperCase()))
            Divider(indent: widget.favoritesOnly ? 56 : 0),
        ],
        if (contacts.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 24),
            child: Text(
              '${contacts.length} ${widget.favoritesOnly ? 'favorites' : 'contacts'} · Preview',
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.bodySmall
                  ?.copyWith(color: colors.onSurfaceVariant),
            ),
          ),
      ],
    );
  }
}

Future<void> showAddContact(
  BuildContext context,
  List<PreviewContact> contacts,
  VoidCallback onChanged,
) async {
  final result = await Navigator.of(context).push<PreviewContact>(
    MaterialPageRoute(builder: (_) => const _AddContactScreen()),
  );
  if (result == null || !context.mounted) return;
  if (contacts.any((c) => c.callId == result.callId)) {
    showFeedback(context, 'This Call ID is already in your contacts.');
    return;
  }
  contacts.add(result);
  onChanged();
  showFeedback(context, 'Contact saved for this preview.');
}

class _AddContactScreen extends StatefulWidget {
  const _AddContactScreen();
  @override
  State<_AddContactScreen> createState() => _AddContactScreenState();
}

class _AddContactScreenState extends State<_AddContactScreen> {
  final _form = GlobalKey<FormState>();
  final _name = TextEditingController();
  final _id = TextEditingController();
  @override
  void dispose() {
    _name.dispose();
    _id.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Add contact')),
    body: SafeArea(
      child: PageContent(
        children: [
          Center(child: PersonAvatar(_name.text, radius: 40)),
          const SizedBox(height: 24),
          const SupportingText(
            'Give a familiar name to a Call ID. Contacts stay in this preview.',
          ),
          const SizedBox(height: 24),
          Form(
            key: _form,
            child: Column(
              children: [
                TextFormField(
                  key: const ValueKey('contact-name'),
                  controller: _name,
                  onChanged: (_) => setState(() {}),
                  textInputAction: TextInputAction.next,
                  maxLength: 48,
                  textCapitalization: TextCapitalization.words,
                  decoration: textFieldDecoration(
                    context,
                    label: 'Name',
                    hint: 'e.g. Maya Chen',
                  ),
                  validator: (value) => value == null || value.trim().isEmpty
                      ? 'Enter a name.'
                      : null,
                ),
                const SizedBox(height: 16),
                TextFormField(
                  key: const ValueKey('contact-id'),
                  controller: _id,
                  maxLength: 32,
                  autocorrect: false,
                  enableSuggestions: false,
                  decoration: textFieldDecoration(
                    context,
                    label: 'Call ID',
                    hint: '32 characters, 0–9 and a–f',
                  ),
                  validator: (value) =>
                      RegExp(r'^[0-9a-fA-F]{32}$').hasMatch(value ?? '')
                      ? null
                      : 'Enter a valid 32-character Call ID.',
                ),
              ],
            ),
          ),
          const SizedBox(height: 24),
          FilledButton(
            key: const ValueKey('save-contact'),
            onPressed: () {
              if (_form.currentState!.validate()) {
                Navigator.pop(
                  context,
                  PreviewContact(
                    name: _name.text.trim(),
                    callId: _id.text.toLowerCase(),
                  ),
                );
              }
            },
            child: const Text('Save contact'),
          ),
        ],
      ),
    ),
  );
}
