import 'package:flutter/foundation.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart'
    hide Message;
import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';

class _FakeLinuxNotificationsPlugin
    extends LinuxFlutterLocalNotificationsPlugin {
  _FakeLinuxNotificationsPlugin(this.launchDetails);

  final NotificationAppLaunchDetails? launchDetails;
  LinuxInitializationSettings? initializationSettings;
  DidReceiveNotificationResponseCallback? onDidReceiveNotificationResponse;
  final List<LinuxNotificationDetails?> shown = [];
  final List<({int id, String? title, String? body, String? payload})>
  calls = [];
  final List<int> cancelled = [];

  @override
  Future<bool?> initialize({
    required LinuxInitializationSettings settings,
    DidReceiveNotificationResponseCallback? onDidReceiveNotificationResponse,
  }) async {
    initializationSettings = settings;
    this.onDidReceiveNotificationResponse = onDidReceiveNotificationResponse;
    return true;
  }

  void simulateTap(String payload) {
    onDidReceiveNotificationResponse?.call(
      NotificationResponse(
        notificationResponseType: NotificationResponseType.selectedNotification,
        payload: payload,
      ),
    );
  }

  @override
  Future<NotificationAppLaunchDetails?>
  getNotificationAppLaunchDetails() async => launchDetails;

  @override
  Future<void> show({
    required int id,
    String? title,
    String? body,
    LinuxNotificationDetails? notificationDetails,
    String? payload,
  }) async {
    shown.add(notificationDetails);
    calls.add((id: id, title: title, body: body, payload: payload));
  }

  @override
  Future<void> cancel({required int id}) async {
    cancelled.add(id);
  }
}

Message _message(String content, {String id = 'm1'}) => Message(
  id: id,
  channelId: 'c1',
  username: 'bot',
  avatar: '',
  content: content,
  embeds: const [],
  components: const [],
  createdAt: 0,
  editedAt: 0,
);

void main() {
  test('notificationIdForChannel is stable, positive and channel-specific', () {
    final first = notificationIdForChannel('c1');
    expect(first, notificationIdForChannel('c1'));
    expect(first, greaterThanOrEqualTo(0));
    expect(notificationIdForChannel('c2'), isNot(first));
  });

  test('sound setting selects distinct Android notification channels', () {
    expect(noticordAndroidChannelIdForSound(true), noticordAndroidChannelId);
    expect(
      noticordAndroidChannelIdForSound(false),
      noticordAndroidSilentChannelId,
    );
    expect(noticordAndroidChannelId, isNot(noticordAndroidSilentChannelId));
  });

  test('sound setting maps to Linux sound-name and suppress-sound hints', () {
    final withSound = noticordNotificationDetails(sound: true);
    final linuxSound = withSound.linux?.sound;
    expect(linuxSound, isA<ThemeLinuxSound>());
    expect((linuxSound! as ThemeLinuxSound).name, 'message-new-instant');
    expect(withSound.linux?.suppressSound, isFalse);

    final muted = noticordNotificationDetails(sound: false);
    expect(muted.linux?.sound, isNull);
    expect(muted.linux?.suppressSound, isTrue);
  });

  test(
    'FlutterLocalNotifier propagates live sound setting to Linux details',
    () async {
      debugDefaultTargetPlatformOverride = TargetPlatform.linux;
      addTearDown(() => debugDefaultTargetPlatformOverride = null);

      final fake = _FakeLinuxNotificationsPlugin(
        const NotificationAppLaunchDetails(false),
      );
      FlutterLocalNotificationsPlatform.instance = fake;
      var sound = true;
      final notifier = FlutterLocalNotifier(
        plugin: FlutterLocalNotificationsPlugin(),
        isEnabled: () => true,
        isSoundEnabled: () => sound,
      );

      await notifier.initialize();
      await notifier.showMessage(
        channelId: 'c1',
        channelName: 'general',
        message: _message('first'),
      );
      sound = false;
      await notifier.showMessage(
        channelId: 'c1',
        channelName: 'general',
        message: _message('second', id: 'm2'),
      );

      expect(fake.initializationSettings?.defaultActionName, 'Open');
      expect(fake.shown, hasLength(2));
      final onDetails = fake.shown[0]!;
      expect((onDetails.sound! as ThemeLinuxSound).name, 'message-new-instant');
      expect(onDetails.suppressSound, isFalse);
      final offDetails = fake.shown[1]!;
      expect(offDetails.sound, isNull);
      expect(offDetails.suppressSound, isTrue);
    },
  );

  test('normalizeNotificationBody trims, truncates and fills empty bodies', () {
    expect(normalizeNotificationBody('  hello  '), 'hello');
    expect(normalizeNotificationBody('   '), '(本文なし)');
    final long = List.filled(250, 'a').join();
    expect(normalizeNotificationBody(long).length, 201);
    expect(normalizeNotificationBody(long).endsWith('…'), isTrue);
  });

  test('notification payload parser handles new and legacy forms', () {
    expect(
      parseNotificationPayload('c1'),
      const NotificationTarget(channelId: 'c1'),
    );
    expect(
      parseNotificationPayload('c=c1&m=m2'),
      const NotificationTarget(channelId: 'c1', messageId: 'm2'),
    );
    expect(
      parseNotificationPayload('/?c=c1&m=m2'),
      const NotificationTarget(channelId: 'c1', messageId: 'm2'),
    );
    expect(
      parseNotificationPayload('{"channel_id":"c1","message_id":"m2"}'),
      const NotificationTarget(channelId: 'c1', messageId: 'm2'),
    );
    expect(parseNotificationPayload('   '), isNull);
    expect(
      encodeNotificationPayload('c1'),
      'c1',
    );
    expect(
      parseNotificationPayload(encodeNotificationPayload('c1', messageId: 'm2')),
      const NotificationTarget(channelId: 'c1', messageId: 'm2'),
    );
  });

  test('message notificationBody summarizes embeds, fields and attachments', () {
    final embedMessage = Message.fromJson({
      'id': 'm1',
      'channel_id': 'c1',
      'username': 'bot',
      'content': '',
      'embeds':
          '[{"author":{"name":"ops"},"title":"Alert","description":"disk full"}]',
      'created_at': 0,
    });
    expect(embedMessage.notificationBody, 'ops\nAlert\ndisk full');

    final fieldsMessage = Message.fromJson({
      'id': 'm2',
      'channel_id': 'c1',
      'username': 'bot',
      'content': '',
      'embeds':
          '[{"fields":[{"name":"host","value":"srv1"},{"name":"disk","value":"92%"}]}]',
      'created_at': 0,
    });
    expect(fieldsMessage.notificationBody, 'host: srv1\ndisk: 92%');

    final attachmentMessage = Message.fromJson({
      'id': 'm3',
      'channel_id': 'c1',
      'username': 'bot',
      'content': '',
      'attachments': [
        {'id': '1', 'filename': 'pixel.png'},
      ],
      'created_at': 0,
    });
    expect(attachmentMessage.notificationBody, 'Image attachment: pixel.png');

    final empty = Message.fromJson({
      'id': 'm4',
      'channel_id': 'c1',
      'username': 'bot',
      'content': '',
      'created_at': 0,
    });
    expect(normalizeNotificationBody(empty.notificationBody), '(本文なし)');
  });

  test('FlutterLocalNotifier shows title, body and payload with message id',
      () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    final fake = _FakeLinuxNotificationsPlugin(
      const NotificationAppLaunchDetails(false),
    );
    FlutterLocalNotificationsPlatform.instance = fake;
    final notifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await notifier.initialize();
    final message = Message(
      id: 'm9',
      channelId: 'c1',
      username: 'grafana',
      avatar: '',
      content: 'disk full',
      embeds: const [],
      components: const [],
      createdAt: 0,
      editedAt: 0,
    );
    await notifier.showMessage(
      channelId: 'c1',
      channelName: 'alerts',
      message: message,
    );
    expect(fake.calls, hasLength(1));
    expect(fake.calls.single.title, '#alerts · grafana');
    expect(fake.calls.single.body, 'disk full');
    expect(
      parseNotificationPayload(fake.calls.single.payload!),
      const NotificationTarget(channelId: 'c1', messageId: 'm9'),
    );
  });

  test('dedupe prefers message id and falls back to body', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    final fake = _FakeLinuxNotificationsPlugin(
      const NotificationAppLaunchDetails(false),
    );
    FlutterLocalNotificationsPlatform.instance = fake;
    final notifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await notifier.initialize();

    await notifier.showPush(
      channelId: 'c1',
      title: 't',
      body: 'same body',
      messageId: 'm1',
    );
    await notifier.showPush(
      channelId: 'c1',
      title: 't',
      body: 'different body',
      messageId: 'm1',
    );
    expect(fake.calls, hasLength(1));

    await notifier.showPush(
      channelId: 'c1',
      title: 't',
      body: 'same body',
      messageId: 'm2',
    );
    expect(fake.calls, hasLength(2));

    // id が無い経路は本文で重複判定する。
    await notifier.showPush(channelId: 'c2', title: 't', body: 'legacy');
    await notifier.showPush(channelId: 'c2', title: 't', body: 'legacy');
    expect(fake.calls, hasLength(3));
  });

  test('showMessage dedupes by message id even when body matches', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    final fake = _FakeLinuxNotificationsPlugin(
      const NotificationAppLaunchDetails(false),
    );
    FlutterLocalNotificationsPlatform.instance = fake;
    final notifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await notifier.initialize();

    await notifier.showMessage(
      channelId: 'c1',
      channelName: 'general',
      message: _message('same body', id: 'm1'),
    );
    await notifier.showMessage(
      channelId: 'c1',
      channelName: 'general',
      message: _message('same body', id: 'm1'),
    );
    expect(fake.calls, hasLength(1));

    await notifier.showMessage(
      channelId: 'c1',
      channelName: 'general',
      message: _message('same body', id: 'm2'),
    );
    expect(fake.calls, hasLength(2));
  });

  test('notification launch payload yields channel and message target', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    final fake = _FakeLinuxNotificationsPlugin(
      NotificationAppLaunchDetails(
        true,
        notificationResponse: NotificationResponse(
          notificationResponseType:
              NotificationResponseType.selectedNotification,
          payload: encodeNotificationPayload('c1', messageId: 'm2'),
        ),
      ),
    );
    FlutterLocalNotificationsPlatform.instance = fake;
    final notifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await notifier.initialize();

    expect(
      await notifier.takeLaunchTarget(),
      const NotificationTarget(channelId: 'c1', messageId: 'm2'),
    );
    expect(await notifier.takeLaunchTarget(), isNull);

    // 旧形式のチャンネル単体 payload も後方互換で読める。
    final legacyFake = _FakeLinuxNotificationsPlugin(
      const NotificationAppLaunchDetails(
        true,
        notificationResponse: NotificationResponse(
          notificationResponseType:
              NotificationResponseType.selectedNotification,
          payload: 'c-legacy',
        ),
      ),
    );
    FlutterLocalNotificationsPlatform.instance = legacyFake;
    final legacyNotifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await legacyNotifier.initialize();
    expect(
      await legacyNotifier.takeLaunchTarget(),
      const NotificationTarget(channelId: 'c-legacy'),
    );
  });

  test('notification tap emits parsed channel and message target', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);

    final fake = _FakeLinuxNotificationsPlugin(
      const NotificationAppLaunchDetails(false),
    );
    FlutterLocalNotificationsPlatform.instance = fake;
    final notifier = FlutterLocalNotifier(
      plugin: FlutterLocalNotificationsPlugin(),
    );
    await notifier.initialize();
    final taps = <NotificationTarget>[];
    final sub = notifier.notificationTaps.listen(taps.add);
    addTearDown(sub.cancel);

    fake.simulateTap(encodeNotificationPayload('c1', messageId: 'm2'));
    fake.simulateTap('c-legacy');
    await Future<void>.delayed(Duration.zero);

    expect(
      taps,
      const [
        NotificationTarget(channelId: 'c1', messageId: 'm2'),
        NotificationTarget(channelId: 'c-legacy'),
      ],
    );
  });
}
