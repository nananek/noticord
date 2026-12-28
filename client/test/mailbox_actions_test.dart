import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/realtime/sse.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/channel_sidebar.dart';
import 'package:noticord_client/src/ui/timeline.dart';

import 'support/fakes.dart';

void main() {
  testWidgets('message long-press menu marks unread/read and deletes with confirm', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general', unreadCount: 0),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'first', createdAt: 100),
            messageJson(id: 2, content: 'second', createdAt: 200),
          ]);
        case '/api/messages/1/unread':
        case '/api/messages/1/read':
          return jsonResponse({'ok': true});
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

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: Timeline(
            chat: chat,
            onInteract: (_, _, _) async {},
            onOpenUrl: (_) async {},
            wide: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    // 未読にする
    await tester.longPress(find.byKey(const ValueKey('mail-row-1')));
    await tester.pumpAndSettle();
    expect(find.text('既読にする'), findsOneWidget);
    expect(find.text('未読にする'), findsOneWidget);
    expect(find.text('削除'), findsOneWidget);
    await tester.tap(find.text('未読にする'));
    await tester.pumpAndSettle();
    expect(chat.messages.first.id, '1');
    expect(chat.messages.first.unread, isTrue);
    expect(chat.unreadFor(chat.channels.first), 1);
    expect(
      mock.requests.any((r) => r.method == 'POST' && r.url.path == '/api/messages/1/unread'),
      isTrue,
    );

    // 既読にする
    await tester.longPress(find.byKey(const ValueKey('mail-row-1')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('既読にする'));
    await tester.pumpAndSettle();
    expect(chat.messages.last.id, '1');
    expect(chat.messages.last.unread, isFalse);
    expect(chat.unreadFor(chat.channels.first), 0);
    expect(
      mock.requests.any((r) => r.method == 'POST' && r.url.path == '/api/messages/1/read'),
      isTrue,
    );

    // 削除（確認ダイアログ）
    await tester.longPress(find.byKey(const ValueKey('mail-row-2')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('削除'));
    await tester.pumpAndSettle();
    expect(find.text('メッセージを削除'), findsOneWidget);
    await tester.tap(find.widgetWithText(TextButton, '削除'));
    await tester.pumpAndSettle();
    expect(chat.messages.map((m) => m.id).toList(), ['1']);
    expect(
      mock.requests.any((r) => r.method == 'DELETE' && r.url.path == '/api/messages/2'),
      isTrue,
    );
  });

  testWidgets('wide splitter changes list height and resets on double tap', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([channelJson(id: 'c1', name: 'general')]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'first', createdAt: 100),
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

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: Timeline(
            chat: chat,
            onInteract: (_, _, _) async {},
            onOpenUrl: (_) async {},
            wide: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final splitter = find.byKey(const ValueKey('mailbox-splitter'));
    expect(splitter, findsOneWidget);
    final before = tester.getTopLeft(splitter).dy;
    await tester.drag(splitter, const Offset(0, 100));
    await tester.pumpAndSettle();
    final dragged = tester.getTopLeft(splitter).dy;
    expect(dragged, greaterThan(before + 40));

    await tester.tap(splitter);
    await tester.pump(const Duration(milliseconds: 50));
    await tester.tap(splitter);
    await tester.pumpAndSettle();
    expect(tester.getTopLeft(splitter).dy, lessThan(dragged - 20));
  });

  testWidgets('narrow layout hides the splitter and channel long-press archives read', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    final events = StreamController<RealtimeEvent>();
    var archived = false;
    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general', unreadCount: archived ? 0 : 1),
          ]);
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
      eventStreamFactory: () => events.stream,
    );
    addTearDown(() async {
      chat.dispose();
      await events.close();
    });
    await chat.start();

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: Timeline(
            chat: chat,
            onInteract: (_, _, _) async {},
            onOpenUrl: (_) async {},
            wide: false,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('mailbox-splitter')), findsNothing);

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: SizedBox(
            width: 300,
            child: ChannelSidebar(
              chat: chat,
              baseUrl: 'https://noticord.example',
              onLogout: () {},
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.longPress(find.byKey(const ValueKey('channel-tile-c1')));
    await tester.pumpAndSettle();
    expect(find.text('既読を一括削除'), findsOneWidget);
    await tester.tap(find.text('既読を一括削除'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextButton, '削除'), findsOneWidget);
    await tester.tap(find.widgetWithText(TextButton, '削除'));
    await tester.pumpAndSettle();

    expect(
      mock.requests.any((r) => r.method == 'POST' && r.url.path == '/api/channels/c1/archive'),
      isTrue,
    );
    expect(chat.messages.map((m) => m.id).toList(), ['2']);
    expect(find.text('既読メッセージを 1 件削除しました'), findsOneWidget);
  });
}
