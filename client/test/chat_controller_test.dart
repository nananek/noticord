import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';
import 'package:noticord_client/src/realtime/sse.dart';

import 'support/fakes.dart';

Message _message(
  int id,
  String channelId,
  String content, {
  int editedAt = 0,
  String embeds = '[]',
  int createdAt = 1700000000,
  bool unread = false,
  bool awaiting = false,
  int readAt = 0,
}) {
  return Message.fromJson(
    messageJson(
      id: id,
      channelId: channelId,
      content: content,
      editedAt: editedAt,
      embeds: embeds,
      createdAt: createdAt,
      unread: unread,
      awaiting: awaiting,
      readAt: readAt,
    ),
  );
}

void main() {
  test('start loads channels, groups and mailbox-sorted messages', () async {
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
            messageJson(id: 1, content: 'first', createdAt: 100),
            messageJson(id: 2, content: 'second', createdAt: 200),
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
    expect(chat.messages.map((m) => m.id).toList(), ['2', '1']);
    expect(chat.ungroupedChannels.map((c) => c.id).toList(), ['c1']);
    expect(chat.sortedGroups.single.name, '運用');
    expect(chat.channelsInGroup('g1').single.name, 'alerts');
    final messagesRequest = mock.requests.firstWhere((r) => r.url.path == '/api/channels/c1/messages');
    expect(messagesRequest.url.queryParameters['limit'], '500');
    expect(notifier.shown, isEmpty);
  });

  test('messages sort awaiting, unread, then others newest first', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'read old', createdAt: 100),
            messageJson(id: 2, content: 'read new', createdAt: 600),
            messageJson(id: 3, content: 'unread old', createdAt: 200, unread: true),
            messageJson(id: 4, content: 'unread new', createdAt: 500, unread: true),
            messageJson(id: 5, content: 'await old', createdAt: 300, awaiting: true),
            messageJson(id: 6, content: 'await new', createdAt: 400, awaiting: true),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    await chat.start();

    expect(chat.messages.map((m) => m.id).toList(), ['6', '5', '4', '3', '2', '1']);
  });

  test('SSE message/read/update/delete events update list, counts and notifications', () async {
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
          return jsonResponse([
            messageJson(id: 1, content: 'first', createdAt: 100),
          ]);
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
        message: _message(3, 'c2', 'alert for ops', createdAt: 300, unread: true),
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
        message: _message(4, 'c1', 'live message', createdAt: 400, unread: true),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.map((m) => m.id).toList(), ['4', '1']);
    expect(chat.messages.first.content, 'live message');
    expect(chat.unreadFor(chat.channels[0]), 1);
    // 開いているチャンネル宛てはローカル通知を出さず、表示中の通知を閉じる。
    expect(notifier.shown, hasLength(1));
    expect(notifier.cancelledChannels, contains('c1'));

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.update,
        channelId: 'c1',
        message: _message(4, 'c1', 'edited message', createdAt: 400, editedAt: 1700000100),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.first.content, 'edited message');
    expect(chat.messages.first.editedAt, 1700000100);
    expect(notifier.shown, hasLength(1));

    events.add(
      const RealtimeEvent(type: RealtimeEventType.read, channelId: 'c1', readId: '4'),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.first.unread, isFalse);
    expect(chat.unreadFor(chat.channels[0]), 0);

    // 開いていないチャンネルの一括既読はカウントを 0 にする。
    events.add(
      const RealtimeEvent(type: RealtimeEventType.read, channelId: 'c2', readAll: true),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.unreadFor(chat.channels[1]), 0);

    events.add(
      const RealtimeEvent(type: RealtimeEventType.delete, channelId: 'c1', deletedId: '4'),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.map((m) => m.id).toList(), ['1']);
  });

  test('selecting an unread message marks it read and keeps it selected after re-sort', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general', unreadCount: 2)]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'older', createdAt: 100, unread: true),
            messageJson(id: 2, content: 'newer', createdAt: 200, unread: true),
          ]);
        case '/api/messages/2/read':
          return jsonResponse({'ok': true});
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);
    await chat.start();

    expect(chat.messages.map((m) => m.id).toList(), ['2', '1']);
    await chat.selectMessage('2');

    final request = mock.requests.singleWhere((r) => r.url.path == '/api/messages/2/read');
    expect(request.method, 'POST');
    expect(chat.selectedMessageId, '2');
    expect(chat.selectedMessage?.id, '2');
    expect(chat.selectedMessage?.unread, isFalse);
    expect(chat.selectedMessage?.readAt, greaterThan(0));
    // 既読になった 2 は未読の 1 の後へ移動するが、選択は外れない。
    expect(chat.messages.map((m) => m.id).toList(), ['1', '2']);
    expect(chat.messages.last.id, '2');
    expect(chat.unreadFor(chat.channels.first), 1);
  });

  test('previous/next message moves through mailbox order and stops at ends', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'one', createdAt: 100),
            messageJson(id: 2, content: 'two', createdAt: 200),
            messageJson(id: 3, content: 'three', createdAt: 300),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);
    await chat.start();
    expect(chat.messages.map((m) => m.id).toList(), ['3', '2', '1']);

    await chat.selectMessage(chat.messages.first);
    expect(chat.selectedMessage?.id, '3');
    expect(chat.hasPreviousMessage, isFalse);
    expect(chat.hasNextMessage, isTrue);

    await chat.selectNextMessage();
    expect(chat.selectedMessage?.id, '2');
    expect(chat.hasPreviousMessage, isTrue);
    expect(chat.hasNextMessage, isTrue);

    await chat.selectNextMessage();
    expect(chat.selectedMessage?.id, '1');
    expect(chat.hasNextMessage, isFalse);

    await chat.selectPreviousMessage();
    expect(chat.selectedMessage?.id, '2');
  });

  test('SSE read event and awaiting/delete updates reflect in counts and selection', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general', unreadCount: 2, awaitingCount: 1),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'question', createdAt: 100, awaiting: true),
            messageJson(id: 2, content: 'unread old', createdAt: 200, unread: true),
            messageJson(id: 3, content: 'unread new', createdAt: 300, unread: true),
          ]);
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
    expect(chat.messages.map((m) => m.id).toList(), ['1', '3', '2']);

    events.add(
      const RealtimeEvent(type: RealtimeEventType.read, channelId: 'c1', readId: '2'),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.unreadFor(chat.channels.first), 1);
    expect(chat.messages.map((m) => m.id).toList(), ['1', '3', '2']);

    await chat.selectMessage('1');
    events.add(
      RealtimeEvent(
        type: RealtimeEventType.update,
        channelId: 'c1',
        message: _message(1, 'c1', 'answered', createdAt: 100),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.awaitingFor(chat.channels.first), 0);
    expect(chat.selectedMessage?.content, 'answered');
    expect(chat.selectedMessage?.awaiting, isFalse);
    expect(chat.messages.map((m) => m.id).toList(), ['3', '2', '1']);

    events.add(
      const RealtimeEvent(type: RealtimeEventType.delete, channelId: 'c1', deletedId: '1'),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.map((m) => m.id).toList(), ['3', '2']);
    // 末尾の選択を消したので、隣の 2 が選択される。
    expect(chat.selectedMessageId, '2');
    expect(chat.selectedMessage?.id, '2');
  });

  test('selecting another channel loads its messages without clearing unread counts', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general'),
            channelJson(id: 'c2', name: 'alerts', groupId: 'g1', unreadCount: 1),
          ]);
        case '/api/groups':
          return jsonResponse([groupJson(id: 'g1', name: '運用')]);
        case '/api/channels/c1/messages':
          return jsonResponse([messageJson(id: 1, content: 'first')]);
        case '/api/channels/c2/messages':
          return jsonResponse([
            messageJson(id: 9, channelId: 'c2', content: 'ops', unread: true),
          ]);
        case '/api/channels/c1/dismiss':
        case '/api/channels/c2/dismiss':
          return jsonResponse(null, status: 204);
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
        message: _message(10, 'c2', 'ops 2', createdAt: 200, unread: true),
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.unreadFor(chat.channels[1]), 2);
    expect(chat.groupUnread(chat.groups.single), 2);

    await chat.selectChannel(chat.channels[1]);
    expect(chat.selected?.id, 'c2');
    expect(chat.unreadFor(chat.channels[1]), 2);
    expect(chat.messages.map((m) => m.id).toList(), ['9']);
    expect(
      mock.requests.where((r) => r.url.path == '/api/channels/c2/read'),
      isEmpty,
    );
    await Future<void>.delayed(Duration.zero);
    expect(
      mock.requests.where((r) => r.url.path == '/api/channels/c2/dismiss' && r.method == 'POST'),
      hasLength(1),
    );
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
    expect(await chat.interact('9', 'ack:1'), 'ボットが接続していません');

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

  test('launching from a notification opens and selects its message', () async {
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
          return jsonResponse([
            messageJson(id: 8, channelId: 'c2', content: 'older', createdAt: 100),
            messageJson(
              id: 9,
              channelId: 'c2',
              content: 'target',
              createdAt: 200,
              unread: true,
            ),
          ]);
        case '/api/messages/9/read':
          return jsonResponse({'ok': true});
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier()
      ..launchTarget = const NotificationTarget(
        channelId: 'c2',
        messageId: '9',
      );
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
      notifications: notifier,
    );
    addTearDown(chat.dispose);

    await chat.start();

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, '9');
    expect(chat.selectedMessage?.content, 'target');
    expect(chat.selectedMessage?.unread, isFalse);
    expect(chat.detailOpenRevision, 1);
    expect(
      mock.requests.any((r) => r.url.path == '/api/messages/9/read'),
      isTrue,
    );
    expect(notifier.cancelledChannels, contains('c2'));
  });

  test('tapping a notification selects its message while running', () async {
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
          return jsonResponse([messageJson(id: 1, content: 'one')]);
        case '/api/channels/c2/messages':
          return jsonResponse([
            messageJson(id: 7, channelId: 'c2', content: 'first', createdAt: 100),
            messageJson(id: 9, channelId: 'c2', content: 'ping', createdAt: 200),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
      notifications: notifier,
    );
    addTearDown(chat.dispose);
    await chat.start();

    notifier.emitTapTarget(
      const NotificationTarget(channelId: 'c2', messageId: '9'),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, '9');
    expect(chat.detailOpenRevision, 1);
  });

  test('notification with missing message falls back to opening channel', () async {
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
          return jsonResponse([messageJson(id: 1, content: 'one')]);
        case '/api/channels/c2/messages':
          return jsonResponse([messageJson(id: 7, channelId: 'c2')]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
      notifications: notifier,
    );
    addTearDown(chat.dispose);
    await chat.start();

    await chat.openChannel('c2', messageId: 'missing');

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, isNull);
    expect(chat.detailOpenRevision, 0);
  });

  test('notification without message id clears selected message in same channel', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'selected', unread: false),
            messageJson(id: 2, content: 'other', unread: false),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
      notifications: notifier,
    );
    addTearDown(chat.dispose);
    await chat.start();
    await chat.selectMessage('1');
    expect(chat.selectedMessageId, '1');

    notifier.emitTapTarget(const NotificationTarget(channelId: 'c1'));
    await Future<void>.delayed(const Duration(milliseconds: 50));

    expect(chat.selected?.id, 'c1');
    expect(chat.selectedMessageId, isNull);
    expect(chat.selectedMessage, isNull);
    expect(chat.detailOpenRevision, 0);
  });

  test('unknown notification message id clears selection and opens no detail', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'selected', unread: false),
            messageJson(id: 2, content: 'other', unread: false),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier();
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
      notifications: notifier,
    );
    addTearDown(chat.dispose);
    await chat.start();
    await chat.selectMessage('1');

    notifier.emitTapTarget(
      const NotificationTarget(channelId: 'c1', messageId: 'missing'),
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));

    expect(chat.selected?.id, 'c1');
    expect(chat.selectedMessageId, isNull);
    expect(chat.selectedMessage, isNull);
    expect(chat.detailOpenRevision, 0);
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

  test('markUnread, markRead and deleteMessage update local list and call APIs', () async {
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'older', createdAt: 100),
            messageJson(id: 2, content: 'newer', createdAt: 200),
          ]);
        case '/api/messages/1/unread':
          return jsonResponse({'ok': true});
        case '/api/messages/1/read':
          return jsonResponse({'ok': true});
        case '/api/messages/1':
        case '/api/messages/2':
          return jsonResponse({'ok': true});
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);
    await chat.start();

    expect(chat.messages.map((m) => m.id).toList(), ['2', '1']);
    await chat.markUnread('1');
    expect(chat.messages.first.id, '1');
    expect(chat.messages.first.unread, isTrue);
    expect(chat.unreadFor(chat.channels.first), 1);
    expect(
      mock.requests.any((r) => r.method == 'POST' && r.url.path == '/api/messages/1/unread'),
      isTrue,
    );

    await chat.markRead('1');
    expect(chat.messages.map((m) => m.id).toList(), ['2', '1']);
    expect(chat.unreadFor(chat.channels.first), 0);

    await chat.selectMessage('1');
    await chat.deleteMessage('1');
    expect(chat.messages.map((m) => m.id).toList(), ['2']);
    expect(chat.selectedMessageId, '2');
    await chat.deleteMessage('2');
    expect(chat.messages, isEmpty);
    expect(chat.selectedMessageId, isNull);
    expect(
      mock.requests.any((r) => r.method == 'DELETE' && r.url.path == '/api/messages/1'),
      isTrue,
    );
  });

  test('archiveRead calls archive endpoint and reloads the open channel', () async {
    var archived = false;
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse(
            archived
                ? [messageJson(id: 2, content: 'unread', createdAt: 200, unread: true)]
                : [
                    messageJson(id: 1, content: 'read', createdAt: 100),
                    messageJson(id: 2, content: 'unread', createdAt: 200, unread: true),
                  ],
          );
        case '/api/channels/c1/archive':
          archived = true;
          return jsonResponse({'deleted': 1});
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(baseUrl: 'https://noticord.example', token: 't', httpClient: mock.client),
    );
    addTearDown(chat.dispose);
    await chat.start();
    expect(chat.messages, hasLength(2));

    final deleted = await chat.archiveRead('c1');

    expect(deleted, 1);
    expect(chat.messages.map((m) => m.id).toList(), ['2']);
    expect(
      mock.requests.any((r) => r.method == 'POST' && r.url.path == '/api/channels/c1/archive'),
      isTrue,
    );
  });

  test('SSE read unread and bulk delete events update state', () async {
    var bulkReload = false;
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general', unreadCount: 0)]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse(
            bulkReload
                ? [messageJson(id: 2, content: 'remaining', createdAt: 200, unread: true)]
                : [
                    messageJson(id: 1, content: 'one', createdAt: 100),
                    messageJson(id: 2, content: 'two', createdAt: 200),
                  ],
          );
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
      const RealtimeEvent(
        type: RealtimeEventType.read,
        channelId: 'c1',
        readId: '1',
        readUnread: true,
      ),
    );
    await Future<void>.delayed(Duration.zero);
    expect(chat.messages.first.id, '1');
    expect(chat.messages.first.unread, isTrue);
    expect(chat.unreadFor(chat.channels.first), 1);

    bulkReload = true;
    events.add(
      const RealtimeEvent(
        type: RealtimeEventType.delete,
        channelId: 'c1',
        bulkDelete: true,
      ),
    );
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(chat.messages.map((m) => m.id).toList(), ['2']);
  });

}
