import 'package:material_ui/material_ui.dart';

import '../chat/chat_controller.dart';
import '../models/models.dart';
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
  bool _showJump = false;
  String? _lastSelectedId;
  int _lastMessageCount = 0;
  String? _lastMessageId;
  List<Message>? _lastMessages;

  @override
  void initState() {
    super.initState();
    _snapshot();
    _scroll.addListener(_onScroll);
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
    _lastMessages = chat.messages;
  }

  void _onScroll() {
    if (!_scroll.hasClients) return;
    final pos = _scroll.position;
    final show = pos.maxScrollExtent - pos.pixels >= 120;
    if (show != _showJump) setState(() => _showJump = show);
  }

  void _jumpToLatest() {
    if (!_scroll.hasClients) return;
    _scroll.animateTo(
      _scroll.position.maxScrollExtent,
      duration: const Duration(milliseconds: 300),
      curve: Curves.easeOut,
    );
  }

  void _onChatChanged() {
    final chat = widget.chat;
    final selectedId = chat.selected?.id;
    final count = chat.messages.length;
    final lastId = count == 0 ? null : chat.messages.last.id;
    final channelChanged = selectedId != _lastSelectedId;
    final appended = count > _lastMessageCount && lastId != _lastMessageId;
    final listChanged = !identical(chat.messages, _lastMessages);
    // Whether the user is at the bottom must be read before the list
    // rebuilds: after the rebuild, maxScrollExtent already reflects the
    // new content and the old reading position is lost.
    final wasAtBottom =
        _scroll.hasClients &&
        _scroll.position.maxScrollExtent - _scroll.position.pixels < 120;
    _lastSelectedId = selectedId;
    _lastMessageCount = count;
    _lastMessageId = lastId;
    _lastMessages = chat.messages;
    if (channelChanged) {
      if (_showJump) setState(() => _showJump = false);
      _scrollToBottom();
    } else if (appended || (wasAtBottom && listChanged)) {
      // Follow changes only while the user is already at the bottom.
      // This covers updates to an existing message as well as appends:
      // a component button press can change a message's height through
      // an update event, and keeping the old offset would shift the
      // view up even though the user was reading the latest messages.
      // When they are reading older messages, keep their place; the
      // scroll listener offers the jump button instead.
      if (!_scroll.hasClients) {
        if (appended) _scrollToBottom();
      } else if (wasAtBottom) {
        _scrollToBottom();
      }
    }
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
              style: const TextStyle(
                fontSize: 14,
                color: NoticordColors.danger,
              ),
            ),
          ),
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(
                child: messages.isEmpty
                    ? const Center(
                        child: Padding(
                          padding: EdgeInsets.all(24),
                          child: Text(
                            'メッセージはまだありません',
                            style: TextStyle(
                              fontSize: 16,
                              color: NoticordColors.muted,
                            ),
                          ),
                        ),
                      )
                    : ListView.builder(
                        controller: _scroll,
                        padding: const EdgeInsets.symmetric(
                          horizontal: 8,
                          vertical: 12,
                        ),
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
              if (_showJump && messages.isNotEmpty)
                Positioned(
                  right: 12,
                  bottom: 12,
                  child: ElevatedButton.icon(
                    onPressed: _jumpToLatest,
                    icon: const Icon(Icons.arrow_downward, size: 18),
                    label: const Text('最新メッセージへ'),
                    style: ElevatedButton.styleFrom(
                      backgroundColor: NoticordColors.accent,
                      foregroundColor: Colors.white,
                      elevation: 4,
                      padding: const EdgeInsets.symmetric(
                        horizontal: 14,
                        vertical: 10,
                      ),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(24),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
