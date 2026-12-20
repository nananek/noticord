import 'package:material_ui/material_ui.dart';

import '../chat/chat_controller.dart';
import '../theme.dart';
import 'component_buttons.dart';
import 'message_tile.dart';

class Timeline extends StatefulWidget {
  const Timeline({
    super.key,
    required this.chat,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final ChatController chat;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  State<Timeline> createState() => _TimelineState();
}

class _TimelineState extends State<Timeline> {
  final ScrollController _scroll = ScrollController();
  String? _lastSelectedId;
  int _lastMessageCount = 0;
  String? _lastMessageId;

  @override
  void initState() {
    super.initState();
    _snapshot();
    widget.chat.addListener(_onChatChanged);
  }

  @override
  void didUpdateWidget(covariant Timeline oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.chat != widget.chat) {
      oldWidget.chat.removeListener(_onChatChanged);
      widget.chat.addListener(_onChatChanged);
      _snapshot();
    }
  }

  @override
  void dispose() {
    widget.chat.removeListener(_onChatChanged);
    _scroll.dispose();
    super.dispose();
  }

  void _snapshot() {
    final chat = widget.chat;
    _lastSelectedId = chat.selected?.id;
    _lastMessageCount = chat.messages.length;
    _lastMessageId = chat.messages.isEmpty ? null : chat.messages.last.id;
  }

  void _onChatChanged() {
    final chat = widget.chat;
    final selectedId = chat.selected?.id;
    final count = chat.messages.length;
    final lastId = count == 0 ? null : chat.messages.last.id;
    final channelChanged = selectedId != _lastSelectedId;
    final appended = count > _lastMessageCount && lastId != _lastMessageId;
    _lastSelectedId = selectedId;
    _lastMessageCount = count;
    _lastMessageId = lastId;
    if (channelChanged || appended) _scrollToBottom();
  }

  void _scrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scroll.hasClients) return;
      _scroll.jumpTo(_scroll.position.maxScrollExtent);
    });
  }

  @override
  Widget build(BuildContext context) {
    final chat = widget.chat;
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
    final messages = chat.messages;
    return Column(
      children: [
        if (chat.loadMessageError != null)
          Container(
            width: double.infinity,
            color: NoticordColors.dangerSoft,
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Text(
              chat.loadMessageError!,
              style: const TextStyle(fontSize: 14, color: NoticordColors.danger),
            ),
          ),
        Expanded(
          child: messages.isEmpty
              ? const Center(
                  child: Padding(
                    padding: EdgeInsets.all(24),
                    child: Text(
                      'メッセージはまだありません',
                      style: TextStyle(fontSize: 16, color: NoticordColors.muted),
                    ),
                  ),
                )
              : ListView.builder(
                  controller: _scroll,
                  padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 12),
                  itemCount: messages.length,
                  itemBuilder: (context, index) {
                    final message = messages[index];
                    return MessageTile(
                      key: ValueKey('message-${message.id}'),
                      message: message,
                      onInteract: widget.onInteract,
                      onOpenUrl: widget.onOpenUrl,
                    );
                  },
                ),
        ),
      ],
    );
  }
}
