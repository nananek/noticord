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
    expect(jsonDecode(request.body), {'token': 'fcm-token-1'});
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
    expect(jsonDecode(request.body), {'token': 'fcm-token-1'});
  });
}
