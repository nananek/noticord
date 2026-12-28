import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:noticord_client/src/api/api_client.dart';

import 'support/fakes.dart';

void main() {
  group('ApiClient.normalizeBaseUrl', () {
    test('strips trailing slashes and keeps path prefix', () {
      expect(ApiClient.normalizeBaseUrl(' https://example.test/ '), 'https://example.test');
      expect(ApiClient.normalizeBaseUrl('https://example.test/sub///'), 'https://example.test/sub');
      expect(ApiClient.normalizeBaseUrl('http://10.0.0.5:8080'), 'http://10.0.0.5:8080');
    });

    test('rejects invalid URLs', () {
      expect(() => ApiClient.normalizeBaseUrl(''), throwsA(isA<ApiException>()));
      expect(() => ApiClient.normalizeBaseUrl('example.test'), throwsA(isA<ApiException>()));
      expect(() => ApiClient.normalizeBaseUrl('ftp://example.test'), throwsA(isA<ApiException>()));
      expect(() => ApiClient.normalizeBaseUrl('https://user:pass@example.test'), throwsA(isA<ApiException>()));
      expect(() => ApiClient.normalizeBaseUrl('https://example.test?x=1'), throwsA(isA<ApiException>()));
    });
  });

  test('fetchChannels calls the admin endpoint with a bearer token', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse([
        channelJson(
          id: 'c1',
          name: 'general',
          topic: '通知',
          groupId: 'g1',
          badge: false,
          unreadCount: 3,
          awaitingCount: 1,
        ),
        channelJson(id: 'c2', name: 'alerts', notify: false),
      ]);
    });
    final api = ApiClient(
      baseUrl: 'https://noticord.example/',
      token: 'device-token',
      httpClient: mock.client,
    );

    final channels = await api.fetchChannels();

    expect(mock.requests.single.url.toString(), 'https://noticord.example/api/channels');
    expect(mock.requests.single.headers['Authorization'], 'Bearer device-token');
    expect(channels, hasLength(2));
    expect(channels[0].name, 'general');
    expect(channels[0].topic, '通知');
    expect(channels[0].groupId, 'g1');
    expect(channels[0].badge, isFalse);
    expect(channels[0].unreadCount, 3);
    expect(channels[0].awaitingCount, 1);
    expect(channels[1].notify, isFalse);
  });

  test('fetchGroups parses groups', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse([groupJson(id: 'g1', name: '運用', collapsed: true)]);
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    final groups = await api.fetchGroups();

    expect(mock.requests.single.url.path, '/api/groups');
    expect(groups.single.name, '運用');
    expect(groups.single.collapsed, isTrue);
  });

  test('fetchMessages sends limit and parses embeds/components JSON strings', () async {
    final embedJson = jsonEncode([
      {
        'title': 'Disk usage 92%',
        'description': 'host-1 /var is almost full',
        'color': 0x2F5D50,
      },
    ]);
    final componentJson = jsonEncode([
      {
        'type': 1,
        'components': [
          {'type': 2, 'style': 1, 'label': 'Ack', 'custom_id': 'ack:1'},
          {'type': 2, 'style': 5, 'label': 'Open', 'url': 'https://example.test/incident/1'},
        ],
      },
    ]);
    final mock = RecordingMockClient((request) async {
      return jsonResponse([
        messageJson(
          id: 42,
          content: '警告',
          embeds: embedJson,
          components: componentJson,
          readAt: 1700000050,
          awaiting: true,
          unread: true,
        ),
      ]);
    });
    final api = ApiClient(
      baseUrl: 'https://noticord.example/sub',
      token: 't',
      httpClient: mock.client,
    );

    final messages = await api.fetchMessages('ch/1', limit: 50);

    final url = mock.requests.single.url;
    expect(url.path, '/sub/api/channels/ch%2F1/messages');
    expect(url.queryParameters['limit'], '50');
    final message = messages.single;
    expect(message.id, '42');
    expect(message.content, '警告');
    expect(message.embeds.single.title, 'Disk usage 92%');
    expect(message.embeds.single.description, 'host-1 /var is almost full');
    expect(message.embeds.single.color, 0x2F5D50);
    expect(message.components.single.type, 1);
    expect(message.components.single.items.first.customId, 'ack:1');
    expect(message.components.single.items.last.isLinkButton, isTrue);
    expect(message.readAt, 1700000050);
    expect(message.awaiting, isTrue);
    expect(message.unread, isTrue);
  });

  test('interact posts custom_id to the message interact endpoint', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'ok': true});
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.interact('42', 'ack:1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/messages/42/interact');
    expect(request.headers['Authorization'], 'Bearer t');
    expect(request.headers['Content-Type'], startsWith('application/json'));
    expect(jsonDecode(request.body), {'custom_id': 'ack:1'});
  });

  test('interact posts select values with custom_id', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'ok': true});
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.interact('42', 'v', ['0', '2']);

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/messages/42/interact');
    expect(jsonDecode(request.body), {
      'custom_id': 'v',
      'values': ['0', '2'],
    });
  });

  test('interact maps 503 bot_not_connected to InteractionException', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'error': 'bot_not_connected'}, status: 503);
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await expectLater(
      api.interact('42', 'ack:1'),
      throwsA(
        isA<InteractionException>()
            .having((e) => e.code, 'code', 'bot_not_connected')
            .having((e) => e.statusCode, 'statusCode', 503),
      ),
    );
  });

  test('401 responses raise UnauthorizedException', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'error': 'unauthorized'}, status: 401);
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await expectLater(api.fetchChannels(), throwsA(isA<UnauthorizedException>()));
  });

  test('fetchMessages requests 500 messages by default', () async {
    final mock = RecordingMockClient((request) async => jsonResponse([]));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.fetchMessages('c1');

    expect(mock.requests.single.url.queryParameters['limit'], '500');
  });

  test('markMessageRead posts to the message read endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse({'ok': true}));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.markMessageRead('m/1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/messages/m%2F1/read');
    expect(request.headers['Authorization'], 'Bearer t');
  });

  test('markChannelRead posts to the channel read endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse(null, status: 204));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.markChannelRead('c/1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/channels/c%2F1/read');
    expect(request.headers['Authorization'], 'Bearer t');
  });

  test('dismissChannelNotifications posts to the dismiss endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse(null, status: 204));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.dismissChannelNotifications('c/1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/channels/c%2F1/dismiss');
    expect(request.headers['Authorization'], 'Bearer t');
  });

  test('setGroupCollapsed patches the group endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse({'ok': true}));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.setGroupCollapsed('g1', true);

    final request = mock.requests.single;
    expect(request.method, 'PATCH');
    expect(request.url.path, '/api/groups/g1');
    expect(jsonDecode(request.body), {'collapsed': true});
  });

  test('non-2xx responses raise ApiException with the server error', () async {
    final mock = RecordingMockClient((request) async {
      return http.Response.bytes(
        utf8.encode(jsonEncode({'error': 'boom'})),
        500,
        headers: {'content-type': 'application/json'},
      );
    });
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await expectLater(
      api.fetchChannels(),
      throwsA(isA<ApiException>().having((e) => e.message, 'message', 'boom')),
    );
  });

  test('markMessageUnread posts to the message unread endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse({'ok': true}));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.markMessageUnread('m/1');

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/messages/m%2F1/unread');
  });

  test('deleteMessage sends DELETE to the message endpoint', () async {
    final mock = RecordingMockClient((request) async => jsonResponse({'ok': true}));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    await api.deleteMessage('m/2');

    final request = mock.requests.single;
    expect(request.method, 'DELETE');
    expect(request.url.path, '/api/messages/m%2F2');
  });

  test('archiveReadMessages posts to the channel archive endpoint and returns deleted count', () async {
    final mock = RecordingMockClient((request) async => jsonResponse({'deleted': 3}));
    final api = ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client);

    final deleted = await api.archiveReadMessages('c/1');

    expect(deleted, 3);
    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/api/channels/c%2F1/archive');
  });

}
