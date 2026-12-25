import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/notifications/fcm_service.dart';

import 'support/fakes.dart';

void main() {
  group('fcmChannelIdFromData', () {
    test('extracts the channel id from the server url payload', () {
      expect(fcmChannelIdFromData({'url': '/?c=chan1'}), 'chan1');
      expect(
        fcmChannelIdFromData({'url': 'https://example.test/?c=chan2&x=1'}),
        'chan2',
      );
      expect(fcmChannelIdFromData({'channel_id': 'chan3'}), 'chan3');
      expect(
        fcmChannelIdFromData({'channel_id': 'chan3', 'url': '/?c=other'}),
        'chan3',
      );
    });

    test('returns null when the payload has no channel id', () {
      expect(fcmChannelIdFromData({}), isNull);
      expect(fcmChannelIdFromData({'url': ''}), isNull);
      expect(fcmChannelIdFromData({'url': '/?x=1'}), isNull);
      expect(fcmChannelIdFromData({'url': '/?c='}), isNull);
      expect(fcmChannelIdFromData({'url': 42}), isNull);
    });
  });

  test('registerFcmToken posts the token to the register endpoint', () async {
    final mock = RecordingMockClient(
      (request) async => jsonResponse({'ok': true}),
    );
    final api = ApiClient(
      baseUrl: 'https://noticord.example',
      token: 'device-token',
      httpClient: mock.client,
    );

    await api.registerFcmToken('fcm-token-1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(
      request.url.toString(),
      'https://noticord.example/api/push/fcm/register',
    );
    expect(request.headers['Authorization'], 'Bearer device-token');
    expect(jsonDecode(request.body), {'token': 'fcm-token-1', 'data_only': true});
  });

  test('unregisterFcmToken deletes the token registration', () async {
    final mock = RecordingMockClient(
      (request) async => jsonResponse({'ok': true}),
    );
    final api = ApiClient(
      baseUrl: 'https://noticord.example',
      token: 'device-token',
      httpClient: mock.client,
    );

    await api.unregisterFcmToken('fcm-token-1');

    final request = mock.requests.single;
    expect(request.method, 'DELETE');
    expect(
      request.url.toString(),
      'https://noticord.example/api/push/fcm/register',
    );
    expect(jsonDecode(request.body), {'token': 'fcm-token-1', 'data_only': true});
  });

  group('FcmService registration state', () {
    test('reregister without a session fails without throwing', () async {
      final fcm = FcmService(notifier: FakeNotifier());
      addTearDown(fcm.dispose);
      var notifications = 0;
      fcm.addListener(() => notifications++);

      final result = await fcm.reregister();

      expect(result, isFalse);
      expect(fcm.registrationStatus, FcmRegistrationStatus.failed);
      expect(fcm.lastError, 'ログインしていません');
      expect(fcm.available, isFalse);
      expect(fcm.lastRegisteredAt, isNull);
      expect(notifications, greaterThan(0));
    });

    test('stop resets the registration state to idle', () async {
      final fcm = FcmService(notifier: FakeNotifier());
      addTearDown(fcm.dispose);
      await fcm.reregister();
      expect(fcm.registrationStatus, FcmRegistrationStatus.failed);

      await fcm.stop();

      expect(fcm.registrationStatus, FcmRegistrationStatus.idle);
      expect(fcm.lastError, isNull);
      expect(fcm.lastRegisteredAt, isNull);
    });

    test('stop after dispose does not throw', () async {
      final fcm = FcmService(notifier: FakeNotifier());
      fcm.dispose();

      await fcm.stop();

      expect(fcm.registrationStatus, FcmRegistrationStatus.idle);
      expect(fcm.lastError, isNull);
    });
  });
}
