import 'dart:async';

import 'package:flutter_local_notifications/flutter_local_notifications.dart'
    hide Message;

import '../models/models.dart';

/// Android notification channel shared by foreground/background local
/// notifications and the manifest default channel id.
const noticordAndroidChannelId = 'noticord_messages';
const noticordAndroidChannelName = '新着メッセージ';
const noticordAndroidSilentChannelId = 'noticord_messages_silent';
const noticordAndroidSilentChannelName = '新着メッセージ (消音)';

/// Freedesktop sound naming spec event used for the Linux notification sound.
const noticordLinuxSoundName = 'message-new-instant';

const noticordInitializationSettings = InitializationSettings(
  android: AndroidInitializationSettings('@drawable/ic_stat_noticord'),
  linux: LinuxInitializationSettings(defaultActionName: 'Open'),
);

/// Stable notification id per channel so a new message replaces the previous
/// notification and one cancel call works from the background isolate too.
int notificationIdForChannel(String channelId) {
  var hash = 0x811c9dc5;
  for (final unit in channelId.codeUnits) {
    hash ^= unit;
    hash = (hash * 0x01000193) & 0xffffffff;
  }
  return hash & 0x7fffffff;
}

String normalizeNotificationBody(String raw) {
  var body = raw.trim();
  if (body.isEmpty) body = '(本文なし)';
  if (body.length > 200) body = '${body.substring(0, 200)}…';
  return body;
}

String noticordAndroidChannelIdForSound(bool sound) =>
    sound ? noticordAndroidChannelId : noticordAndroidSilentChannelId;

NotificationDetails noticordNotificationDetails({required bool sound}) {
  // Android 8+ fixes sound on the notification channel, so use separate
  // channels instead of only toggling playSound on one channel.
  return NotificationDetails(
    android: AndroidNotificationDetails(
      noticordAndroidChannelIdForSound(sound),
      sound ? noticordAndroidChannelName : noticordAndroidSilentChannelName,
      channelDescription: 'noticord の新着メッセージ通知',
      importance: Importance.high,
      priority: Priority.high,
      playSound: sound,
    ),
    // Linux notifications have no per-app sound channel; pass a freedesktop
    // sound-name hint so the notification server can play it, and suppress
    // any server-side default sound when the user turned sound off.
    linux: LinuxNotificationDetails(
      sound: sound ? ThemeLinuxSound(noticordLinuxSoundName) : null,
      suppressSound: !sound,
    ),
  );
}

/// Shows a channel notification using the stable channel id. Shared by the
/// foreground notifier and the FCM background isolate.
Future<void> showNoticordNotification({
  required FlutterLocalNotificationsPlugin plugin,
  required String channelId,
  required String title,
  required String body,
  required bool sound,
}) async {
  try {
    await plugin.show(
      id: notificationIdForChannel(channelId),
      title: title,
      body: body,
      notificationDetails: noticordNotificationDetails(sound: sound),
      payload: channelId,
    );
  } catch (_) {
    // Ignore platform notification failures.
  }
}

/// Cancels the stable notification for a channel in any isolate.
Future<void> cancelNoticordNotification({
  required FlutterLocalNotificationsPlugin plugin,
  required String channelId,
}) async {
  try {
    await plugin.cancel(id: notificationIdForChannel(channelId));
  } catch (_) {
    // Ignore platform notification failures.
  }
}

/// Presents local notifications for new messages received over SSE/FCM.
abstract class LocalNotifier {
  Future<void> initialize();
  Future<void> showMessage({
    required String channelId,
    required String channelName,
    required Message message,
  });

  /// Shows a notification that arrived over FCM (title/body are
  /// already composed by the server). Implementations deduplicate
  /// against [showMessage] so a message delivered over both SSE and
  /// FCM is only presented once.
  Future<void> showPush({
    required String channelId,
    required String title,
    required String body,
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
  FlutterLocalNotifier({
    FlutterLocalNotificationsPlugin? plugin,
    this.isEnabled,
    this.isSoundEnabled,
  }) : _plugin = plugin ?? FlutterLocalNotificationsPlugin();

  final FlutterLocalNotificationsPlugin _plugin;

  /// Reports the user's notification on/off choice. Both display paths
  /// (SSE foreground notifications and FCM pushes) go through this class,
  /// so gating here stops every local notification with one switch.
  /// Null means notifications are always on.
  final bool Function()? isEnabled;

  /// Reports the user's notification-sound choice. Null means sound is on.
  final bool Function()? isSoundEnabled;

  bool get _enabled => isEnabled?.call() ?? true;
  bool get _soundEnabled => isSoundEnabled?.call() ?? true;
  bool _initialized = false;
  final Map<String, DateTime> _recentShows = {};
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

  @override
  Future<void> initialize() async {
    if (_initialized) return;
    try {
      await _plugin.initialize(
        settings: noticordInitializationSettings,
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
          .resolvePlatformSpecificImplementation<
            AndroidFlutterLocalNotificationsPlugin
          >()
          ?.requestNotificationsPermission();
    } catch (_) {
      // Notification support is optional; SSE updates still work without it.
    }
  }

  /// Records a shown notification and reports whether the same
  /// channel/body was already shown moments ago (SSE and FCM deliver
  /// the same message twice while both are connected).
  bool _isDuplicate(String channelId, String body) {
    final now = DateTime.now();
    _recentShows.removeWhere(
      (_, shownAt) => now.difference(shownAt) > const Duration(seconds: 30),
    );
    final key = '$channelId\n$body';
    if (_recentShows.containsKey(key)) return true;
    _recentShows[key] = now;
    return false;
  }

  @override
  Future<void> showMessage({
    required String channelId,
    required String channelName,
    required Message message,
  }) async {
    if (!_enabled) return;
    if (!_initialized) await initialize();
    if (!_initialized) return;
    final body = normalizeNotificationBody(message.notificationBody);
    if (_isDuplicate(channelId, body)) return;
    await _show(channelId: channelId, title: '#$channelName', body: body);
  }

  @override
  Future<void> showPush({
    required String channelId,
    required String title,
    required String body,
  }) async {
    if (!_enabled) return;
    if (!_initialized) await initialize();
    if (!_initialized) return;
    final normalized = normalizeNotificationBody(body);
    if (_isDuplicate(channelId, normalized)) return;
    await _show(channelId: channelId, title: title, body: normalized);
  }

  Future<void> _show({
    required String channelId,
    required String title,
    required String body,
  }) {
    return showNoticordNotification(
      plugin: _plugin,
      channelId: channelId,
      title: title,
      body: body,
      sound: _soundEnabled,
    );
  }

  @override
  Future<void> cancelForChannel(String channelId) async {
    if (!_initialized) await initialize();
    if (!_initialized) return;
    await cancelNoticordNotification(plugin: _plugin, channelId: channelId);
  }
}
