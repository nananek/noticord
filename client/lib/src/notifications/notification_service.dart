import 'package:flutter_local_notifications/flutter_local_notifications.dart' hide Message;

import '../models/models.dart';

/// Presents local notifications for new messages received over SSE.
abstract class LocalNotifier {
  Future<void> initialize();
  Future<void> showMessage({required String channelName, required Message message});
}

class FlutterLocalNotifier implements LocalNotifier {
  FlutterLocalNotifier({FlutterLocalNotificationsPlugin? plugin})
    : _plugin = plugin ?? FlutterLocalNotificationsPlugin();

  final FlutterLocalNotificationsPlugin _plugin;
  bool _initialized = false;
  int _nextId = 1000;

  static const _channelId = 'noticord_messages';
  static const _channelName = '新着メッセージ';

  @override
  Future<void> initialize() async {
    if (_initialized) return;
    const settings = InitializationSettings(
      android: AndroidInitializationSettings('@mipmap/ic_launcher'),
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
  Future<void> showMessage({required String channelName, required Message message}) async {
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
    try {
      await _plugin.show(
        id: _nextId++,
        title: '#$channelName',
        body: body,
        notificationDetails: details,
      );
    } catch (_) {
      // Ignore platform notification failures.
    }
  }
}
