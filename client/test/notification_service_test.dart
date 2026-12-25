import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';

void main() {
  test('notificationIdForChannel is stable, positive and channel-specific', () {
    final first = notificationIdForChannel('c1');
    expect(first, notificationIdForChannel('c1'));
    expect(first, greaterThanOrEqualTo(0));
    expect(notificationIdForChannel('c2'), isNot(first));
  });

  test('sound setting selects distinct Android notification channels', () {
    expect(
      noticordAndroidChannelIdForSound(true),
      noticordAndroidChannelId,
    );
    expect(
      noticordAndroidChannelIdForSound(false),
      noticordAndroidSilentChannelId,
    );
    expect(noticordAndroidChannelId, isNot(noticordAndroidSilentChannelId));
  });

  test('normalizeNotificationBody trims, truncates and fills empty bodies', () {
    expect(normalizeNotificationBody('  hello  '), 'hello');
    expect(normalizeNotificationBody('   '), '(本文なし)');
    final long = List.filled(250, 'a').join();
    expect(normalizeNotificationBody(long).length, 201);
    expect(normalizeNotificationBody(long).endsWith('…'), isTrue);
  });
}
