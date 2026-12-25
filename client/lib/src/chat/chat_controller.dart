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
  final Map<String, int> unread = {};
  bool loadingChannels = false;
  bool loadingMessages = false;
  String? loadError;
  String? loadMessageError;

  StreamSubscription<RealtimeEvent>? _eventSub;
  StreamSubscription<String>? _tapSub;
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

  int unreadFor(Channel channel) => unread[channel.id] ?? 0;

  int groupUnread(ChannelGroup group) {
    var total = 0;
    for (final channel in channels) {
      if (channel.groupId == group.id && channel.badge) {
        total += unread[channel.id] ?? 0;
      }
    }
    return total;
  }

  /// Loads channels/groups, opens the first channel and starts SSE updates.
  /// When the app was launched by tapping a notification, that
  /// notification's channel is opened instead of the first channel.
  Future<void> start() async {
    await refreshChannels();
    if (_stopped) return;
    _subscribeTaps();
    final launchId = await notifications?.takeLaunchChannelId();
    if (launchId != null) {
      final target = _channelById(launchId);
      if (target != null && target.id != selected?.id) {
        await selectChannel(target);
        _started = true;
        _suspended = false;
        _subscribeEvents();
        return;
      }
    }
    final current = selected;
    if (current != null) {
      unawaited(_cancelNotifications(current.id));
      unawaited(_markChannelRead(current.id));
      await _loadMessages(current);
    }
    _started = true;
    _suspended = false;
    _subscribeEvents();
  }

  /// Opens the channel with [channelId] when it exists. Used for
  /// notification routes that bypass the SSE notifier (FCM taps).
  Future<void> openChannel(String channelId) async {
    final target = _channelById(channelId);
    if (target != null && target.id != selected?.id) {
      await selectChannel(target);
    }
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
      unawaited(_markChannelRead(current.id));
      await _loadMessages(current);
    }
    if (_disposed || _stopped || _suspended) return;
    _subscribeEvents();
  }

  void _subscribeTaps() {
    final notifier = notifications;
    if (notifier == null || _tapSub != null) return;
    _tapSub = notifier.channelTaps.listen((channelId) {
      if (_disposed || _stopped) return;
      if (channelId == 'noticord-test') {
        unawaited(resumeEvents());
        return;
      }
      final target = _channelById(channelId);
      if (target != null) unawaited(selectChannel(target));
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
        messages = const [];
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
    unawaited(_markChannelRead(channel.id));
    if (selected?.id == channel.id) {
      unread[channel.id] = 0;
      _notify();
      return;
    }
    selected = channel;
    unread[channel.id] = 0;
    messages = const [];
    loadMessageError = null;
    _notify();
    await _loadMessages(channel);
  }

  Future<void> _loadMessages(Channel channel) async {
    loadingMessages = true;
    loadMessageError = null;
    _notify();
    try {
      final fetched = await api.fetchMessages(channel.id);
      if (_disposed || selected?.id != channel.id) return;
      messages = fetched.reversed.toList(growable: false);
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
            messages = [...messages, message];
          }
          // 開いているチャンネルに届いたメッセージは既読として扱い、
          // 表示中の通知も閉じる(サーバー側の通知管理にも伝える)。
          unawaited(_cancelNotifications(event.channelId));
          unawaited(_markChannelRead(event.channelId));
        } else {
          if (channel != null) {
            unread[event.channelId] = (unread[event.channelId] ?? 0) + 1;
          }
          unawaited(_showNotification(channel?.name ?? event.channelId, message));
        }
        _notify();
      case RealtimeEventType.update:
        final message = event.message;
        if (message == null) return;
        if (selected?.id == event.channelId) {
          final index = messages.indexWhere((m) => m.id == message.id);
          if (index >= 0) {
            final next = [...messages];
            next[index] = message;
            messages = next;
          }
        }
        _notify();
      case RealtimeEventType.delete:
        if (selected?.id != event.channelId) return;
        final deletedId = event.deletedId;
        if (deletedId == null) return;
        messages = messages.where((m) => m.id != deletedId).toList(growable: false);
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

  Future<void> _markChannelRead(String channelId) async {
    try {
      await api.markChannelRead(channelId);
    } catch (_) {
      // Read/dismissal is best-effort; opening the channel still works.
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
      if (error.code == 'bot_not_connected') return 'ボットが接続されていません';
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
          return 'ボットが接続されていません';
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
