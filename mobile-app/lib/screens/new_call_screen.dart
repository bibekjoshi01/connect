import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/cupertino.dart';
import 'package:flutter/services.dart';

import '../ui/app_theme.dart';
import 'call_preview_screen.dart';

class NewCallScreen extends StatefulWidget {
  const NewCallScreen({super.key, this.embedded = false});
  final bool embedded;

  @override
  State<NewCallScreen> createState() => _NewCallScreenState();
}

class _NewCallScreenState extends State<NewCallScreen> {
  String _callId = '';
  String? _error;

  void _append(String character) {
    if (_callId.length == 32) return;
    setState(() {
      _callId += character;
      _error = null;
    });
  }

  void _delete() => setState(() {
    if (_callId.isNotEmpty) {
      _callId = _callId.substring(0, _callId.length - 1);
    }
    _error = null;
  });

  void _clear() => setState(() {
    _callId = '';
    _error = null;
  });

  Future<void> _paste() async {
    try {
      final clipboard = await Clipboard.getData(Clipboard.kTextPlain);
      if (!mounted) return;
      final value = clipboard?.text?.trim().toLowerCase() ?? '';
      setState(() {
        if (RegExp(r'^[0-9a-f]{32}$').hasMatch(value)) {
          _callId = value;
          _error = null;
        } else {
          _error = 'Paste a 32-character Call ID using 0–9 and A–F.';
        }
      });
    } on PlatformException {
      if (mounted) {
        setState(
          () => _error = 'Unable to paste. Use the keypad to enter a Call ID.',
        );
      }
    }
  }

  Future<void> _preview() async {
    if (_callId.length != 32) {
      setState(() => _error = 'Enter a 32-character Call ID.');
      return;
    }
    final close = await Navigator.of(context).push<bool>(
      MaterialPageRoute(builder: (_) => CallPreviewScreen(callId: _callId)),
    );
    if (mounted && close == true) {
      if (widget.embedded) {
        _clear();
      } else {
        Navigator.pop(context);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final groupedId = [
      for (var i = 0; i < _callId.length; i += 8)
        _callId.substring(i, math.min(i + 8, _callId.length)),
    ].join(' ');
    return Scaffold(
      backgroundColor: colors.surface,
      appBar: widget.embedded ? null : AppBar(title: const Text('New call')),
      body: SafeArea(
        child: LayoutBuilder(
          builder: (context, viewport) => SingleChildScrollView(
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 20),
            child: ConstrainedBox(
              constraints: BoxConstraints(
                minHeight: math.max(0, viewport.maxHeight - 40),
              ),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 330),
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      const SizedBox(height: 8),
                      ConstrainedBox(
                        constraints: const BoxConstraints(minHeight: 70),
                        child: Center(
                          child: Text(
                            _callId.isEmpty
                                ? 'Call ID'
                                : groupedId.toUpperCase(),
                            key: const ValueKey('call-id-display'),
                            textAlign: TextAlign.center,
                            style: theme.textTheme.headlineMedium?.copyWith(
                              fontSize: _callId.isEmpty ? 28 : 22,
                              fontWeight: FontWeight.w400,
                              letterSpacing: -.6,
                              color: _callId.isEmpty
                                  ? colors.onSurfaceVariant
                                  : colors.onSurface,
                            ),
                          ),
                        ),
                      ),
                      Text(
                        '${_callId.length}/32',
                        key: const ValueKey('call-id-count'),
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                      ),
                      if (_error != null)
                        Padding(
                          padding: const EdgeInsets.only(top: 12),
                          child: Semantics(
                            liveRegion: true,
                            child: Text(
                              _error!,
                              key: const ValueKey('call-id-error'),
                              textAlign: TextAlign.center,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                color: colors.error,
                              ),
                            ),
                          ),
                        ),
                      const SizedBox(height: 16),
                      // Keep all six hex keys in one balanced row on small phones.
                      Row(
                        children: [
                          for (final letter in ['a', 'b', 'c', 'd', 'e', 'f'])
                            Expanded(
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 2,
                                ),
                                child: CupertinoButton(
                                  key: ValueKey('dial-$letter'),
                                  minimumSize: const Size(44, 44),
                                  padding: const EdgeInsets.symmetric(
                                    vertical: 12,
                                  ),
                                  color: colors.surfaceContainerLowest,
                                  borderRadius: BorderRadius.circular(10),
                                  onPressed: () => _append(letter),
                                  child: Text(
                                    letter.toUpperCase(),
                                    textScaler: TextScaler.noScaling,
                                    style: theme.textTheme.bodyLarge?.copyWith(
                                      color: colors.primary,
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                                ),
                              ),
                            ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      for (final row in ['123', '456', '789'])
                        Row(
                          mainAxisAlignment: MainAxisAlignment.spaceEvenly,
                          children: [
                            for (final digit in row.split(''))
                              Expanded(
                                child: _DialKey(
                                  key: ValueKey('dial-$digit'),
                                  label: digit,
                                  onPressed: () => _append(digit),
                                ),
                              ),
                          ],
                        ),
                      Row(
                        mainAxisAlignment: MainAxisAlignment.spaceEvenly,
                        children: [
                          Expanded(
                            child: _DialKey(
                              key: const ValueKey('paste-call-id'),
                              icon: CupertinoIcons.doc_on_clipboard,
                              tooltip: 'Paste Call ID',
                              onPressed: _paste,
                              plain: true,
                            ),
                          ),
                          Expanded(
                            child: _DialKey(
                              key: const ValueKey('dial-0'),
                              label: '0',
                              onPressed: () => _append('0'),
                            ),
                          ),
                          Expanded(
                            child: _DialKey(
                              key: const ValueKey('delete-call-id'),
                              icon: CupertinoIcons.delete_left,
                              tooltip: 'Delete last character. Hold to clear.',
                              onPressed: _callId.isEmpty ? null : _delete,
                              onLongPress: _callId.isEmpty ? null : _clear,
                              plain: true,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 14),
                      IconButton.filled(
                        key: const ValueKey('preview-call'),
                        tooltip: 'Preview call',
                        onPressed: _preview,
                        style: IconButton.styleFrom(
                          backgroundColor: AppTheme.callColor,
                          foregroundColor: Colors.white,
                          fixedSize: const Size(76, 76),
                          shape: const CircleBorder(),
                        ),
                        icon: const Icon(CupertinoIcons.phone_fill),
                        iconSize: 32,
                      ),
                      const SizedBox(height: 20),
                      Text(
                        'Design preview · No call is placed',
                        textAlign: TextAlign.center,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _DialKey extends StatelessWidget {
  const _DialKey({
    super.key,
    this.label,
    this.icon,
    this.tooltip,
    required this.onPressed,
    this.onLongPress,
    this.plain = false,
  });
  final String? label;
  final IconData? icon;
  final String? tooltip;
  final VoidCallback? onPressed;
  final VoidCallback? onLongPress;
  final bool plain;
  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.all(7),
      child: Center(
        child: TextButton(
          onPressed: onPressed,
          onLongPress: onLongPress,
          style: TextButton.styleFrom(
            foregroundColor: colors.onSurface,
            disabledForegroundColor: colors.onSurfaceVariant.withValues(
              alpha: .4,
            ),
            backgroundColor: plain
                ? Colors.transparent
                : colors.surfaceContainerHigh,
            minimumSize: const Size(76, 76),
            overlayColor: colors.onSurface.withValues(alpha: .08),
            padding: const EdgeInsets.all(12),
            shape: const CircleBorder(),
          ),
          child: icon != null
              ? Tooltip(
                  message: tooltip!,
                  triggerMode: TooltipTriggerMode.manual,
                  child: Icon(icon, size: 26),
                )
              : Text(
                  label!,
                  textScaler: TextScaler.noScaling,
                  style: const TextStyle(
                    fontSize: 36,
                    fontWeight: FontWeight.w400,
                    height: 1.25,
                    letterSpacing: -.8,
                  ),
                ),
        ),
      ),
    );
  }
}
