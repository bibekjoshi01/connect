import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';

import '../models/preview_data.dart';
import '../ui/components.dart';
import 'call_preview_screen.dart';

class CallsScreen extends StatefulWidget {
  const CallsScreen({super.key, required this.recents});
  final List<PreviewRecent> recents;
  @override
  State<CallsScreen> createState() => _CallsScreenState();
}

class _CallsScreenState extends State<CallsScreen> {
  bool _missed = false;
  String _query = '';
  void _preview(PreviewRecent r) => Navigator.of(context).push<void>(
    MaterialPageRoute(
      builder: (_) =>
          CallPreviewScreen(callId: r.contact.callId, name: r.contact.name),
    ),
  );
  void _details(PreviewRecent r) => showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    useSafeArea: true,
    isScrollControlled: true,
    builder: (ctx) => SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 4, 20, 28),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Center(
            child: PersonAvatar(
              r.contact.name,
              radius: 32,
              tint: r.contact.tint,
            ),
          ),
          const SizedBox(height: 16),
          Text(
            r.contact.name,
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.titleLarge,
          ),
          const SizedBox(height: 24),
          SurfaceCard(
            padding: EdgeInsets.zero,
            child: Column(
              children: [
                ListTile(
                  title: const Text('When'),
                  trailing: Text(
                    r.time,
                    style: Theme.of(context).textTheme.bodyMedium,
                  ),
                ),
                const Divider(indent: 16),
                ListTile(
                  title: Text(
                    r.missed
                        ? 'Missed call'
                        : r.incoming
                        ? 'Incoming call'
                        : 'Outgoing call',
                  ),
                  subtitle: Text(r.detail),
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          Text(
            'Sample call record. No call took place.',
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 24),
          FilledButton.icon(
            onPressed: () {
              Navigator.pop(ctx);
              _preview(r);
            },
            icon: const Icon(CupertinoIcons.phone_fill, size: 20),
            label: const Text('Preview call'),
          ),
        ],
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final compact = MediaQuery.textScalerOf(context).scale(17) <= 24;
    final recents = widget.recents
        .where(
          (r) =>
              !r.contact.blocked &&
              (!_missed || r.missed) &&
              r.contact.name.toLowerCase().contains(_query.toLowerCase()),
        )
        .toList();
    return PageContent(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 28),
      children: [
        const PageHeading('Recents'),
        CupertinoSearchTextField(
          key: const ValueKey('home-search'),
          placeholder: 'Search calls',
          style: Theme.of(context).textTheme.bodyLarge,
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
          onChanged: (value) => setState(() => _query = value),
        ),
        const SizedBox(height: 16),
        SizedBox(
          width: double.infinity,
          child: CupertinoSlidingSegmentedControl<bool>(
            groupValue: _missed,
            padding: const EdgeInsets.all(3),
            onValueChanged: (value) {
              if (value != null) setState(() => _missed = value);
            },
            children: const {
              false: Padding(
                key: ValueKey('filter-all'),
                padding: EdgeInsets.symmetric(vertical: 5),
                child: Text('All'),
              ),
              true: Padding(
                key: ValueKey('filter-missed'),
                padding: EdgeInsets.symmetric(vertical: 5),
                child: Text('Missed'),
              ),
            },
          ),
        ),
        if (recents.isEmpty)
          EmptyState(
            icon: CupertinoIcons.clock,
            title: widget.recents.isEmpty
                ? 'No calls yet'
                : 'No matching calls',
            message: _query.isNotEmpty
                ? 'Try a different name or clear your search.'
                : 'Your recent calls will appear here.',
          ),
        for (var i = 0; i < recents.length; i++) ...[
          if (i == 0 ||
              recents[i].time.split(',').first !=
                  recents[i - 1].time.split(',').first)
            SectionLabel(
              _query.isNotEmpty
                  ? (i == 0
                        ? 'Search results'
                        : recents[i].time.split(',').first)
                  : recents[i].time.split(',').first,
            ),
          Material(
            color: colors.surface,
            child: InkWell(
              onTap: () => _preview(recents[i]),
              borderRadius: BorderRadius.circular(8),
              child: ConstrainedBox(
                constraints: const BoxConstraints(minHeight: 70),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 10),
                  child: Row(
                    children: [
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              recents[i].contact.name,
                              style: Theme.of(context).textTheme.titleMedium
                                  ?.copyWith(
                                    color: recents[i].missed
                                        ? colors.error
                                        : colors.onSurface,
                                  ),
                            ),
                            const SizedBox(height: 4),
                            Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Padding(
                                  padding: const EdgeInsets.only(top: 3),
                                  child: Icon(
                                    recents[i].incoming
                                        ? CupertinoIcons.phone_arrow_down_left
                                        : CupertinoIcons.phone_arrow_up_right,
                                    size: 13,
                                    color: colors.onSurfaceVariant,
                                  ),
                                ),
                                const SizedBox(width: 6),
                                Expanded(
                                  child: Text(
                                    recents[i].missed
                                        ? 'Missed call'
                                        : recents[i].incoming
                                        ? 'Incoming'
                                        : 'Outgoing',
                                    style: Theme.of(context)
                                        .textTheme
                                        .bodyMedium
                                        ?.copyWith(
                                          color: colors.onSurfaceVariant,
                                        ),
                                  ),
                                ),
                              ],
                            ),
                            if (!compact)
                              Padding(
                                padding: const EdgeInsets.only(top: 4),
                                child: Text(
                                  recents[i].time.split(',').last.trim(),
                                  style: Theme.of(context).textTheme.bodySmall
                                      ?.copyWith(
                                        color: colors.onSurfaceVariant,
                                      ),
                                ),
                              ),
                          ],
                        ),
                      ),
                      if (compact) ...[
                        const SizedBox(width: 12),
                        Text(
                          recents[i].time.split(',').last.trim(),
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(color: colors.onSurfaceVariant),
                        ),
                      ],
                      IconButton(
                        tooltip: 'Call details for ${recents[i].contact.name}',
                        icon: Icon(
                          CupertinoIcons.info_circle,
                          color: colors.primary,
                          size: 21,
                        ),
                        onPressed: () => _details(recents[i]),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          if (i < recents.length - 1 &&
              recents[i].time.split(',').first ==
                  recents[i + 1].time.split(',').first)
            const Divider(),
        ],
        if (recents.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 24),
            child: Text(
              'Sample call history',
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.bodySmall
                  ?.copyWith(color: colors.onSurfaceVariant),
            ),
          ),
      ],
    );
  }
}
