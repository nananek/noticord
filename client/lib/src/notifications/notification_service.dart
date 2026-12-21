import 'dart:async';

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

  /// Channel ids from notifications the user tapped while the app was
  /// running.
  Stream<String> get channelTaps;

  /// Returns the channel id of the notification that launched the app,
  /// consuming it. Null when the app was not launched from a notification.
  Future<String?> takeLaunchChannelId();
}

class FlutterLocalNotifier implements LocalNotifier {
  FlutterLocalNotifier({FlutterLocalNotificationsPlugin? plugin})
    : _plugin = plugin ?? FlutterLocalNotificationsPlugin();

  final FlutterLocalNotificationsPlugin _plugin;
  bool _initialized = false;
  int _nextId = 1000;
  final Map<String, List<int>> _idsByChannel = {};
  final StreamController<String> _taps = StreamController<String>.broadcast();
  String? _launchChannelId;

  @override
  Stream<String> get channelTaps => _taps.stream;

  @override
  Future<String?> takeLaunchChannelId() async {
    final id = _launchChannelId;
    _launchChannelId = null;
    return id;
  }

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
      await _plugin.initialize(
        settings: settings,
        onDidReceiveNotificationResponse: (response) {
          final payload = response.payload;
          if (payload != null && payload.isNotEmpty) {
            _taps.add(payload);
          }
        },
      );
      _initialized = true;
      final launch = await _plugin.getNotificationAppLaunchDetails();
      if (launch?.didNotificationLaunchApp ?? false) {
        final payload = launch?.notificationResponse?.payload;
        if (payload != null && payload.isNotEmpty) {
          _launchChannelId = payload;
        }
      }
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
        payload: channelId,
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
