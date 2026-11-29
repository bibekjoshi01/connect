import 'package:flutter/cupertino.dart';
import 'package:flutter/material.dart';

import '../ui/components.dart';
import '../ui/app_theme.dart';

enum PreviewCallState {
  outgoing,
  incoming,
  active,
  reconnecting,
  ended,
  failed,
  busy,
}

class CallPreviewScreen extends StatefulWidget {
  const CallPreviewScreen({
    super.key,
    required this.callId,
    this.name,
    this.initialState = PreviewCallState.outgoing,
  });
  final String callId;
  final String? name;
  final PreviewCallState initialState;
  @override
  State<CallPreviewScreen> createState() => _CallPreviewScreenState();
}

class _CallPreviewScreenState extends State<CallPreviewScreen> {
  bool _muted = false;
  bool _speaker = false;
  late PreviewCallState _state = widget.initialState;
  void _scenario(PreviewCallState state) => setState(() {
    _state = state;
    _muted = false;
    _speaker = false;
  });
  @override
  Widget build(BuildContext context) => Theme(
    data: AppTheme.dark(),
    child: Builder(builder: _buildCall),
  );

  Widget _buildCall(BuildContext context) {
    final incoming = _state == PreviewCallState.incoming;
    final done = [
      PreviewCallState.ended,
      PreviewCallState.failed,
      PreviewCallState.busy,
    ].contains(_state);
    final status = switch (_state) {
      PreviewCallState.outgoing => 'Calling…',
      PreviewCallState.incoming => 'Incoming voice call',
      PreviewCallState.active => '00:24 · Sample duration',
      PreviewCallState.reconnecting => 'Reconnecting…',
      PreviewCallState.ended => 'Call ended',
      PreviewCallState.failed => 'Couldn’t connect',
      PreviewCallState.busy => 'Line busy',
    };
    return Scaffold(
      backgroundColor: const Color(0xFF22384B),
      appBar: AppBar(
        backgroundColor: const Color(0xFF22384B),
        foregroundColor: Colors.white,
        iconTheme: const IconThemeData(color: Colors.white70),
        actionsIconTheme: const IconThemeData(color: Colors.white70),
        title: Text(
          'Call preview',
          style: Theme.of(context).textTheme.bodyMedium
              ?.copyWith(color: Colors.white70),
        ),
        actions: [
          PopupMenuButton<PreviewCallState>(
            tooltip: 'Preview call states',
            icon: const Icon(CupertinoIcons.ellipsis, size: 25),
            onSelected: _scenario,
            itemBuilder: (_) => [
              for (final state in PreviewCallState.values)
                PopupMenuItem(
                  value: state,
                  child: Text(
                    state.name[0].toUpperCase() + state.name.substring(1),
                  ),
                ),
            ],
          ),
        ],
      ),
      body: DecoratedBox(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [Color(0xFF22384B), Color(0xFF101C29)],
          ),
        ),
        child: SafeArea(
          child: LayoutBuilder(
            builder: (context, viewport) => SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(24, 24, 24, 20),
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  minHeight: (viewport.maxHeight - 44).clamp(
                    0,
                    double.infinity,
                  ),
                ),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const SizedBox(height: 12),
                        CircleAvatar(
                          radius: 38,
                          backgroundColor: Colors.white.withValues(alpha: .12),
                          foregroundColor: Colors.white,
                          child: widget.name == null
                              ? const Icon(CupertinoIcons.person_fill, size: 34)
                              : Text(
                                  widget.name!.characters.first.toUpperCase(),
                                  textScaler: TextScaler.noScaling,
                                  style: const TextStyle(
                                    fontSize: 30,
                                    fontWeight: FontWeight.w400,
                                  ),
                                ),
                        ),
                        const SizedBox(height: 20),
                        Text(
                          widget.name ?? 'New conversation',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.headlineLarge
                              ?.copyWith(
                                fontWeight: FontWeight.w400,
                                color: Colors.white,
                              ),
                        ),
                        const SizedBox(height: 10),
                        Text(
                          status,
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.bodyLarge
                              ?.copyWith(
                                color: _state == PreviewCallState.failed
                                    ? const Color(0xFFFF8A80)
                                    : Colors.white70,
                              ),
                        ),
                        const SizedBox(height: 8),
                        Text(
                          widget.name == null
                              ? groupedCallId(widget.callId)
                              : 'Connect Audio',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(color: Colors.white54, height: 1.6),
                        ),
                        const SizedBox(height: 28),
                      ],
                    ),
                    Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (!incoming && !done)
                          Wrap(
                            alignment: WrapAlignment.center,
                            spacing: 44,
                            runSpacing: 24,
                            children: [
                              _CallAction(
                                controlKey: const ValueKey('mute-control'),
                                selected: _muted,
                                icon: _muted
                                    ? CupertinoIcons.mic_slash_fill
                                    : CupertinoIcons.mic_fill,
                                label: _muted ? 'Unmute' : 'Mute',
                                onTap: () => setState(() => _muted = !_muted),
                              ),
                              _CallAction(
                                controlKey: const ValueKey('speaker-control'),
                                selected: _speaker,
                                icon: _speaker
                                    ? CupertinoIcons.speaker_2_fill
                                    : CupertinoIcons.speaker_1_fill,
                                label: 'Speaker',
                                onTap: () =>
                                    setState(() => _speaker = !_speaker),
                              ),
                            ],
                          ),
                        if (done) ...[
                          ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 280),
                            child: Text(
                              _state == PreviewCallState.failed
                                  ? 'The other person could not be reached. Try again when you’re ready.'
                                  : _state == PreviewCallState.busy
                                  ? 'They’re in another conversation. Try again later.'
                                  : 'Thanks for trying the call preview.',
                              textAlign: TextAlign.center,
                              style: Theme.of(context).textTheme.bodyMedium
                                  ?.copyWith(color: Colors.white70),
                            ),
                          ),
                          const SizedBox(height: 24),
                          FilledButton.icon(
                            style: FilledButton.styleFrom(
                              backgroundColor: AppTheme.callColor,
                              foregroundColor: Colors.white,
                            ),
                            onPressed: () =>
                                _scenario(PreviewCallState.outgoing),
                            icon: const Icon(
                              CupertinoIcons.arrow_clockwise,
                              size: 20,
                            ),
                            label: const Text('Try preview again'),
                          ),
                        ],
                        const SizedBox(height: 28),
                      ],
                    ),
                    Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (!done)
                          Wrap(
                            alignment: WrapAlignment.center,
                            spacing: 64,
                            runSpacing: 24,
                            children: [
                              _CallAction(
                                controlKey: const ValueKey('end-call'),
                                icon: CupertinoIcons.phone_down_fill,
                                label: incoming ? 'Decline' : 'End',
                                color: const Color(0xFFFF453A),
                                onTap: () => _scenario(PreviewCallState.ended),
                              ),
                              if (incoming)
                                _CallAction(
                                  controlKey: const ValueKey('accept-call'),
                                  icon: CupertinoIcons.phone_fill,
                                  label: 'Accept',
                                  color: AppTheme.callColor,
                                  onTap: () =>
                                      _scenario(PreviewCallState.active),
                                ),
                            ],
                          ),
                        const SizedBox(height: 16),
                        TextButton(
                          key: const ValueKey('close-call-preview'),
                          style: TextButton.styleFrom(
                            foregroundColor: Colors.white70,
                          ),
                          onPressed: () => Navigator.pop(context, true),
                          child: const Text('Back to calls'),
                        ),
                        const SizedBox(height: 8),
                        Text(
                          'Not connected',
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(color: Colors.white70),
                        ),
                        const SizedBox(height: 6),
                        Text(
                          'Design preview only. No call is placed and no audio is used.',
                          textAlign: TextAlign.center,
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(fontSize: 12, color: Colors.white54),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _CallAction extends StatelessWidget {
  const _CallAction({
    required this.controlKey,
    this.selected = false,
    required this.icon,
    required this.label,
    required this.onTap,
    this.color,
  });
  final Key controlKey;
  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final Color? color;
  @override
  Widget build(BuildContext context) => Column(
    mainAxisSize: MainAxisSize.min,
    children: [
      IconButton.filledTonal(
        key: controlKey,
        isSelected: selected,
        tooltip: label,
        onPressed: onTap,
        style: IconButton.styleFrom(
          backgroundColor: selected
              ? Colors.white
              : color ?? Colors.white.withValues(alpha: .16),
          foregroundColor: selected ? Colors.black : Colors.white,
          fixedSize: const Size(72, 72),
          shape: const CircleBorder(),
        ),
        icon: Icon(icon, size: 29),
      ),
      const SizedBox(height: 10),
      Text(
        label,
        style: Theme.of(context).textTheme.bodyMedium
            ?.copyWith(color: Colors.white),
      ),
    ],
  );
}
