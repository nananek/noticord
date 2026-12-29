import 'dart:async';
import 'dart:convert';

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

/// Channel and optional message a notification tap should open.
class NotificationTarget {
  const NotificationTarget({required this.channelId, this.messageId});

  final String channelId;
  final String? messageId;

  @override
  bool operator ==(Object other) =>
      other is NotificationTarget &&
      other.channelId == channelId &&
      other.messageId == messageId;

  @override
  int get hashCode => Object.hash(channelId, messageId);
}

/// Encodes a notification payload. A channel without a message keeps the
/// legacy plain channel-id form so older app versions still handle it.
String encodeNotificationPayload(String channelId, {String? messageId}) {
  final id = messageId?.trim() ?? '';
  if (id.isEmpty) return channelId;
  return 'c=${Uri.encodeQueryComponent(channelId)}&m=${Uri.encodeQueryComponent(id)}';
}

/// Parses both the current `c=...&m=...` payload and legacy plain channel-id
/// payloads. JSON and URL-shaped values are accepted as well.
NotificationTarget? parseNotificationPayload(String payload) {
  final raw = payload.trim();
  if (raw.isEmpty) return null;

  if (raw.startsWith('{')) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        String pick(List<String> keys) {
          for (final key in keys) {
            final value = decoded[key];
            if (value != null && value.toString().trim().isNotEmpty) {
              return value.toString().trim();
            }
          }
          return '';
        }

        final channel = pick(['channel_id', 'channelId', 'channel', 'c']);
        if (channel.isEmpty) return null;
        final message = pick(['message_id', 'messageId', 'message', 'm']);
        return NotificationTarget(
          channelId: channel,
          messageId: message.isEmpty ? null : message,
        );
      }
    } catch (_) {
      // Fall through to the plain payload parsing below.
    }
  }

  if (raw.contains('?') || raw.startsWith('c=')) {
    final uri = raw.contains('?')
        ? Uri.tryParse(raw)
        : Uri.tryParse('?$raw');
    final params = uri?.queryParameters;
    if (params != null) {
      var channel = (params['c'] ?? params['channel_id'] ?? '').trim();
      if (channel.isEmpty && raw.contains('?')) {
        channel = raw.split('?').first.replaceAll(RegExp(r'^/+'), '').trim();
      }
      final message = (params['m'] ?? params['message_id'] ?? '').trim();
      if (channel.isNotEmpty) {
        return NotificationTarget(
          channelId: channel,
          messageId: message.isEmpty ? null : message,
        );
      }
    }
  }

  if (raw.contains('://')) return null;
  for (final separator in ['\n', '|', ':', '#']) {
    final index = raw.indexOf(separator);
    if (index > 0 && index < raw.length - 1) {
      final channel = raw.substring(0, index).trim();
      final message = raw.substring(index + 1).trim();
      if (channel.isNotEmpty && message.isNotEmpty) {
        return NotificationTarget(channelId: channel, messageId: message);
      }
    }
  }

  return NotificationTarget(channelId: raw);
}

String formatNoticordNotificationTitle({
  required String channelName,
  required String username,
}) {
  final channel = channelName.trim();
  final user = username.trim().isEmpty ? 'noticord' : username.trim();
  if (channel.isEmpty) return user;
  return '#$channel · $user';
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
  String? messageId,
}) async {
  try {
    await plugin.show(
      id: notificationIdForChannel(channelId),
      title: title,
      body: body,
      notificationDetails: noticordNotificationDetails(sound: sound),
      payload: encodeNotificationPayload(channelId, messageId: messageId),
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
    String? messageId,
  });

  /// Dismisses every notification shown for the channel, e.g. once the
  /// user has opened it.
  Future<void> cancelForChannel(String channelId);

  /// Channel ids from notifications the user tapped while the app was
  /// running.
  Stream<String> get channelTaps;

  /// Channel/message targets from notifications the user tapped while the
  /// app was running. Defaults to mapping legacy channel-only taps.
  Stream<NotificationTarget> get notificationTaps =>
      channelTaps.map((channelId) => NotificationTarget(channelId: channelId));

  /// Returns the channel id of the notification that launched the app,
  /// consuming it. Null when the app was not launched from a notification.
  Future<String?> takeLaunchChannelId();

  /// Returns the channel/message target that launched the app. Consumes the
  /// same pending launch as [takeLaunchChannelId].
  Future<NotificationTarget?> takeLaunchTarget() async {
    final channelId = await takeLaunchChannelId();
    return channelId == null
        ? null
        : NotificationTarget(channelId: channelId);
  }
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
  final StreamController<NotificationTarget> _targetTaps =
      StreamController<NotificationTarget>.broadcast();
  String? _launchPayload;

  @override
  Stream<String> get channelTaps =>
      _targetTaps.stream.map((target) => target.channelId);

  @override
  Stream<NotificationTarget> get notificationTaps => _targetTaps.stream;

  @override
  Future<String?> takeLaunchChannelId() async {
    final target = await takeLaunchTarget();
    return target?.channelId;
  }

  @override
  Future<NotificationTarget?> takeLaunchTarget() async {
    final payload = _launchPayload;
    _launchPayload = null;
    if (payload == null) return null;
    return parseNotificationPayload(payload);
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
            final target = parseNotificationPayload(payload);
            if (target != null) _targetTaps.add(target);
          }
        },
      );
      _initialized = true;
      final launch = await _plugin.getNotificationAppLaunchDetails();
      if (launch?.didNotificationLaunchApp ?? false) {
        final payload = launch?.notificationResponse?.payload;
        if (payload != null && payload.isNotEmpty) {
          _launchPayload = payload;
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

  /// Records a shown notification and reports whether the same message was
  /// already shown moments ago (SSE and FCM deliver the same message twice
  /// while both are connected). Message id is authoritative when available;
  /// otherwise fall back to channel + body.
  bool _isDuplicate(String channelId, String body, {String? messageId}) {
    final now = DateTime.now();
    _recentShows.removeWhere(
      (_, shownAt) => now.difference(shownAt) > const Duration(seconds: 30),
    );
    final id = messageId?.trim() ?? '';
    final key = id.isNotEmpty ? 'message:$id' : '$channelId\n$body';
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
    if (_isDuplicate(channelId, body, messageId: message.id)) return;
    await _show(
      channelId: channelId,
      title: formatNoticordNotificationTitle(
        channelName: channelName,
        username: message.username,
      ),
      body: body,
      messageId: message.id,
    );
  }

  @override
  Future<void> showPush({
    required String channelId,
    required String title,
    required String body,
    String? messageId,
  }) async {
    if (!_enabled) return;
    if (!_initialized) await initialize();
    if (!_initialized) return;
    final normalized = normalizeNotificationBody(body);
    if (_isDuplicate(channelId, normalized, messageId: messageId)) return;
    await _show(
      channelId: channelId,
      title: title,
      body: normalized,
      messageId: messageId,
    );
  }

  Future<void> _show({
    required String channelId,
    required String title,
    required String body,
    String? messageId,
  }) {
    return showNoticordNotification(
      plugin: _plugin,
      channelId: channelId,
      title: title,
      body: body,
      sound: _soundEnabled,
      messageId: messageId,
    );
  }

  @override
  Future<void> cancelForChannel(String channelId) async {
    if (!_initialized) await initialize();
    if (!_initialized) return;
    await cancelNoticordNotification(plugin: _plugin, channelId: channelId);
  }
}
