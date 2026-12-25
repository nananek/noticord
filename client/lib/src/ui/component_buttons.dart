import 'package:material_ui/material_ui.dart';

import '../models/models.dart';
import '../theme.dart';

typedef InteractCallback =
    Future<void> Function(
      String messageId,
      String customId,
      List<String> values,
    );
typedef OpenUrlCallback = Future<void> Function(Uri uri);

class ComponentButtons extends StatefulWidget {
  const ComponentButtons({
    super.key,
    required this.messageId,
    required this.rows,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final String messageId;
  final List<ComponentRow> rows;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  State<ComponentButtons> createState() => _ComponentButtonsState();
}

class _ComponentButtonsState extends State<ComponentButtons> {
  final Set<String> _busy = {};
  final Map<String, Set<String>> _multiSelected = {};

  Future<void> _interact(
    String customId, [
    List<String> values = const [],
  ]) async {
    if (_busy.contains(customId)) return;
    setState(() => _busy.add(customId));
    try {
      await widget.onInteract(widget.messageId, customId, values);
    } finally {
      if (mounted) {
        setState(() => _busy.remove(customId));
      }
    }
  }

  Uri? _parseHttpUrl(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null) return null;
    if ((uri.scheme != 'http' && uri.scheme != 'https') || uri.host.isEmpty) {
      return null;
    }
    return uri;
  }

  Widget _button({
    required String label,
    required int style,
    required bool disabled,
    required VoidCallback onPressed,
  }) {
    Color background;
    Color foreground;
    Color border;
    switch (style) {
      case 1:
        background = const Color(0xFF5865F2);
        foreground = Colors.white;
        border = background;
      case 3:
        background = const Color(0xFF248046);
        foreground = Colors.white;
        border = background;
      case 4:
        background = const Color(0xFFDA373C);
        foreground = Colors.white;
        border = background;
      case 5:
        background = Colors.transparent;
        foreground = NoticordColors.accent;
        border = NoticordColors.accent;
      default:
        background = NoticordColors.surfaceAlt;
        foreground = NoticordColors.fg;
        border = NoticordColors.lineStrong;
    }
    return TextButton(
      onPressed: disabled ? null : onPressed,
      style: TextButton.styleFrom(
        backgroundColor: background,
        foregroundColor: foreground,
        disabledBackgroundColor: background.withValues(alpha: 0.55),
        disabledForegroundColor: foreground.withValues(alpha: 0.75),
        side: BorderSide(color: border),
        minimumSize: const Size(0, 36),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
        textStyle: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
      ),
      child: Text(label),
    );
  }

  String _optionLabel(ComponentOption option) =>
      option.label.isEmpty ? option.value : option.label;

  Widget? _select(ComponentItem item) {
    if (item.customId.isEmpty) return null;
    final options = item.options.where((o) => o.value.isNotEmpty).toList();
    if (options.isEmpty) return null;
    final busy = _busy.contains(item.customId);
    final placeholder = item.placeholder.isEmpty
        ? '選択してください'
        : item.placeholder;

    if (item.isMultiSelect) {
      final selected = _multiSelected.putIfAbsent(
        item.customId,
        () => <String>{},
      );
      final minValues = item.minValues < 1 ? 1 : item.minValues;
      final canSubmit =
          !busy &&
          selected.length >= minValues &&
          selected.length <= item.maxValues;
      final values = [
        for (final option in options)
          if (selected.contains(option.value)) option.value,
      ];
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (item.placeholder.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text(
                placeholder,
                style: const TextStyle(
                  fontSize: 14,
                  color: NoticordColors.muted,
                ),
              ),
            ),
          for (final option in options)
            CheckboxListTile(
              key: ValueKey('component-${item.customId}-${option.value}'),
              value: selected.contains(option.value),
              dense: true,
              contentPadding: EdgeInsets.zero,
              controlAffinity: ListTileControlAffinity.leading,
              onChanged: busy
                  ? null
                  : (checked) {
                      setState(() {
                        if (checked == true) {
                          if (selected.length < item.maxValues) {
                            selected.add(option.value);
                          }
                        } else {
                          selected.remove(option.value);
                        }
                      });
                    },
              title: Text(
                _optionLabel(option),
                style: const TextStyle(fontSize: 15, color: NoticordColors.fg),
              ),
              subtitle: option.description.isEmpty
                  ? null
                  : Text(
                      option.description,
                      style: const TextStyle(
                        fontSize: 13,
                        color: NoticordColors.muted,
                      ),
                    ),
            ),
          const SizedBox(height: 4),
          FilledButton(
            onPressed: canSubmit
                ? () => _interact(item.customId, values)
                : null,
            child: const Text('送信'),
          ),
        ],
      );
    }

    return DropdownButtonFormField<String>(
      key: ValueKey('component-${item.customId}'),
      initialValue: null,
      isExpanded: true,
      hint: Text(placeholder),
      decoration: const InputDecoration(
        isDense: true,
        border: OutlineInputBorder(),
      ),
      items: [
        for (final option in options)
          DropdownMenuItem<String>(
            value: option.value,
            child: Text(
              option.description.isEmpty
                  ? _optionLabel(option)
                  : '${_optionLabel(option)} — ${option.description}',
              overflow: TextOverflow.ellipsis,
            ),
          ),
      ],
      onChanged: busy
          ? null
          : (value) {
              if (value == null || value.isEmpty) return;
              _interact(item.customId, [value]);
            },
    );
  }

  @override
  Widget build(BuildContext context) {
    final rowWidgets = <Widget>[];
    for (final row in widget.rows) {
      if (row.type != 1) continue;
      final buttons = <Widget>[];
      final selects = <Widget>[];
      for (final item in row.items) {
        if (item.isSelect) {
          final select = _select(item);
          if (select != null) selects.add(select);
          continue;
        }
        if (!item.isButton) continue;
        final label = item.label.isEmpty ? 'Button' : item.label;
        if (item.isLinkButton) {
          final uri = _parseHttpUrl(item.url);
          if (uri == null) continue;
          buttons.add(
            _button(
              label: label,
              style: 5,
              disabled: item.disabled,
              onPressed: () => widget.onOpenUrl(uri),
            ),
          );
          continue;
        }
        if (item.customId.isEmpty) continue;
        final busy = _busy.contains(item.customId);
        buttons.add(
          _button(
            label: label,
            style: item.style,
            disabled: item.disabled || busy,
            onPressed: () => _interact(item.customId),
          ),
        );
      }
      final children = <Widget>[
        ...selects,
        if (buttons.isNotEmpty)
          Wrap(spacing: 8, runSpacing: 8, children: buttons),
      ];
      if (children.isNotEmpty) {
        rowWidgets.add(
          children.length == 1
              ? children.first
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: children,
                ),
        );
      }
    }
    if (rowWidgets.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(top: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (var i = 0; i < rowWidgets.length; i++) ...[
            if (i > 0) const SizedBox(height: 8),
            rowWidgets[i],
          ],
        ],
      ),
    );
  }
}
