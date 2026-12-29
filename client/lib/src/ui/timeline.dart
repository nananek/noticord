import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../chat/chat_controller.dart';
import '../models/models.dart';
import '../theme.dart';
import 'component_buttons.dart';
import 'message_tile.dart';

/// Short single-line preview for a mailbox row: body text, or the first
/// embed's title/description when the body is empty.
String mailboxPreviewText(Message message) {
  String collapse(String value) =>
      value.replaceAll(RegExp(r'\s+'), ' ').trim();
  final content = collapse(message.content);
  if (content.isNotEmpty) return content;
  for (final embed in message.embeds) {
    final parts = <String>[];
    if (embed.title.trim().isNotEmpty) parts.add(embed.title);
    if (embed.description.trim().isNotEmpty) parts.add(embed.description);
    final combined = collapse(parts.join(' '));
    if (combined.isNotEmpty) return combined;
  }
  return '';
}

/// Mailbox-style message list with the message body below it on wide
/// screens, or a navigable list/detail pair on narrow screens.
class Timeline extends StatefulWidget {
  const Timeline({
    super.key,
    required this.chat,
    required this.onInteract,
    required this.onOpenUrl,
    this.wide,
  });

  final ChatController chat;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;
  final bool? wide;

  @override
  State<Timeline> createState() => _TimelineState();
}

class _TimelineState extends State<Timeline> {
  int _handledDetailRevision = 0;

  ChatController get chat => widget.chat;
  InteractCallback get onInteract => widget.onInteract;
  OpenUrlCallback get onOpenUrl => widget.onOpenUrl;

  @override
  void didUpdateWidget(covariant Timeline oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!identical(oldWidget.chat, widget.chat)) {
      _handledDetailRevision = 0;
    }
  }

  void _openDetail(BuildContext context, Message message) {
    unawaited(chat.selectMessage(message.id));
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => MessageDetailPage(
          chat: chat,
          onInteract: onInteract,
          onOpenUrl: onOpenUrl,
        ),
      ),
    );
  }

  void _scheduleNotificationDetail(BuildContext context, bool isWide) {
    final revision = chat.detailOpenRevision;
    if (revision == _handledDetailRevision) return;
    _handledDetailRevision = revision;
    if (isWide || chat.selectedMessage == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final stillWide =
          widget.wide ?? MediaQuery.sizeOf(context).width >= 760;
      if (stillWide || widget.chat.selectedMessage == null) return;
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => MessageDetailPage(
            chat: widget.chat,
            onInteract: widget.onInteract,
            onOpenUrl: widget.onOpenUrl,
          ),
        ),
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: chat,
      builder: (context, _) => _buildContent(context),
    );
  }

  Widget _buildContent(BuildContext context) {
    final isWide = widget.wide ?? MediaQuery.sizeOf(context).width >= 760;
    _scheduleNotificationDetail(context, isWide);
    if (chat.selected == null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            chat.loadingChannels ? '読み込み中…' : 'チャンネルを選択してください',
            style: const TextStyle(fontSize: 16, color: NoticordColors.muted),
          ),
        ),
      );
    }
    if (chat.loadingMessages && chat.messages.isEmpty) {
      return const Center(
        child: CircularProgressIndicator(color: NoticordColors.accent),
      );
    }
    final error = chat.loadMessageError == null
        ? const SizedBox.shrink()
        : Container(
            width: double.infinity,
            color: NoticordColors.dangerSoft,
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Text(
              chat.loadMessageError!,
              style: const TextStyle(
                fontSize: 14,
                color: NoticordColors.danger,
              ),
            ),
          );
    if (!isWide) {
      return Column(
        children: [
          error,
          Expanded(
            child: _MessageListPane(
              chat: chat,
              onSelect: (message) => _openDetail(context, message),
            ),
          ),
        ],
      );
    }
    return Column(
      children: [
        error,
        Expanded(
          child: _SplitMailbox(
            chat: chat,
            onInteract: onInteract,
            onOpenUrl: onOpenUrl,
          ),
        ),
      ],
    );
  }
}

/// In-memory persistence for the desktop split height (best-effort across
/// widget recreation; no platform plugin dependency).
double? _savedMailboxSplitFraction;

class _SplitMailbox extends StatefulWidget {
  const _SplitMailbox({
    required this.chat,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final ChatController chat;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  State<_SplitMailbox> createState() => _SplitMailboxState();
}

class _SplitMailboxState extends State<_SplitMailbox> {
  static const double _min = 0.15;
  static const double _max = 0.85;
  static const double _defaultFraction = 0.5;

  late double _fraction =
      ((_savedMailboxSplitFraction ?? _defaultFraction).clamp(_min, _max))
          .toDouble();

  void _setFraction(double value) {
    setState(() {
      _fraction = value.clamp(_min, _max).toDouble();
      _savedMailboxSplitFraction = _fraction;
    });
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final height = constraints.maxHeight;
        final listHeight = height <= 0
            ? 0.0
            : (height * _fraction).clamp(height * _min, height * _max).toDouble();
        return Column(
          children: [
            SizedBox(
              height: listHeight,
              child: _MessageListPane(
                chat: widget.chat,
                onSelect: (message) =>
                    unawaited(widget.chat.selectMessage(message.id)),
              ),
            ),
            Semantics(
              label: '一覧と本文の高さを調整',
              child: MouseRegion(
                cursor: SystemMouseCursors.resizeRow,
                child: GestureDetector(
                  key: const ValueKey('mailbox-splitter'),
                  behavior: HitTestBehavior.opaque,
                  onVerticalDragUpdate: (details) {
                    if (height <= 0) return;
                    _setFraction(
                      _fraction + details.delta.dy / height,
                    );
                  },
                  onDoubleTap: () => _setFraction(_defaultFraction),
                  child: Container(
                    height: 12,
                    color: NoticordColors.surfaceAlt,
                    alignment: Alignment.center,
                    child: Container(
                      width: 44,
                      height: 3,
                      decoration: BoxDecoration(
                        color: NoticordColors.line,
                        borderRadius: BorderRadius.circular(999),
                      ),
                    ),
                  ),
                ),
              ),
            ),
            Expanded(
              child: Column(
                children: [
                  _DetailHeader(chat: widget.chat),
                  const Divider(height: 1, color: NoticordColors.line),
                  Expanded(
                    child: _MessageDetailBody(
                      chat: widget.chat,
                      onInteract: widget.onInteract,
                      onOpenUrl: widget.onOpenUrl,
                    ),
                  ),
                ],
              ),
            ),
          ],
        );
      },
    );
  }
}

class _MessageListPane extends StatelessWidget {
  const _MessageListPane({required this.chat, required this.onSelect});

  final ChatController chat;
  final ValueChanged<Message> onSelect;

  Future<void> _showMessageMenu(
    BuildContext context,
    Message message,
  ) async {
    final action = await showModalBottomSheet<String>(
      context: context,
      builder: (sheetContext) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: const Text('既読にする'),
              onTap: () => Navigator.pop(sheetContext, 'read'),
            ),
            ListTile(
              title: const Text('未読にする'),
              onTap: () => Navigator.pop(sheetContext, 'unread'),
            ),
            ListTile(
              title: const Text(
                '削除',
                style: TextStyle(color: NoticordColors.danger),
              ),
              onTap: () => Navigator.pop(sheetContext, 'delete'),
            ),
          ],
        ),
      ),
    );
    if (action == null || !context.mounted) return;
    if (action == 'read') {
      unawaited(chat.markRead(message.id));
    } else if (action == 'unread') {
      unawaited(chat.markUnread(message.id));
    } else if (action == 'delete') {
      await _confirmDeleteMessage(context, message);
    }
  }

  Future<void> _confirmDeleteMessage(
    BuildContext context,
    Message message,
  ) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('メッセージを削除'),
        content: const Text('このメッセージを削除しますか？\nこの操作は元に戻せません。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, false),
            child: const Text('キャンセル'),
          ),
          TextButton(
            onPressed: () => Navigator.pop(dialogContext, true),
            child: const Text('削除'),
          ),
        ],
      ),
    );
    if (ok != true || !context.mounted) return;
    try {
      await chat.deleteMessage(message.id);
    } catch (_) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('メッセージを削除できませんでした')),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final messages = chat.messages;
    if (messages.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'メッセージはありません',
            style: TextStyle(fontSize: 16, color: NoticordColors.muted),
          ),
        ),
      );
    }
    final selectedId = chat.selectedMessage?.id;
    return ListView.builder(
      padding: EdgeInsets.zero,
      itemCount: messages.length,
      itemBuilder: (context, index) {
        final message = messages[index];
        return _MessageListTile(
          key: ValueKey('mail-row-${message.id}'),
          message: message,
          selected: message.id == selectedId,
          onTap: () => onSelect(message),
          onLongPress: () => unawaited(_showMessageMenu(context, message)),
        );
      },
    );
  }
}

class _MessageListTile extends StatelessWidget {
  const _MessageListTile({
    super.key,
    required this.message,
    required this.selected,
    required this.onTap,
    required this.onLongPress,
  });

  final Message message;
  final bool selected;
  final VoidCallback onTap;
  final VoidCallback onLongPress;

  Color get _background {
    if (selected) return NoticordColors.accentSoft;
    if (message.awaiting) return const Color(0x223D2427);
    if (message.unread) return const Color(0x143BA55D);
    return Colors.transparent;
  }

  @override
  Widget build(BuildContext context) {
    final name = message.username.isEmpty ? 'noticord' : message.username;
    final preview = mailboxPreviewText(message);
    final emphasized = message.unread || message.awaiting;
    final leftColor = message.awaiting
        ? NoticordColors.danger
        : (selected ? NoticordColors.accent : null);
    return Semantics(
      button: true,
      selected: selected,
      label: message.awaiting ? '未対応' : (message.unread ? '未読' : null),
      child: Material(
        color: _background,
        child: InkWell(
          onTap: onTap,
          onLongPress: onLongPress,
          child: Container(
            decoration: BoxDecoration(
              border: Border(
                left: leftColor == null
                    ? BorderSide.none
                    : BorderSide(color: leftColor, width: 3),
                bottom: const BorderSide(color: NoticordColors.line),
              ),
            ),
            padding: const EdgeInsets.fromLTRB(13, 10, 16, 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                SizedBox(
                  width: 64,
                  child: Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: message.awaiting
                          ? Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 1,
                              ),
                              decoration: BoxDecoration(
                                color: NoticordColors.danger,
                                borderRadius: BorderRadius.circular(999),
                              ),
                              child: const Text(
                                '未対応',
                                style: TextStyle(
                                  color: Colors.white,
                                  fontSize: 12,
                                  fontWeight: FontWeight.w600,
                                  height: 1.4,
                                ),
                              ),
                            )
                          : (message.unread
                              ? Container(
                                  width: 10,
                                  height: 10,
                                  decoration: const BoxDecoration(
                                    color: NoticordColors.accent,
                                    shape: BoxShape.circle,
                                  ),
                                )
                              : const SizedBox.shrink()),
                    ),
                  ),
                ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 15,
                                fontWeight: emphasized
                                    ? FontWeight.w700
                                    : FontWeight.w600,
                                color: emphasized
                                    ? Colors.white
                                    : NoticordColors.fg,
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Text(
                            formatMessageTime(message.createdAt),
                            style: const TextStyle(
                              fontSize: 12,
                              color: NoticordColors.muted,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 2),
                      Text(
                        preview,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 14,
                          color: emphasized
                              ? NoticordColors.fg
                              : NoticordColors.muted,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _MessageDetailBody extends StatelessWidget {
  const _MessageDetailBody({
    required this.chat,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final ChatController chat;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  Widget build(BuildContext context) {
    final message = chat.selectedMessage;
    if (message == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'メッセージを選択してください',
            style: TextStyle(fontSize: 16, color: NoticordColors.muted),
          ),
        ),
      );
    }
    return SingleChildScrollView(
      key: ValueKey('message-detail-${message.id}'),
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: MessageTile(
        message: message,
        onInteract: onInteract,
        onOpenUrl: onOpenUrl,
      ),
    );
  }
}

class _MessageNavButton extends StatelessWidget {
  const _MessageNavButton({
    required this.label,
    required this.tooltip,
    required this.enabled,
    required this.onPressed,
  });

  final String label;
  final String tooltip;
  final bool enabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: TextButton(
        onPressed: enabled ? onPressed : null,
        style: TextButton.styleFrom(
          foregroundColor: NoticordColors.fg,
          disabledForegroundColor: NoticordColors.muted,
          minimumSize: const Size(48, 40),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        ),
        child: Text(label),
      ),
    );
  }
}

class _MessageNavigation extends StatelessWidget {
  const _MessageNavigation({required this.chat});

  final ChatController chat;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _MessageNavButton(
          label: '前',
          tooltip: '前のメッセージ',
          enabled: chat.hasPreviousMessage,
          onPressed: () => unawaited(chat.selectPreviousMessage()),
        ),
        const SizedBox(width: 4),
        _MessageNavButton(
          label: '次',
          tooltip: '次のメッセージ',
          enabled: chat.hasNextMessage,
          onPressed: () => unawaited(chat.selectNextMessage()),
        ),
      ],
    );
  }
}

class _DetailHeader extends StatelessWidget {
  const _DetailHeader({required this.chat});

  final ChatController chat;

  @override
  Widget build(BuildContext context) {
    final index = chat.selectedMessageIndex;
    final position = index >= 0 ? '${index + 1} / ${chat.messages.length}' : '';
    return Container(
      height: 52,
      padding: const EdgeInsets.symmetric(horizontal: 12),
      color: NoticordColors.surfaceAlt,
      child: Row(
        children: [
          if (position.isNotEmpty)
            Text(
              position,
              style: const TextStyle(fontSize: 13, color: NoticordColors.muted),
            ),
          const Spacer(),
          _MessageNavigation(chat: chat),
        ],
      ),
    );
  }
}

/// Narrow-screen detail page pushed from the message list.
class MessageDetailPage extends StatelessWidget {
  const MessageDetailPage({
    super.key,
    required this.chat,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final ChatController chat;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: chat,
      builder: (context, _) {
        return Scaffold(
          backgroundColor: NoticordColors.bg,
          appBar: AppBar(
            backgroundColor: NoticordColors.surface,
            foregroundColor: NoticordColors.fg,
            elevation: 0,
            title: Text(
              chat.selected?.name ?? 'noticord',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w700,
                color: NoticordColors.fg,
              ),
            ),
            actions: [
              _MessageNavigation(chat: chat),
              const SizedBox(width: 4),
            ],
          ),
          body: _MessageDetailBody(
            chat: chat,
            onInteract: onInteract,
            onOpenUrl: onOpenUrl,
          ),
        );
      },
    );
  }
}
