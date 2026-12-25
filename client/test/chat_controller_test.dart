import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/realtime/sse.dart';

import 'support/fakes.dart';

Message _message(int id, String channelId, String content, {int editedAt = 0, String embeds = '[]'}) {
  return Message.fromJson(
    messageJson(id: id, channelId: channelId, content: content, editedAt: editedAt, embeds: embeds),
  );
}

void main() {
  test('start loads channels, groups and chronological messages', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts', groupId: 'g1', position: 1),
          ]);
        case '/api/groups':
          return jsonResponse([groupJson(id: 'g1', name: '運用')]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 2, content: 'second'),
            messageJson(id: 1, content: 'first'),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      notifications: notifier,
    );

    await chat.start();

    expect(chat.channels, hasLength(2));
    expect(chat.selected?.id, 'c1');
    expect(chat.messages.map((m) => m.id).toList(), ['1', '2']);
    expect(chat.ungroupedChannels.map((c) => c.id).toList(), ['c1']);
    expect(chat.sortedGroups.single.name, '運用');
    expect(chat.channelsInGroup('g1').single.name, 'alerts');
    final messagesRequest = mock.requests.firstWhere((r) => r.url.path == '/api/channels/c1/messages');
    expect(messagesRequest.url.queryParameters['limit'], '100');
    expect(notifier.shown, isEmpty);
  });

  test('SSE message events update timeline/unread and trigger local notifications', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts', groupId: 'g1'),
          ]);
        case '/api/groups':
          return jsonResponse([groupJson(id: 'g1', name: '運用')]);
        case '/api/channels/c1/messages':
          return jsonResponse([messageJson(id: 1, content: 'first')]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final events = StreamController<RealtimeEvent>();
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      notifications: notifier,
      eventStreamFactory: () => events.stream,
    );
    addTearDown(() async {
      chat.dispose();
      await events.close();
    });

    await chat.start();

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.message,
        channelId: 'c2',
        message: _message(3, 'c2', 'alert for ops'),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.unreadFor(chat.channels[1]), 1);
    expect(chat.messages.map((m) => m.id).toList(), ['1']);
    expect(notifier.shown.last.channelName, 'alerts');
    expect(notifier.shown.last.message.content, 'alert for ops');

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.message,
        channelId: 'c1',
        message: _message(4, 'c1', 'live message'),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.map((m) => m.id).toList(), ['1', '4']);
    expect(chat.messages.last.content, 'live message');
    // 開いているチャンネル宛ては通知を出さず、既読にして通知を閉じる。
    expect(notifier.shown, hasLength(1));
    expect(notifier.cancelledChannels, contains('c1'));

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.update,
        channelId: 'c1',
        message: _message(4, 'c1', 'edited message', editedAt: 1700000100),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.last.content, 'edited message');
    expect(chat.messages.last.editedAt, 1700000100);
    expect(notifier.shown, hasLength(1));

    events.add(
      const RealtimeEvent(type: RealtimeEventType.delete, channelId: 'c1', deletedId: '4'),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.map((m) => m.id).toList(), ['1']);
  });

  test('selecting another channel clears its unread count and loads its messages', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts', groupId: 'g1'),
          ]);
        case '/api/groups':
          return jsonResponse([groupJson(id: 'g1', name: '運用')]);
        case '/api/channels/c1/messages':
          return jsonResponse([messageJson(id: 1, content: 'first')]);
        case '/api/channels/c2/messages?limit=100':
        case '/api/channels/c2/messages':
          return jsonResponse([messageJson(id: 9, channelId: 'c2', content: 'ops')]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final events = StreamController<RealtimeEvent>();
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      eventStreamFactory: () => events.stream,
    );
    addTearDown(() async {
      chat.dispose();
      await events.close();
    });
    await chat.start();

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.message,
        channelId: 'c2',
        message: _message(9, 'c2', 'ops'),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.unread['c2'], 1);
    expect(chat.groupUnread(chat.groups.single), 1);

    await chat.selectChannel(chat.channels[1]);
    expect(chat.selected?.id, 'c2');
    expect(chat.unreadFor(chat.channels[1]), 0);
    expect(chat.messages.map((m) => m.id).toList(), ['9']);
    expect(chat.groupUnread(chat.groups.single), 0);
  });

  test('interact maps bot_not_connected and success', () async {
    var status = 200;
    final mock = RecordingMockClient((request) async {
      if (request.url.path == '/api/messages/9/interact') {
        return jsonResponse(status == 200 ? {'ok': true} : {'error': 'bot_not_connected'}, status: status);
      }
      return jsonResponse({'error': 'not found'}, status: 404);
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);

    expect(await chat.interact('9', 'ack:1'), isNull);
    expect(jsonDecode(mock.requests.last.body), {'custom_id': 'ack:1'});

    expect(await chat.interact('9', 'v', ['0']), isNull);
    expect(jsonDecode(mock.requests.last.body), {'custom_id': 'v', 'values': ['0']});

    status = 503;
    expect(await chat.interact('9', 'ack:1'), 'ボットが接続されていません');

    status = 500;
    expect(await chat.interact('9', 'ack:1'), '操作を送信できませんでした');
  });

  test('toggleGroup updates optimistically and PATCHes the server', () async {
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'ok': true});
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);
    chat.groups = [ChannelGroup.fromJson(groupJson(id: 'g1', name: '運用', collapsed: false))];

    await chat.toggleGroup(chat.groups.single);

    expect(chat.groups.single.collapsed, isTrue);
    final request = mock.requests.single;
    expect(request.method, 'PATCH');
    expect(request.url.path, '/api/groups/g1');
    expect(jsonDecode(request.body), {'collapsed': true});
  });

  test('unauthorized channel fetch notifies the app controller', () async {
    final mock = RecordingMockClient((request) async {
      return http.Response('{"error":"unauthorized"}', 401);
    });
    var unauthorized = 0;
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      onUnauthorized: () async {
        unauthorized++;
      },
    );
    addTearDown(chat.dispose);

    await chat.start();

    expect(unauthorized, 1);
    expect(chat.channels, isEmpty);
  });

  test('launching from a notification opens its channel instead of the first', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts'),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c2/messages':
          return jsonResponse([messageJson(id: 9, channelId: 'c2', content: 'ping')]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier()..launchChannelId = 'c2';
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      notifications: notifier,
    );

    await chat.start();

    expect(chat.selected?.id, 'c2');
    expect(chat.messages.map((m) => m.id).toList(), ['9']);
    expect(notifier.cancelledChannels, contains('c2'));
  });

  test('tapping a notification while running opens its channel', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts'),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([]);
        case '/api/channels/c2/messages':
          return jsonResponse([messageJson(id: 9, channelId: 'c2', content: 'ping')]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
      notifications: notifier,
    );

    await chat.start();
    expect(chat.selected?.id, 'c1');

    notifier.taps.add('c2');
    await Future<void>.delayed(const Duration(milliseconds: 50));

    expect(chat.selected?.id, 'c2');
    expect(chat.messages.map((m) => m.id).toList(), ['9']);
  });

  test('selecting a channel marks it read on the server', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts'),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([messageJson(id: 1, content: 'first')]);
        case '/api/channels/c2/messages':
          return jsonResponse([messageJson(id: 2, channelId: 'c2', content: 'ops')]);
        case '/api/channels/c1/read':
        case '/api/channels/c2/read':
          return jsonResponse(null, status: 204);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);

    await chat.start();
    await Future<void>.delayed(Duration.zero);
    expect(
      mock.requests.where((r) => r.url.path == '/api/channels/c1/read' && r.method == 'POST'),
      hasLength(1),
    );

    await chat.selectChannel(chat.channels[1]);
    await Future<void>.delayed(Duration.zero);
    expect(
      mock.requests.where((r) => r.url.path == '/api/channels/c2/read' && r.method == 'POST'),
      hasLength(1),
    );
  });

}
