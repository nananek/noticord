import 'dart:async';

import 'package:flutter/foundation.dart';

import '../api/api_client.dart';
import '../models/models.dart';
import '../notifications/notification_service.dart';
import '../realtime/sse.dart';

/// Holds channel/message state, applies realtime SSE events and triggers local
/// notifications for new messages.
class ChatController extends ChangeNotifier {
  ChatController({
    required this.api,
    this.notifications,
    this.eventStreamFactory,
    this.onUnauthorized,
  });

  final ApiClient api;
  final LocalNotifier? notifications;

  /// Creates a fresh realtime stream for each (re)subscription.
  /// Cancelling a subscription closes the underlying SSE connection, so
  /// suspending and resuming goes through this factory every time.
  final Stream<RealtimeEvent> Function()? eventStreamFactory;
  final FutureOr<void> Function()? onUnauthorized;

  /// Set by the UI layer to present a modal delivered over SSE.
  FutureOr<void> Function(ModalRequest request)? onModal;

  List<Channel> channels = const [];
  List<ChannelGroup> groups = const [];
  Channel? selected;
  List<Message> messages = const [];
  String? selectedMessageId;
  bool loadingChannels = false;
  bool loadingMessages = false;
  String? loadError;
  String? loadMessageError;
  int _detailOpenRevision = 0;

  /// Incremented when a notification tap should open the detail page on a
  /// narrow screen. The timeline watches this and pushes MessageDetailPage.
  int get detailOpenRevision => _detailOpenRevision;

  StreamSubscription<RealtimeEvent>? _eventSub;
  StreamSubscription<NotificationTarget>? _tapSub;
  bool _disposed = false;
  bool _stopped = false;
  bool _started = false;
  bool _suspended = false;

  List<ChannelGroup> get sortedGroups {
    final list = [...groups];
    list.sort((a, b) {
      final byPosition = a.position.compareTo(b.position);
      return byPosition != 0 ? byPosition : a.createdAt.compareTo(b.createdAt);
    });
    return list;
  }

  List<Channel> get ungroupedChannels =>
      channels.where((c) => c.groupId.isEmpty).toList(growable: false);

  List<Channel> channelsInGroup(String groupId) =>
      channels.where((c) => c.groupId == groupId).toList(growable: false);

  int unreadFor(Channel channel) => channel.unreadCount;

  int awaitingFor(Channel channel) => channel.awaitingCount;

  int pendingFor(Channel channel) =>
      channel.unreadCount + channel.awaitingCount;

  int groupUnread(ChannelGroup group) {
    var total = 0;
    for (final channel in channels) {
      if (channel.groupId == group.id && channel.badge) {
        total += pendingFor(channel);
      }
    }
    return total;
  }

  Message? get selectedMessage {
    final id = selectedMessageId;
    if (id == null) return null;
    for (final message in messages) {
      if (message.id == id) return message;
    }
    return null;
  }

  int get selectedMessageIndex {
    final id = selectedMessageId;
    if (id == null) return -1;
    for (var i = 0; i < messages.length; i++) {
      if (messages[i].id == id) return i;
    }
    return -1;
  }

  bool get hasPreviousMessage => selectedMessageIndex > 0;

  bool get hasNextMessage {
    final index = selectedMessageIndex;
    return index >= 0 && index < messages.length - 1;
  }

  /// Loads channels/groups, opens the first channel and starts SSE updates.
  /// When the app was launched by tapping a notification, that
  /// notification's channel (and message, when present) is opened instead of
  /// the first channel.
  Future<void> start() async {
    await refreshChannels();
    if (_stopped) return;
    _subscribeTaps();
    final launchTarget = await _takeLaunchTarget();
    if (launchTarget != null) {
      final target = _channelById(launchTarget.channelId);
      if (target != null) {
        await _openNotificationTarget(launchTarget);
        _started = true;
        _suspended = false;
        _subscribeEvents();
        return;
      }
    }
    final current = selected;
    if (current != null) {
      unawaited(_cancelNotifications(current.id));
      unawaited(_dismissChannelNotifications(current.id));
      await _loadMessages(current);
    }
    _started = true;
    _suspended = false;
    _subscribeEvents();
  }

  /// Opens the channel with [channelId] when it exists. When [messageId] is
  /// given, loads the channel and selects that message (or falls back to just
  /// opening the channel when the message is no longer in the list).
  Future<void> openChannel(String channelId, {String? messageId}) async {
    await _openNotificationTarget(
      NotificationTarget(channelId: channelId, messageId: messageId),
    );
  }

  Future<NotificationTarget?> _takeLaunchTarget() async {
    final notifier = notifications;
    if (notifier == null) return null;
    final target = await notifier.takeLaunchTarget();
    if (target != null) return target;
    final legacyId = await notifier.takeLaunchChannelId();
    return legacyId == null
        ? null
        : NotificationTarget(channelId: legacyId);
  }

  Future<void> _openNotificationTarget(NotificationTarget target) async {
    final channel = _channelById(target.channelId);
    if (channel == null) return;
    if (selected?.id == channel.id) {
      unawaited(_cancelNotifications(channel.id));
      unawaited(_dismissChannelNotifications(channel.id));
      selected = _channelById(channel.id) ?? channel;
      _notify();
      await _loadMessages(selected!);
    } else {
      await selectChannel(channel);
    }
    if (_disposed || selected?.id != channel.id) return;
    final messageId = target.messageId;
    if (messageId == null || messageId.isEmpty) {
      if (selectedMessageId != null) {
        selectedMessageId = null;
        _notify();
      }
      return;
    }
    final message = _messageById(messageId);
    if (message == null) {
      if (selectedMessageId != null) {
        selectedMessageId = null;
        _notify();
      }
      return;
    }
    await selectMessage(message);
    if (_disposed || selected?.id != channel.id) return;
    if (selectedMessageId != message.id) return;
    _detailOpenRevision++;
    _notify();
  }

  /// Disconnects the realtime stream while the app is in the background.
  /// Background delivery is left to FCM; any gap is refilled by
  /// [resumeEvents] when the app returns to the foreground.
  void suspendEvents() {
    _suspended = true;
    _eventSub?.cancel();
    _eventSub = null;
  }

  /// Reconnects the realtime stream after a background stay and reloads
  /// channels and the selected channel's messages to fill any gaps.
  Future<void> resumeEvents() async {
    if (_disposed || _stopped || !_started || _eventSub != null) return;
    _suspended = false;
    await refreshChannels();
    if (_disposed || _stopped || _suspended) return;
    final current = selected;
    if (current != null) {
      unawaited(_cancelNotifications(current.id));
      unawaited(_dismissChannelNotifications(current.id));
      await _loadMessages(current);
    }
    if (_disposed || _stopped || _suspended) return;
    _subscribeEvents();
  }

  void _subscribeTaps() {
    final notifier = notifications;
    if (notifier == null || _tapSub != null) return;
    _tapSub = notifier.notificationTaps.listen((target) {
      if (_disposed || _stopped) return;
      if (target.channelId == 'noticord-test') {
        unawaited(resumeEvents());
        return;
      }
      if (_channelById(target.channelId) != null) {
        unawaited(_openNotificationTarget(target));
      }
    });
  }

  Future<void> refreshChannels() async {
    loadingChannels = true;
    loadError = null;
    _notify();
    try {
      final fetchedChannels = await api.fetchChannels();
      final fetchedGroups = await api.fetchGroups();
      if (_disposed) return;
      channels = fetchedChannels;
      groups = fetchedGroups;
      if (selected == null || !channels.any((c) => c.id == selected!.id)) {
        selected = channels.isEmpty ? null : channels.first;
        selectedMessageId = null;
        messages = const [];
      } else {
        selected = _channelById(selected!.id) ?? selected;
        if (selectedMessageId != null &&
            !messages.any((m) => m.id == selectedMessageId)) {
          selectedMessageId = null;
        }
      }
    } on UnauthorizedException {
      loadingChannels = false;
      _stopped = true;
      _notify();
      await _notifyUnauthorized();
      return;
    } on ApiException {
      loadingChannels = false;
      loadError = 'チャンネル一覧を取得できませんでした';
      _notify();
      return;
    } catch (_) {
      loadingChannels = false;
      loadError = 'チャンネル一覧を取得できませんでした';
      _notify();
      return;
    }
    loadingChannels = false;
    _notify();
  }

  /// Reloads channels and the selected channel's messages after an error.
  Future<void> retry() async {
    await refreshChannels();
    final current = selected;
    if (current != null) await _loadMessages(current);
  }

  Future<void> selectChannel(Channel channel) async {
    unawaited(_cancelNotifications(channel.id));
    unawaited(_dismissChannelNotifications(channel.id));
    final fresh = _channelById(channel.id) ?? channel;
    if (selected?.id == channel.id) {
      selected = fresh;
      _notify();
      return;
    }
    selected = fresh;
    selectedMessageId = null;
    messages = const [];
    loadMessageError = null;
    _notify();
    await _loadMessages(fresh);
  }

  Future<void> _loadMessages(Channel channel) async {
    loadingMessages = true;
    loadMessageError = null;
    _notify();
    try {
      final fetched = await api.fetchMessages(channel.id, limit: 500);
      if (_disposed || selected?.id != channel.id) return;
      final sorted = [...fetched]..sort(_compareMessages);
      messages = sorted;
      if (selectedMessageId != null &&
          !messages.any((m) => m.id == selectedMessageId)) {
        selectedMessageId = null;
      }
    } on UnauthorizedException {
      loadingMessages = false;
      _notify();
      await _notifyUnauthorized();
      return;
    } catch (_) {
      if (selected?.id != channel.id) return;
      loadMessageError = 'メッセージを取得できませんでした';
    }
    if (selected?.id == channel.id) loadingMessages = false;
    _notify();
  }

  static int _messageRank(Message message) {
    if (message.awaiting) return 0;
    if (message.unread) return 1;
    return 2;
  }

  static int _compareIdsDesc(String a, String b) {
    final ai = int.tryParse(a);
    final bi = int.tryParse(b);
    if (ai != null && bi != null) return bi.compareTo(ai);
    return b.compareTo(a);
  }

  static int _compareMessages(Message a, Message b) {
    final byRank = _messageRank(a).compareTo(_messageRank(b));
    if (byRank != 0) return byRank;
    final byCreated = b.createdAt.compareTo(a.createdAt);
    if (byCreated != 0) return byCreated;
    return _compareIdsDesc(a.id, b.id);
  }

  Message? _messageById(String id) {
    for (final message in messages) {
      if (message.id == id) return message;
    }
    return null;
  }

  void _replaceMessage(Message message) {
    final index = messages.indexWhere((m) => m.id == message.id);
    if (index < 0) return;
    final next = [...messages];
    next[index] = message;
    next.sort(_compareMessages);
    messages = next;
  }

  void _updateChannelCounts(
    String channelId, {
    int? unread,
    int? awaiting,
    int unreadDelta = 0,
    int awaitingDelta = 0,
  }) {
    final index = channels.indexWhere((c) => c.id == channelId);
    if (index < 0) return;
    final current = channels[index];
    final nextUnread = unread ?? current.unreadCount + unreadDelta;
    final nextAwaiting = awaiting ?? current.awaitingCount + awaitingDelta;
    final updated = current.copyWith(
      unreadCount: nextUnread < 0 ? 0 : nextUnread,
      awaitingCount: nextAwaiting < 0 ? 0 : nextAwaiting,
    );
    final next = [...channels];
    next[index] = updated;
    channels = next;
    if (selected?.id == channelId) selected = updated;
  }

  /// Selects a message in the mailbox list. Selecting an unread message
  /// immediately marks it read locally and POSTs `/api/messages/{id}/read`.
  Future<void> selectMessage(Object messageOrId) async {
    final id = messageOrId is Message ? messageOrId.id : messageOrId.toString();
    final message = _messageById(id);
    if (message == null) return;
    selectedMessageId = message.id;
    var markRead = false;
    if (message.unread) {
      markRead = true;
      final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      _replaceMessage(message.copyWith(unread: false, readAt: now == 0 ? 1 : now));
      _updateChannelCounts(message.channelId, unreadDelta: -1);
    }
    _notify();
    if (markRead) {
      try {
        await api.markMessageRead(id);
      } catch (_) {
        // Marking read is best-effort; the message stays visible locally.
      }
    }
  }

  /// Marks a message as read from the mailbox menu.
  Future<void> markRead(Object messageOrId) async {
    final id = messageOrId is Message ? messageOrId.id : messageOrId.toString();
    final message = _messageById(id);
    if (message == null) return;
    if (message.unread) {
      final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      _replaceMessage(
        message.copyWith(unread: false, readAt: now == 0 ? 1 : now),
      );
      _updateChannelCounts(message.channelId, unreadDelta: -1);
      _notify();
    }
    try {
      await api.markMessageRead(id);
    } catch (_) {
      // Marking read is best-effort; the message stays read locally.
    }
  }

  /// Marks a message as unread from the mailbox menu.
  Future<void> markUnread(Object messageOrId) async {
    final id = messageOrId is Message ? messageOrId.id : messageOrId.toString();
    final message = _messageById(id);
    if (message == null) return;
    if (!message.unread) {
      _replaceMessage(message.copyWith(unread: true, readAt: 0));
      _updateChannelCounts(message.channelId, unreadDelta: 1);
      _notify();
    }
    try {
      await api.markMessageUnread(id);
    } catch (_) {
      // Marking unread is best-effort; the message stays unread locally.
    }
  }

  /// Deletes a message and updates the current mailbox list locally.
  Future<void> deleteMessage(Object messageOrId) async {
    final id = messageOrId is Message ? messageOrId.id : messageOrId.toString();
    final existing = _messageById(id);
    final channelId = existing?.channelId ?? selected?.id;
    try {
      await api.deleteMessage(id);
    } on UnauthorizedException {
      _stopped = true;
      await _notifyUnauthorized();
      rethrow;
    }
    if (channelId != null) {
      _applyDeletedMessage(channelId, id);
      _notify();
    }
  }

  /// Permanently deletes read, non-awaiting messages in a channel, reloads
  /// the channel if it is open, and returns the deleted count.
  Future<int> archiveRead(Object channelOrId) async {
    final channelId = channelOrId is Channel
        ? channelOrId.id
        : channelOrId is Message
        ? channelOrId.channelId
        : channelOrId.toString();
    int deleted;
    try {
      deleted = await api.archiveReadMessages(channelId);
    } on UnauthorizedException {
      _stopped = true;
      await _notifyUnauthorized();
      rethrow;
    }
    await refreshChannels();
    if (selected?.id == channelId && !_disposed) {
      await _loadMessages(selected!);
    }
    return deleted;
  }

  Future<void> selectPreviousMessage() async {
    final index = selectedMessageIndex;
    if (index <= 0) return;
    await selectMessage(messages[index - 1].id);
  }

  Future<void> selectNextMessage() async {
    final index = selectedMessageIndex;
    if (index < 0 || index >= messages.length - 1) return;
    await selectMessage(messages[index + 1].id);
  }

  void _bumpChannelCounts(String channelId, Message message) {
    if (!message.unread && !message.awaiting) return;
    _updateChannelCounts(
      channelId,
      unreadDelta: message.unread ? 1 : 0,
      awaitingDelta: message.awaiting ? 1 : 0,
    );
  }

  void _applyReadEvent(RealtimeEvent event) {
    final channel = _channelById(event.channelId);
    if (channel == null) return;
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final readAt = now == 0 ? 1 : now;
    if (event.readAll) {
      _updateChannelCounts(event.channelId, unread: 0);
      if (selected?.id == event.channelId) {
        final next = [
          for (final m in messages)
            if (m.unread) m.copyWith(unread: false, readAt: readAt) else m,
        ]..sort(_compareMessages);
        messages = next;
      }
      return;
    }
    final id = event.readId;
    if (id == null || id.isEmpty) return;
    if (event.readUnread) {
      if (selected?.id == event.channelId) {
        final message = _messageById(id);
        if (message != null) {
          if (!message.unread) {
            _replaceMessage(message.copyWith(unread: true, readAt: 0));
            _updateChannelCounts(event.channelId, unreadDelta: 1);
          }
          return;
        }
      }
      _updateChannelCounts(event.channelId, unreadDelta: 1);
      return;
    }
    if (selected?.id == event.channelId) {
      final message = _messageById(id);
      if (message != null) {
        if (message.unread) {
          _replaceMessage(message.copyWith(unread: false, readAt: readAt));
          _updateChannelCounts(event.channelId, unreadDelta: -1);
        }
        return;
      }
    }
    _updateChannelCounts(event.channelId, unreadDelta: -1);
  }

  void _applyDeletedMessage(String channelId, String deletedId) {
    if (selected?.id == channelId) {
      final index = messages.indexWhere((m) => m.id == deletedId);
      if (index >= 0) {
        final old = messages[index];
        final next = [...messages]..removeAt(index);
        messages = next;
        if (old.unread || old.awaiting) {
          _updateChannelCounts(
            channelId,
            unreadDelta: old.unread ? -1 : 0,
            awaitingDelta: old.awaiting ? -1 : 0,
          );
        }
        if (selectedMessageId == deletedId) {
          if (messages.isEmpty) {
            selectedMessageId = null;
          } else {
            final neighbor = messages[index < messages.length
                ? index
                : messages.length - 1];
            selectedMessageId = neighbor.id;
            if (neighbor.unread) {
              unawaited(selectMessage(neighbor.id));
            }
          }
        }
      }
    }
  }

  void _subscribeEvents() {
    final factory = eventStreamFactory;
    if (factory == null) return;
    _eventSub?.cancel();
    _eventSub = factory().listen(
      _handleEvent,
      onError: (Object error) {
        if (error is UnauthorizedException) {
          _stopped = true;
          unawaited(_notifyUnauthorized());
        }
      },
    );
  }

  void _handleEvent(RealtimeEvent event) {
    if (_disposed) return;
    switch (event.type) {
      case RealtimeEventType.message:
        final message = event.message;
        if (message == null) return;
        final channel = _channelById(event.channelId);
        if (selected?.id == event.channelId) {
          if (!messages.any((m) => m.id == message.id)) {
            messages = [...messages, message]..sort(_compareMessages);
            _bumpChannelCounts(event.channelId, message);
          } else {
            _replaceMessage(message);
          }
          unawaited(_cancelNotifications(event.channelId));
          unawaited(_dismissChannelNotifications(event.channelId));
        } else {
          _bumpChannelCounts(event.channelId, message);
          unawaited(_showNotification(channel?.name ?? '', message));
        }
        _notify();
      case RealtimeEventType.read:
        _applyReadEvent(event);
        _notify();
      case RealtimeEventType.update:
        final message = event.message;
        if (message == null) return;
        final channel = _channelById(event.channelId);
        if (selected?.id == event.channelId) {
          final old = _messageById(message.id);
          if (old != null) {
            var unreadDelta = 0;
            var awaitingDelta = 0;
            if (old.awaiting && !message.awaiting) awaitingDelta = -1;
            if (!old.awaiting && message.awaiting) awaitingDelta = 1;
            if (old.unread && !message.unread) unreadDelta = -1;
            if (!old.unread && message.unread) unreadDelta = 1;
            _replaceMessage(message);
            if (unreadDelta != 0 || awaitingDelta != 0) {
              _updateChannelCounts(
                event.channelId,
                unreadDelta: unreadDelta,
                awaitingDelta: awaitingDelta,
              );
            }
          } else if (!message.awaiting && channel != null) {
            _updateChannelCounts(event.channelId, awaitingDelta: -1);
          }
        } else if (!message.awaiting && channel != null) {
          _updateChannelCounts(event.channelId, awaitingDelta: -1);
        }
        _notify();
      case RealtimeEventType.delete:
        if (event.bulkDelete) {
          if (selected?.id == event.channelId) {
            unawaited(_loadMessages(selected!));
          } else {
            unawaited(refreshChannels());
          }
          _notify();
          return;
        }
        final deletedId = event.deletedId;
        if (deletedId == null) return;
        _applyDeletedMessage(event.channelId, deletedId);
        _notify();
      case RealtimeEventType.modal:
        final request = event.modal;
        if (request == null) return;
        final handler = onModal;
        if (handler != null) {
          unawaited(_notifyModal(handler, request));
        }
    }
  }

  Future<void> _notifyUnauthorized() async {
    final handler = onUnauthorized;
    if (handler == null) return;
    try {
      await handler();
    } catch (_) {
      // Session handling errors are already reported by the app controller.
    }
  }

  Channel? _channelById(String id) {
    for (final channel in channels) {
      if (channel.id == id) return channel;
    }
    return null;
  }

  Future<void> _showNotification(String channelName, Message message) async {
    final notifier = notifications;
    if (notifier == null) return;
    try {
      await notifier.showMessage(
        channelId: message.channelId,
        channelName: channelName,
        message: message,
      );
    } catch (_) {
      // Notifications are best-effort.
    }
  }

  Future<void> _cancelNotifications(String channelId) async {
    final notifier = notifications;
    if (notifier == null) return;
    try {
      await notifier.cancelForChannel(channelId);
    } catch (_) {
      // Notifications are best-effort.
    }
  }

  Future<void> _dismissChannelNotifications(String channelId) async {
    try {
      await api.dismissChannelNotifications(channelId);
    } catch (_) {
      // Dismissing notifications is best-effort.
    }
  }

  /// Sends a component interaction (button or string select). Returns an
  /// error message for the UI, or null on success.
  Future<String?> interact(
    String messageId,
    String customId, [
    List<String>? values,
  ]) async {
    try {
      await api.interact(messageId, customId, values);
      return null;
    } on UnauthorizedException {
      _stopped = true;
      await _notifyUnauthorized();
      return 'ログインが必要です';
    } on InteractionException catch (error) {
      if (error.code == 'bot_not_connected') return 'ボットが接続していません';
      return '操作を送信できませんでした';
    } catch (_) {
      return '操作を送信できませんでした';
    }
  }

  Future<void> _notifyModal(
    FutureOr<void> Function(ModalRequest request) handler,
    ModalRequest request,
  ) async {
    try {
      await handler(request);
    } catch (_) {
      // Presenting the modal is best-effort; the form stays submittable
      // until the interaction expires.
    }
  }

  /// Submits a modal's values. Returns an error message for the UI, or null
  /// on success.
  Future<String?> submitModal(
    String interactionId,
    Map<String, String> values,
  ) async {
    try {
      await api.submitModal(interactionId, values);
      return null;
    } on UnauthorizedException {
      _stopped = true;
      await _notifyUnauthorized();
      return 'ログインが必要です';
    } on InteractionException catch (error) {
      switch (error.code) {
        case 'bot_not_connected':
          return 'ボットが接続していません';
        case 'missing_required':
          return '必須項目を入力してください';
        case 'value_too_long':
          return '入力が長すぎます';
        case 'value_too_short':
          return '入力が短すぎます';
        case 'interaction_expired':
          return 'このフォームは期限切れです';
        case 'interaction_not_modal':
          return 'このフォームは送信済みです';
        default:
          return '送信できませんでした';
      }
    } catch (_) {
      return '送信できませんでした';
    }
  }

  Future<void> toggleGroup(ChannelGroup group) async {
    final next = !group.collapsed;
    groups = [
      for (final g in groups) g.id == group.id ? g.copyWith(collapsed: next) : g,
    ];
    _notify();
    try {
      await api.setGroupCollapsed(group.id, next);
    } on UnauthorizedException {
      _stopped = true;
      await _notifyUnauthorized();
    } catch (_) {
      loadError = 'グループの状態を保存できませんでした';
      _notify();
    }
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _tapSub?.cancel();
    _disposed = true;
    _eventSub?.cancel();
    _eventSub = null;
    super.dispose();
  }
}
