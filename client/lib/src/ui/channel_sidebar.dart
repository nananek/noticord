import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../chat/chat_controller.dart';
import '../models/models.dart';
import '../theme.dart';

class ChannelSidebar extends StatelessWidget {
  const ChannelSidebar({
    super.key,
    required this.chat,
    required this.baseUrl,
    required this.onLogout,
    this.onOpenSettings,
    this.onChannelSelected,
  });

  final ChatController chat;
  final String baseUrl;
  final VoidCallback onLogout;
  final VoidCallback? onOpenSettings;
  final VoidCallback? onChannelSelected;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
          child: Row(
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: Image.asset(
                  'assets/icon.png',
                  width: 32,
                  height: 32,
                ),
              ),
              const SizedBox(width: 8),
              const Text(
                'noticord',
                style: TextStyle(
                  fontSize: 20,
                  fontWeight: FontWeight.w700,
                  color: NoticordColors.fg,
                ),
              ),
            ],
          ),
        ),
        const Divider(height: 1, color: NoticordColors.line),
        Expanded(child: _buildList(context)),
        const Divider(height: 1, color: NoticordColors.line),
        Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                baseUrl,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 14, color: NoticordColors.muted),
              ),
              const SizedBox(height: 4),
              Row(
                children: [
                  if (onOpenSettings != null)
                    IconButton(
                      onPressed: onOpenSettings,
                      tooltip: '設定',
                      visualDensity: VisualDensity.compact,
                      icon: const Icon(
                        Icons.settings,
                        size: 18,
                        color: NoticordColors.muted,
                      ),
                    ),
                  IconButton(
                    onPressed: onLogout,
                    tooltip: 'ログアウト',
                    visualDensity: VisualDensity.compact,
                    icon: const Icon(
                      Icons.logout,
                      size: 18,
                      color: NoticordColors.muted,
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildList(BuildContext context) {
    if (chat.channels.isEmpty && chat.loadingChannels) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: CircularProgressIndicator(color: NoticordColors.accent),
        ),
      );
    }
    final children = <Widget>[];
    if (chat.loadError != null) {
      children.add(
        Padding(
          padding: const EdgeInsets.all(8),
          child: Column(
            children: [
              Text(
                chat.loadError!,
                style: const TextStyle(fontSize: 14, color: NoticordColors.danger),
              ),
              const SizedBox(height: 8),
              OutlinedButton(onPressed: chat.retry, child: const Text('再読み込み')),
            ],
          ),
        ),
      );
    }
    for (final channel in chat.ungroupedChannels) {
      children.add(_channelTile(context, channel));
    }
    for (final group in chat.sortedGroups) {
      children.add(_groupHeader(group));
      if (!group.collapsed) {
        for (final channel in chat.channelsInGroup(group.id)) {
          children.add(_channelTile(context, channel, inGroup: true));
        }
      }
    }
    if (children.isEmpty && !chat.loadingChannels && chat.loadError == null) {
      children.add(
        const Padding(
          padding: EdgeInsets.all(16),
          child: Text(
            'チャンネルがありません',
            style: TextStyle(fontSize: 14, color: NoticordColors.muted),
          ),
        ),
      );
    }
    return ListView(padding: const EdgeInsets.all(8), children: children);
  }

  Widget _badge(int count, {int awaitingCount = 0}) {
    return Semantics(
      label: awaitingCount > 0
          ? '未読 ${count - awaitingCount} 件・未対応 $awaitingCount 件'
          : '未読 $count 件',
      excludeSemantics: true,
      child: Container(
        margin: const EdgeInsets.only(left: 6),
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
        constraints: const BoxConstraints(minWidth: 24),
        decoration: BoxDecoration(
          color: awaitingCount > 0
              ? NoticordColors.danger
              : NoticordColors.accent,
          borderRadius: BorderRadius.circular(999),
        ),
        child: Text(
          count > 99 ? '99+' : '$count',
          textAlign: TextAlign.center,
          style: const TextStyle(
            color: Colors.white,
            fontSize: 14,
            fontWeight: FontWeight.w600,
            height: 1.3,
          ),
        ),
      ),
    );
  }

  Future<void> _showChannelMenu(
    BuildContext context,
    Channel channel,
  ) async {
    final action = await showModalBottomSheet<String>(
      context: context,
      builder: (sheetContext) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: const Text('既読を一括削除'),
              onTap: () => Navigator.pop(sheetContext, 'archive'),
            ),
          ],
        ),
      ),
    );
    if (action != 'archive' || !context.mounted) return;
    final ok = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('既読を一括削除'),
        content: Text(
          '#${channel.name} の既読メッセージを完全に削除しますか？\n'
          '既読で未対応でないメッセージが対象です。この操作は取り消せません。',
        ),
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
      final deleted = await chat.archiveRead(channel.id);
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('既読メッセージを $deleted 件削除しました')),
        );
      }
    } catch (_) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('既読メッセージを削除できませんでした')),
        );
      }
    }
  }

  Widget _channelTile(BuildContext context, Channel channel, {bool inGroup = false}) {
    final active = chat.selected?.id == channel.id;
    final unread = chat.unreadFor(channel);
    final awaiting = chat.awaitingFor(channel);
    final total = unread + awaiting;
    final showBadge = channel.badge && total > 0;
    return Padding(
      padding: EdgeInsets.only(left: inGroup ? 8 : 0, bottom: 2),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          key: ValueKey('channel-tile-${channel.id}'),
          borderRadius: BorderRadius.circular(8),
          onTap: () {
            chat.selectChannel(channel);
            onChannelSelected?.call();
          },
          onLongPress: () => unawaited(_showChannelMenu(context, channel)),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
            decoration: BoxDecoration(
              color: active ? NoticordColors.accentSoft : Colors.transparent,
              borderRadius: BorderRadius.circular(8),
            ),
            child: Row(
              children: [
                const Text(
                  '#',
                  style: TextStyle(
                    color: NoticordColors.muted,
                    fontSize: 16,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    channel.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 16,
                      color: active ? NoticordColors.fg : NoticordColors.muted,
                      fontWeight: active ? FontWeight.w600 : FontWeight.w400,
                    ),
                  ),
                ),
                if (!channel.notify)
                  const Padding(
                    padding: EdgeInsets.only(left: 6),
                    child: Tooltip(
                      message: 'ミュート',
                      child: Icon(
                        Icons.volume_off,
                        size: 16,
                        color: NoticordColors.muted,
                      ),
                    ),
                  ),
                if (showBadge) _badge(total, awaitingCount: awaiting),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _groupHeader(ChannelGroup group) {
    final collapsedUnread = group.collapsed ? chat.groupUnread(group) : 0;
    return Padding(
      padding: const EdgeInsets.only(top: 12, bottom: 2),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(8),
          onTap: () => chat.toggleGroup(group),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
            child: Row(
              children: [
                Icon(
                  group.collapsed ? Icons.chevron_right : Icons.expand_more,
                  size: 18,
                  color: NoticordColors.muted,
                ),
                const SizedBox(width: 4),
                Expanded(
                  child: Text(
                    group.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w700,
                      color: NoticordColors.muted,
                    ),
                  ),
                ),
                if (collapsedUnread > 0) _badge(collapsedUnread),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
