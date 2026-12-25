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
  final List<LinuxNotificationDetails?> shown = [];
  final List<int> cancelled = [];

  @override
  Future<bool?> initialize({
    required LinuxInitializationSettings settings,
    DidReceiveNotificationResponseCallback? onDidReceiveNotificationResponse,
  }) async {
    initializationSettings = settings;
    return true;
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
  }

  @override
  Future<void> cancel({required int id}) async {
    cancelled.add(id);
  }
}

Message _message(String content) => Message(
  id: 'm1',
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
        message: _message('second'),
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
}
