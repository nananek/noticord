import 'dart:async';

import 'package:flutter/widgets.dart';

import 'api/api_client.dart';
import 'auth/auth_repository.dart';
import 'auth/session_store.dart';
import 'chat/chat_controller.dart';
import 'notifications/fcm_service.dart';
import 'notifications/notification_service.dart';
import 'notifications/notification_settings.dart';
import 'platform/external_browser.dart';
import 'realtime/sse.dart';

enum AppPhase { restoring, connect, waitingForBrowser, home }

/// Top-level authentication/session state for the app.
class AppController extends ChangeNotifier {
  AppController({
    required this.auth,
    required this.notifications,
    required this.browser,
    required this.createApi,
    required this.createEvents,
    this.fcm,
    this.notificationSettings,
  });

  final AuthRepository auth;
  final LocalNotifier notifications;
  final FcmService? fcm;
  final NotificationSettings? notificationSettings;
  final ExternalBrowser browser;
  final ApiClient Function(StoredSession session) createApi;
  final Stream<RealtimeEvent> Function(StoredSession session, ApiClient api)
  createEvents;

  AppPhase phase = AppPhase.restoring;
  StoredSession? session;
  ChatController? chat;
  String? error;
  String pendingBaseUrl = '';

  bool _disposed = false;
  StreamSubscription<NotificationTarget>? _fcmTapSub;
  bool _handlingUnauthorized = false;
  bool _handlingUri = false;
  Future<void>? _initializeFuture;

  Future<void> initialize() {
    return _initializeFuture ??= _runInitialize();
  }

  Future<void> _runInitialize() async {
    try {
      await notifications.initialize();
    } catch (_) {
      // Notifications are optional.
    }
    StoredSession? restored;
    try {
      restored = await auth.restore();
    } catch (_) {
      restored = null;
    }
    if (_disposed) return;
    if (restored != null) {
      await _activate(restored);
      return;
    }
    try {
      pendingBaseUrl = await auth.restoreSavedBaseUrl() ?? pendingBaseUrl;
    } catch (_) {
      // The saved URL is optional; the user can type it again.
    }
    if (_disposed) return;
    phase = AppPhase.connect;
    _notify();
  }

  /// Starts the browser login for the entered server URL.
  Future<void> startLogin(String rawUrl) async {
    String normalized;
    try {
      normalized = AuthRepository.normalizeBaseUrl(rawUrl);
    } on AuthException catch (e) {
      error = e.message;
      phase = AppPhase.connect;
      _notify();
      return;
    }
    pendingBaseUrl = normalized;
    error = null;
    _notify();
    try {
      await auth.startLogin(normalized);
      if (_disposed) return;
      phase = AppPhase.waitingForBrowser;
    } on AuthException catch (e) {
      error = e.message;
      phase = AppPhase.connect;
    } catch (_) {
      error = 'ログインを開始できませんでした';
      phase = AppPhase.connect;
    }
    _notify();
  }

  /// Handles a `noticord://auth?code=...&state=...` callback.
  Future<void> handleUri(Uri uri) async {
    if (!AuthRepository.isAuthCallback(uri)) return;
    // Wait for the stored session restore so a cold-start callback cannot race
    // with initialize() and overwrite the home screen or activate twice.
    await initialize();
    if (_disposed || session != null || _handlingUri) return;
    _handlingUri = true;
    try {
      final result = await auth.handleCallback(uri);
      await _activate(result);
    } on AuthException catch (e) {
      error = e.message;
      phase = AppPhase.connect;
      _notify();
    } catch (_) {
      error = 'ログインに失敗しました';
      phase = AppPhase.connect;
      _notify();
    } finally {
      _handlingUri = false;
    }
  }

  Future<void> _activate(StoredSession result) async {
    _handlingUnauthorized = false;
    session = result;
    pendingBaseUrl = result.baseUrl;
    final api = createApi(result);
    final controller = ChatController(
      api: api,
      notifications: notifications,
      eventStreamFactory: () => createEvents(result, api),
      onUnauthorized: _handleUnauthorized,
    );
    final previous = chat;
    chat = controller;
    phase = AppPhase.home;
    error = null;
    _notify();
    previous?.dispose();
    await controller.start();
    if (_disposed || chat != controller || phase != AppPhase.home) return;
    final fcmService = fcm;
    if (fcmService != null) {
      unawaited(_startFcm(fcmService, api, controller));
    }
  }

  Future<void> _startFcm(
    FcmService service,
    ApiClient api,
    ChatController controller,
  ) async {
    await service.start(api);
    if (_disposed || chat != controller) return;
    _fcmTapSub?.cancel();
    _fcmTapSub = service.notificationTaps.listen((target) {
      if (_disposed || chat != controller) return;
      // Refresh first so a channel created while the app was in the
      // background is present before it is opened.
      unawaited(
        controller.resumeEvents().then((_) async {
          if (_disposed || chat != controller) return;
          await controller.openChannel(
            target.channelId,
            messageId: target.messageId,
          );
        }),
      );
    });
    final launchTarget = await service.takeLaunchTarget();
    if (launchTarget != null && !_disposed && chat == controller) {
      await controller.openChannel(
        launchTarget.channelId,
        messageId: launchTarget.messageId,
      );
    }
  }

  Future<void> _stopFcm() async {
    _fcmTapSub?.cancel();
    _fcmTapSub = null;
    try {
      await fcm?.stop();
    } catch (_) {}
  }

  /// Logs out by discarding the device token stored on this device.
  Future<void> logout() async {
    final previous = chat;
    chat = null;
    previous?.dispose();
    await _stopFcm();
    try {
      await auth.logout();
    } catch (_) {}
    session = null;
    error = null;
    phase = AppPhase.connect;
    _notify();
  }

  Future<void> _handleUnauthorized() async {
    if (_handlingUnauthorized || _disposed) return;
    _handlingUnauthorized = true;
    final previous = chat;
    chat = null;
    previous?.dispose();
    await _stopFcm();
    try {
      await auth.logout();
    } catch (_) {}
    session = null;
    phase = AppPhase.connect;
    error = 'ログインの有効期限が切れました。もう一度ログインしてください';
    _notify();
    _handlingUnauthorized = false;
  }

  /// Keeps the realtime connection only while the app is in the
  /// foreground. In the background, delivery is left to FCM.
  void handleLifecycleState(AppLifecycleState state) {
    final controller = chat;
    if (controller == null || phase != AppPhase.home) return;
    switch (state) {
      case AppLifecycleState.resumed:
        unawaited(controller.resumeEvents());
      case AppLifecycleState.paused:
      case AppLifecycleState.hidden:
      case AppLifecycleState.detached:
        controller.suspendEvents();
      case AppLifecycleState.inactive:
        break;
    }
  }

  Future<void> openUrl(Uri uri) async {
    try {
      await browser.open(uri);
    } catch (_) {}
  }

  void clearError() {
    if (error == null) return;
    error = null;
    _notify();
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _fcmTapSub?.cancel();
    chat?.dispose();
    chat = null;
    super.dispose();
  }
}
