import 'dart:async';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';

import '../api/api_client.dart';
import 'notification_service.dart';

/// Extracts the channel id from an FCM data payload. The server sends
/// `url: /?c=<channelId>`, the same shape as Web Push.
String? fcmChannelIdFromData(Map<String, dynamic> data) {
  final url = data['url'];
  if (url is! String || url.isEmpty) return null;
  final channelId = Uri.tryParse(url)?.queryParameters['c'];
  return (channelId == null || channelId.isEmpty) ? null : channelId;
}

/// Bridges Firebase Cloud Messaging to the rest of the app: registers
/// the device token with the server, presents foreground messages
/// through the local notifier (deduplicated against SSE there), and
/// forwards notification taps as channel ids.
///
/// When the build has no `google-services.json`, Firebase cannot be
/// initialized; [start] then leaves [available] false. SSE is only
/// connected while the app is in the foreground, so such builds have
/// no background delivery path.
class FcmService {
  FcmService({required this.notifier});

  final LocalNotifier notifier;

  /// True once Firebase initialized successfully in [start].
  bool available = false;

  ApiClient? _api;
  String? _token;
  StreamSubscription<String>? _tokenSub;
  StreamSubscription<RemoteMessage>? _messageSub;
  StreamSubscription<RemoteMessage>? _openedSub;
  final StreamController<String> _taps =
      StreamController<String>.broadcast();
  String? _launchChannelId;

  /// Channel ids from FCM notifications the user tapped.
  Stream<String> get channelTaps => _taps.stream;

  /// Returns the channel id of the FCM notification that launched the
  /// app, consuming it. Null when the app was not launched from one.
  Future<String?> takeLaunchChannelId() async {
    final id = _launchChannelId;
    _launchChannelId = null;
    return id;
  }

  Future<void> start(ApiClient api) async {
    _api = api;
    try {
      await Firebase.initializeApp();
    } catch (_) {
      // No Firebase configuration in this build (or Firebase is
      // unavailable): FCM stays off, SSE notifications still work.
      return;
    }
    available = true;
    final messaging = FirebaseMessaging.instance;
    try {
      await messaging.requestPermission();
    } catch (_) {
      // Permission denial only disables notifications.
    }
    _messageSub ??= FirebaseMessaging.onMessage.listen(_onForegroundMessage);
    _openedSub ??= FirebaseMessaging.onMessageOpenedApp.listen(_onOpened);
    try {
      final initial = await messaging.getInitialMessage();
      if (initial != null) {
        _launchChannelId = fcmChannelIdFromData(initial.data);
      }
    } catch (_) {
      // Launch-notification handling is best-effort.
    }
    _tokenSub ??= messaging.onTokenRefresh.listen((token) {
      unawaited(_register(token));
    });
    try {
      final token = await messaging.getToken();
      if (token != null) await _register(token);
    } catch (_) {
      // Registration is retried on the next start.
    }
  }

  Future<void> _register(String token) async {
    _token = token;
    final api = _api;
    if (api == null) return;
    try {
      await api.registerFcmToken(token);
    } catch (_) {
      // Registration is best-effort.
    }
  }

  /// Unregisters the current token (logout). Subscriptions stay in
  /// place but become inert while no session is active.
  Future<void> stop() async {
    final api = _api;
    final token = _token;
    _api = null;
    _token = null;
    if (api != null && token != null) {
      try {
        await api.unregisterFcmToken(token);
      } catch (_) {
        // The server also drops registrations with the device token.
      }
    }
  }

  void _onForegroundMessage(RemoteMessage message) {
    if (_api == null) return;
    final channelId = fcmChannelIdFromData(message.data);
    if (channelId == null) return;
    unawaited(
      notifier.showPush(
        channelId: channelId,
        title: message.notification?.title ?? 'noticord',
        body: message.notification?.body ?? '',
      ),
    );
  }

  void _onOpened(RemoteMessage message) {
    final channelId = fcmChannelIdFromData(message.data);
    if (channelId != null) _taps.add(channelId);
  }
}

