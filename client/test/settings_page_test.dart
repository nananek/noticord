import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/app_controller.dart';
import 'package:noticord_client/src/auth/auth_repository.dart';
import 'package:noticord_client/src/auth/session_store.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/fcm_service.dart';
import 'package:noticord_client/src/notifications/notification_settings.dart';
import 'package:noticord_client/src/realtime/sse.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/channel_sidebar.dart';
import 'package:noticord_client/src/ui/settings_page.dart';

import 'support/fakes.dart';

class _FakeFcmService extends FcmService {
  _FakeFcmService() : super(notifier: FakeNotifier());

  FcmRegistrationStatus fakeStatus = FcmRegistrationStatus.idle;
  String? fakeError;
  DateTime? fakeRegisteredAt;
  String? fakePermission;
  bool reregisterResult = true;
  int reregisterCalls = 0;

  @override
  FcmRegistrationStatus get registrationStatus => fakeStatus;

  @override
  String? get lastError => fakeError;

  @override
  DateTime? get lastRegisteredAt => fakeRegisteredAt;

  @override
  String? get permissionState => fakePermission;

  void configure({
    bool? isAvailable,
    FcmRegistrationStatus? status,
    String? error,
    DateTime? registeredAt,
    String? permission,
    bool clearError = false,
    bool clearRegisteredAt = false,
    bool notify = false,
  }) {
    if (isAvailable != null) available = isAvailable;
    if (status != null) fakeStatus = status;
    if (clearError) {
      fakeError = null;
    } else if (error != null) {
      fakeError = error;
    }
    if (clearRegisteredAt) {
      fakeRegisteredAt = null;
    } else if (registeredAt != null) {
      fakeRegisteredAt = registeredAt;
    }
    if (permission != null) fakePermission = permission;
    if (notify) notifyListeners();
  }

  @override
  Future<bool> reregister() async {
    reregisterCalls++;
    return reregisterResult;
  }
}

class _InMemoryNotificationStore implements NotificationSettingsStore {
  bool? value;
  bool? soundValue;

  @override
  Future<bool?> readEnabled() async => value;

  @override
  Future<void> writeEnabled(bool enabled) async {
    value = enabled;
  }

  @override
  Future<bool?> readSoundEnabled() async => soundValue;

  @override
  Future<void> writeSoundEnabled(bool sound) async {
    soundValue = sound;
  }
}

AppController _controller(
  FcmService? fcm, {
  NotificationSettings? notificationSettings,
}) {
  final store = InMemorySessionStore();
  final browser = FakeBrowser();
  final mock = RecordingMockClient(
    (request) async => jsonResponse({'error': 'not found'}, status: 404),
  );
  final controller = AppController(
    auth: AuthRepository(
      store: store,
      browser: browser,
      httpClient: mock.client,
    ),
    notifications: FakeNotifier(),
    fcm: fcm,
    notificationSettings: notificationSettings,
    browser: browser,
    createApi: (session) => ApiClient(
      baseUrl: session.baseUrl,
      token: session.token,
      httpClient: mock.client,
    ),
    createEvents: (session, api) => const Stream<RealtimeEvent>.empty(),
  );
  controller.session = const StoredSession(
    baseUrl: 'https://noticord.example',
    token: 'device-token',
    deviceId: 'device-1',
  );
  return controller;
}

Future<void> _pumpSettings(
  WidgetTester tester,
  AppController controller,
) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: buildNoticordTheme(),
      home: SettingsPage(controller: controller),
    ),
  );
}

void main() {
  testWidgets('SettingsPage shows notification state and server URL', (
    tester,
  ) async {
    final fcm = _FakeFcmService()
      ..configure(
        isAvailable: true,
        status: FcmRegistrationStatus.registered,
        registeredAt: DateTime(2026, 12, 22, 10, 30),
        permission: 'authorized',
      );
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('設定'), findsOneWidget);
    expect(find.text('https://noticord.example'), findsOneWidget);
    expect(find.text('利用可能'), findsOneWidget);
    expect(find.text('許可'), findsOneWidget);
    expect(find.text('登録済み'), findsOneWidget);
    expect(find.textContaining('2026/12/22 10:30'), findsOneWidget);
    expect(find.text('権限の確認とFCM登録を再実行'), findsOneWidget);
  });

  testWidgets('tapping the button runs reregister and reports success', (
    tester,
  ) async {
    final fcm = _FakeFcmService()
      ..configure(isAvailable: true, status: FcmRegistrationStatus.idle);
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);
    await tester.tap(find.text('権限の確認とFCM登録を再実行'));
    await tester.pumpAndSettle();

    expect(fcm.reregisterCalls, 1);
    expect(find.text('登録しました'), findsOneWidget);
  });

  testWidgets('a failed reregister shows the failure snack bar', (
    tester,
  ) async {
    final fcm = _FakeFcmService()
      ..configure(isAvailable: true, status: FcmRegistrationStatus.idle)
      ..reregisterResult = false;
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);
    await tester.tap(find.text('権限の確認とFCM登録を再実行'));
    await tester.pumpAndSettle();

    expect(fcm.reregisterCalls, 1);
    expect(find.text('登録に失敗しました'), findsOneWidget);
  });

  testWidgets('registering disables the button and shows a spinner', (
    tester,
  ) async {
    final fcm = _FakeFcmService()
      ..configure(isAvailable: true, status: FcmRegistrationStatus.registering);
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('登録中'), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    final button = tester.widget<FilledButton>(find.byType(FilledButton));
    expect(button.onPressed, isNull);
  });

  testWidgets('SettingsPage rebuilds when FCM state changes', (tester) async {
    final fcm = _FakeFcmService()
      ..configure(
        isAvailable: false,
        status: FcmRegistrationStatus.failed,
        error: 'サーバーに接続できませんでした',
      );
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('利用不可（このビルドにはFirebase設定がありません）'), findsOneWidget);
    expect(find.text('不明'), findsOneWidget);
    expect(find.text('失敗'), findsOneWidget);
    expect(find.text('サーバーに接続できませんでした'), findsOneWidget);

    fcm.configure(
      status: FcmRegistrationStatus.unavailable,
      permission: 'denied',
      clearError: true,
      notify: true,
    );
    await tester.pump();

    expect(find.text('利用不可'), findsOneWidget);
    expect(find.text('拒否'), findsOneWidget);
    expect(find.text('サーバーに接続できませんでした'), findsNothing);
  });

  testWidgets('notification toggle flips and persists the setting', (
    tester,
  ) async {
    final store = _InMemoryNotificationStore();
    final settings = NotificationSettings(store: store);
    addTearDown(settings.dispose);
    final fcm = _FakeFcmService()
      ..configure(isAvailable: true, status: FcmRegistrationStatus.registered);
    addTearDown(fcm.dispose);
    final controller = _controller(fcm, notificationSettings: settings);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('通知音'), findsOneWidget);
    final toggles = find.byType(Switch);
    expect(toggles, findsNWidgets(2));
    expect(tester.widget<Switch>(toggles.at(0)).value, isTrue);
    expect(tester.widget<Switch>(toggles.at(1)).value, isTrue);

    await tester.tap(toggles.at(0));
    await tester.pumpAndSettle();

    expect(settings.enabled, isFalse);
    expect(settings.sound, isTrue);
    expect(store.value, isFalse);
    expect(tester.widget<Switch>(toggles.at(0)).value, isFalse);
  });

  testWidgets('notification sound toggle flips and persists the setting', (
    tester,
  ) async {
    final store = _InMemoryNotificationStore();
    final settings = NotificationSettings(store: store);
    addTearDown(settings.dispose);
    final fcm = _FakeFcmService()
      ..configure(isAvailable: true, status: FcmRegistrationStatus.registered);
    addTearDown(fcm.dispose);
    final controller = _controller(fcm, notificationSettings: settings);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    final toggles = find.byType(Switch);
    expect(toggles, findsNWidgets(2));
    // 通知音は既定で ON。
    expect(tester.widget<Switch>(toggles.at(1)).value, isTrue);

    await tester.tap(toggles.at(1));
    await tester.pumpAndSettle();

    expect(settings.sound, isFalse);
    expect(settings.enabled, isTrue);
    expect(store.soundValue, isFalse);
    expect(tester.widget<Switch>(toggles.at(1)).value, isFalse);
  });

  testWidgets('Linux hides the FCM permission row', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    final fcm = _FakeFcmService()
      ..configure(
        isAvailable: true,
        status: FcmRegistrationStatus.registered,
        permission: 'authorized',
      );
    addTearDown(fcm.dispose);
    final controller = _controller(fcm);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('通知権限'), findsNothing);
    expect(find.text('許可'), findsNothing);
    expect(find.text('登録済み'), findsOneWidget);
  });

  testWidgets('SettingsPage explains when FCM is not configured', (
    tester,
  ) async {
    final controller = _controller(null);
    addTearDown(controller.dispose);

    await _pumpSettings(tester, controller);

    expect(find.text('FCMが設定されていません。'), findsOneWidget);
    expect(find.text('権限の確認とFCM登録を再実行'), findsNothing);
  });

  testWidgets('ChannelSidebar shows the settings button when requested', (
    tester,
  ) async {
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: RecordingMockClient(
          (request) async => jsonResponse({'error': 'not found'}, status: 404),
        ).client,
      ),
    );
    addTearDown(chat.dispose);
    chat.channels = [Channel.fromJson(channelJson(id: 'c1', name: 'general'))];
    chat.selected = chat.channels.first;
    var opened = false;

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: SizedBox(
            width: 320,
            height: 700,
            child: ChannelSidebar(
              chat: chat,
              baseUrl: 'https://noticord.example',
              onLogout: () {},
              onOpenSettings: () => opened = true,
            ),
          ),
        ),
      ),
    );

    expect(find.byTooltip('設定'), findsOneWidget);
    expect(find.byIcon(Icons.settings), findsOneWidget);
    await tester.tap(find.byTooltip('設定'));
    expect(opened, isTrue);
  });
}
