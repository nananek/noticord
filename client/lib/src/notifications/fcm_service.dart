import 'dart:async';
import 'dart:ui';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../api/api_client.dart';
import 'notification_service.dart';
import 'notification_settings.dart';

String? _nonEmptyString(Object? value) {
  if (value is! String) return null;
  final trimmed = value.trim();
  return trimmed.isEmpty ? null : trimmed;
}

/// Extracts the channel id from an FCM data payload. The server sends
/// `channel_id` plus `url: /?c=<channelId>&m=<messageId>`, the same shape as
/// Web Push.
String? fcmChannelIdFromData(Map<String, dynamic> data) {
  final explicit = _nonEmptyString(data['channel_id']);
  if (explicit != null) return explicit;
  final url = _nonEmptyString(data['url']);
  if (url == null) return null;
  final channelId = Uri.tryParse(url)?.queryParameters['c'];
  return (channelId == null || channelId.isEmpty) ? null : channelId;
}

/// Extracts the message id from an FCM data payload (`message_id` or the
/// `m` query parameter of `url`).
String? fcmMessageIdFromData(Map<String, dynamic> data) {
  final explicit =
      _nonEmptyString(data['message_id']) ??
      _nonEmptyString(data['messageId']);
  if (explicit != null) return explicit;
  final url = _nonEmptyString(data['url']);
  if (url == null) return null;
  final messageId = Uri.tryParse(url)?.queryParameters['m'];
  return (messageId == null || messageId.isEmpty) ? null : messageId;
}

NotificationTarget? fcmNotificationTargetFromData(Map<String, dynamic> data) {
  final channelId = fcmChannelIdFromData(data);
  if (channelId == null) return null;
  return NotificationTarget(
    channelId: channelId,
    messageId: fcmMessageIdFromData(data),
  );
}

bool _backgroundHandlerRegistered = false;

/// Registers the background isolate handler as early as possible so data-only
/// messages that arrive before the first sign-in/UI fetch are not dropped.
void registerNoticordFcmBackgroundHandler() {
  if (_backgroundHandlerRegistered) return;
  try {
    FirebaseMessaging.onBackgroundMessage(noticordFcmBackgroundHandler);
    _backgroundHandlerRegistered = true;
  } catch (_) {
    // Background delivery is best-effort; foreground/SSE still works.
  }
}

/// FCM background isolate entrypoint. Server notifications are data-only so
/// the app can show them through the shared local channel (and cancel them
/// when a `dismiss` message arrives after the channel is read).
@pragma('vm:entry-point')
Future<void> noticordFcmBackgroundHandler(RemoteMessage message) async {
  WidgetsFlutterBinding.ensureInitialized();
  DartPluginRegistrant.ensureInitialized();
  try {
    await Firebase.initializeApp();
  } catch (_) {
    return;
  }
  final data = message.data;
  final channelId = fcmChannelIdFromData(data);
  if (channelId == null) return;
  final plugin = FlutterLocalNotificationsPlugin();
  try {
    await plugin.initialize(settings: noticordInitializationSettings);
  } catch (_) {
    return;
  }
  if (data['type'] == 'dismiss') {
    await cancelNoticordNotification(plugin: plugin, channelId: channelId);
    return;
  }
  const store = SecureNotificationSettingsStore(FlutterSecureStorage());
  var enabled = true;
  var sound = true;
  try {
    enabled = await store.readEnabled() ?? true;
  } catch (_) {
    // Fall back to the default (on).
  }
  try {
    sound = await store.readSoundEnabled() ?? true;
  } catch (_) {
    // Fall back to the default (on).
  }
  if (!enabled) return;
  final title =
      _nonEmptyString(data['title']) ??
      _nonEmptyString(message.notification?.title) ??
      'noticord';
  final body = normalizeNotificationBody(
    _nonEmptyString(data['body']) ??
        _nonEmptyString(message.notification?.body) ??
        '',
  );
  await showNoticordNotification(
    plugin: plugin,
    channelId: channelId,
    title: title,
    body: body,
    sound: sound,
    messageId: fcmMessageIdFromData(data),
  );
}

/// State of the server-side FCM token registration.
enum FcmRegistrationStatus {
  idle,
  unavailable,
  registering,
  registered,
  failed,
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
class FcmService extends ChangeNotifier {
  FcmService({required this.notifier});

  final LocalNotifier notifier;

  /// True once Firebase initialized successfully in [start] or
  /// [reregister].
  bool available = false;

  FcmRegistrationStatus _registrationStatus = FcmRegistrationStatus.idle;
  String? _lastError;
  DateTime? _lastRegisteredAt;
  String? _permissionState;

  /// Current registration status, safe to display in the UI.
  FcmRegistrationStatus get registrationStatus => _registrationStatus;

  /// Last registration error message, or null when the last attempt worked.
  String? get lastError => _lastError;

  /// When the token was last registered with the server successfully.
  DateTime? get lastRegisteredAt => _lastRegisteredAt;

  /// Firebase permission status name (authorized/denied/provisional/
  /// notDetermined), or null when it has not been observed yet.
  String? get permissionState => _permissionState;

  ApiClient? _api;
  String? _token;
  StreamSubscription<String>? _tokenSub;
  StreamSubscription<RemoteMessage>? _messageSub;
  StreamSubscription<RemoteMessage>? _openedSub;
  final StreamController<NotificationTarget> _targetTaps =
      StreamController<NotificationTarget>.broadcast();
  String? _launchChannelId;
  String? _launchMessageId;
  bool _disposed = false;

  /// Channel ids from FCM notifications the user tapped.
  Stream<String> get channelTaps =>
      _targetTaps.stream.map((target) => target.channelId);

  /// Channel/message targets from FCM notifications the user tapped.
  Stream<NotificationTarget> get notificationTaps => _targetTaps.stream;

  /// Returns the channel id of the FCM notification that launched the
  /// app, consuming it. Null when the app was not launched from one.
  Future<String?> takeLaunchChannelId() async {
    final target = await takeLaunchTarget();
    return target?.channelId;
  }

  /// Returns the channel/message target of the FCM notification that launched
  /// the app, consuming it.
  Future<NotificationTarget?> takeLaunchTarget() async {
    final channelId = _launchChannelId;
    final messageId = _launchMessageId;
    _launchChannelId = null;
    _launchMessageId = null;
    if (channelId == null) return null;
    return NotificationTarget(channelId: channelId, messageId: messageId);
  }

  Future<void> start(ApiClient api) async {
    _api = api;
    _updateRegistration(FcmRegistrationStatus.registering, resetError: true);
    try {
      await Firebase.initializeApp();
    } catch (_) {
      if (!identical(_api, api)) return;
      // No Firebase configuration in this build (or Firebase is
      // unavailable): FCM stays off, SSE notifications still work.
      available = false;
      _updateRegistration(
        FcmRegistrationStatus.unavailable,
        resetError: true,
        resetRegisteredAt: true,
      );
      return;
    }
    if (!identical(_api, api)) return;
    _updateAvailable(true);
    registerNoticordFcmBackgroundHandler();
    final messaging = FirebaseMessaging.instance;
    try {
      final settings = await messaging.requestPermission();
      if (!identical(_api, api)) return;
      _updatePermission(settings.authorizationStatus.name);
    } catch (_) {
      if (!identical(_api, api)) return;
      // Permission status is unknown; still attempt to register.
    }
    if (!identical(_api, api)) return;
    _messageSub ??= FirebaseMessaging.onMessage.listen(_onForegroundMessage);
    _openedSub ??= FirebaseMessaging.onMessageOpenedApp.listen(_onOpened);
    try {
      final initial = await messaging.getInitialMessage();
      if (!identical(_api, api)) return;
      if (initial != null) {
        final target = fcmNotificationTargetFromData(initial.data);
        _launchChannelId = target?.channelId;
        _launchMessageId = target?.messageId;
      }
    } catch (_) {
      if (!identical(_api, api)) return;
      // Launch-notification handling is best-effort.
    }
    if (!identical(_api, api)) return;
    _tokenSub ??= messaging.onTokenRefresh.listen((token) {
      unawaited(_register(token));
    });
    try {
      final token = await messaging.getToken();
      if (!identical(_api, api)) return;
      if (token == null) {
        _updateRegistration(
          FcmRegistrationStatus.failed,
          lastError: 'FCMトークンを取得できませんでした',
        );
        return;
      }
      await _register(token);
    } catch (error) {
      if (!identical(_api, api)) return;
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: error.toString(),
      );
    }
  }

  Future<bool> _register(String token) async {
    final api = _api;
    if (api == null) return false;
    _token = token;
    _updateRegistration(FcmRegistrationStatus.registering, resetError: true);
    try {
      await api.registerFcmToken(token);
    } catch (error) {
      if (!identical(_api, api)) return false;
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: error.toString(),
      );
      return false;
    }
    if (!identical(_api, api)) return false;
    _updateRegistration(
      FcmRegistrationStatus.registered,
      resetError: true,
      lastRegisteredAt: DateTime.now(),
    );
    return true;
  }

  /// Manual re-registration triggered from the settings page.
  ///
  /// Returns false when there is no session, when a registration is
  /// already running, or when permission, token retrieval, or the
  /// server call fails. The current state is exposed through
  /// [registrationStatus] and [lastError].
  Future<bool> reregister() async {
    if (_registrationStatus == FcmRegistrationStatus.registering) return false;
    final api = _api;
    if (api == null) {
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: 'ログインしていません',
      );
      return false;
    }
    _updateRegistration(FcmRegistrationStatus.registering, resetError: true);
    if (!available) {
      try {
        await Firebase.initializeApp();
      } catch (_) {
        if (!identical(_api, api)) return false;
        available = false;
        _updateRegistration(
          FcmRegistrationStatus.unavailable,
          resetError: true,
          resetRegisteredAt: true,
        );
        return false;
      }
      if (!identical(_api, api)) return false;
      _updateAvailable(true);
      registerNoticordFcmBackgroundHandler();
    }
    final messaging = FirebaseMessaging.instance;
    AuthorizationStatus permission;
    try {
      final settings = await messaging.requestPermission();
      if (!identical(_api, api)) return false;
      permission = settings.authorizationStatus;
      _updatePermission(permission.name);
    } catch (error) {
      if (!identical(_api, api)) return false;
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: error.toString(),
      );
      return false;
    }
    if (!identical(_api, api)) return false;
    if (permission == AuthorizationStatus.denied ||
        permission == AuthorizationStatus.notDetermined) {
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: '通知権限が許可されていません',
      );
      return false;
    }
    String? token;
    try {
      token = await messaging.getToken();
    } catch (error) {
      if (!identical(_api, api)) return false;
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: error.toString(),
      );
      return false;
    }
    if (!identical(_api, api)) return false;
    if (token == null) {
      _updateRegistration(
        FcmRegistrationStatus.failed,
        lastError: 'FCMトークンを取得できませんでした',
      );
      return false;
    }
    return _register(token);
  }

  /// Unregisters the current token (logout). Subscriptions stay in
  /// place but become inert while no session is active.
  Future<void> stop() async {
    final api = _api;
    final token = _token;
    _api = null;
    _token = null;
    _updateRegistration(
      FcmRegistrationStatus.idle,
      resetError: true,
      resetRegisteredAt: true,
    );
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
    final data = message.data;
    final channelId = fcmChannelIdFromData(data);
    if (channelId == null) return;
    if (data['type'] == 'dismiss') {
      unawaited(notifier.cancelForChannel(channelId));
      return;
    }
    unawaited(
      notifier.showPush(
        channelId: channelId,
        title:
            _nonEmptyString(data['title']) ??
            _nonEmptyString(message.notification?.title) ??
            'noticord',
        body:
            _nonEmptyString(data['body']) ??
            _nonEmptyString(message.notification?.body) ??
            '',
        messageId: fcmMessageIdFromData(data),
      ),
    );
  }

  void _onOpened(RemoteMessage message) {
    final target = fcmNotificationTargetFromData(message.data);
    if (target != null) _targetTaps.add(target);
  }

  void _updateRegistration(
    FcmRegistrationStatus status, {
    String? lastError,
    bool resetError = false,
    DateTime? lastRegisteredAt,
    bool resetRegisteredAt = false,
  }) {
    _registrationStatus = status;
    if (resetError) {
      _lastError = null;
    } else if (lastError != null) {
      _lastError = lastError;
    }
    if (resetRegisteredAt) {
      _lastRegisteredAt = null;
    } else if (lastRegisteredAt != null) {
      _lastRegisteredAt = lastRegisteredAt;
    }
    _notifySafely();
  }

  void _updatePermission(String? state) {
    _permissionState = state;
    _notifySafely();
  }

  void _updateAvailable(bool value) {
    available = value;
    _notifySafely();
  }

  void _notifySafely() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _tokenSub?.cancel();
    _messageSub?.cancel();
    _openedSub?.cancel();
    _targetTaps.close();
    super.dispose();
  }
}
