import 'package:flutter_local_notifications/flutter_local_notifications.dart' hide Message;

import '../models/models.dart';

/// Presents local notifications for new messages received over SSE.
abstract class LocalNotifier {
  Future<void> initialize();
  Future<void> showMessage({
    required String channelId,
    required String channelName,
    required Message message,
  });

  /// Dismisses every notification shown for the channel, e.g. once the
  /// user has opened it.
  Future<void> cancelForChannel(String channelId);
}

class FlutterLocalNotifier implements LocalNotifier {
  FlutterLocalNotifier({FlutterLocalNotificationsPlugin? plugin})
    : _plugin = plugin ?? FlutterLocalNotificationsPlugin();

  final FlutterLocalNotificationsPlugin _plugin;
  bool _initialized = false;
  int _nextId = 1000;
  final Map<String, List<int>> _idsByChannel = {};

  static const _channelId = 'noticord_messages';
  static const _channelName = '新着メッセージ';

  @override
  Future<void> initialize() async {
    if (_initialized) return;
    const settings = InitializationSettings(
      android: AndroidInitializationSettings('@drawable/ic_stat_noticord'),
      linux: LinuxInitializationSettings(defaultActionName: 'Open'),
    );
    try {
      await _plugin.initialize(settings: settings);
      _initialized = true;
      await _plugin
          .resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>()
          ?.requestNotificationsPermission();
    } catch (_) {
      // Notification support is optional; SSE updates still work without it.
    }
  }

  @override
  Future<void> showMessage({
    required String channelId,
    required String channelName,
    required Message message,
  }) async {
    if (!_initialized) await initialize();
    if (!_initialized) return;
    var body = message.notificationBody.trim();
    if (body.isEmpty) body = '(本文なし)';
    if (body.length > 200) body = '${body.substring(0, 200)}…';
    const details = NotificationDetails(
      android: AndroidNotificationDetails(
        _channelId,
        _channelName,
        channelDescription: 'noticord の新着メッセージ通知',
        importance: Importance.high,
        priority: Priority.high,
      ),
      linux: LinuxNotificationDetails(),
    );
    final id = _nextId++;
    _idsByChannel.putIfAbsent(channelId, () => []).add(id);
    try {
      await _plugin.show(
        id: id,
        title: '#$channelName',
        body: body,
        notificationDetails: details,
      );
    } catch (_) {
      // Ignore platform notification failures.
    }
  }

  @override
  Future<void> cancelForChannel(String channelId) async {
    final ids = _idsByChannel.remove(channelId);
    if (ids == null || ids.isEmpty) return;
    for (final id in ids) {
      try {
        await _plugin.cancel(id: id);
      } catch (_) {
        // Ignore platform notification failures.
      }
    }
  }
}
