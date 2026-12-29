import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';
import 'package:noticord_client/src/realtime/sse.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/embed_card.dart';
import 'package:noticord_client/src/ui/message_tile.dart';
import 'package:noticord_client/src/ui/timeline.dart';

import 'support/fakes.dart';

void main() {
  testWidgets('wide layout shows mailbox list and detail with prev/next and read', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    final mock = RecordingMockClient((request) async {
      switch (request.url.path) {
        case '/api/channels':
          return jsonResponse([
            channelJson(id: 'c1', name: 'general', unreadCount: 1, awaitingCount: 1),
          ]);
        case '/api/groups':
          return jsonResponse([]);
        case '/api/channels/c1/messages':
          return jsonResponse([
            messageJson(id: 1, content: 'read body', createdAt: 300),
            messageJson(id: 2, content: 'unread body', createdAt: 100, unread: true),
            messageJson(id: 3, content: 'question body', createdAt: 150, awaiting: true),
          ]);
        case '/api/messages/2/read':
          return jsonResponse({'ok': true});
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final events = StreamController<RealtimeEvent>();
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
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
            wide: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(chat.messages.map((m) => m.id).toList(), ['3', '2', '1']);
    final awaitingY = tester.getTopLeft(find.byKey(const ValueKey('mail-row-3'))).dy;
    final unreadY = tester.getTopLeft(find.byKey(const ValueKey('mail-row-2'))).dy;
    final otherY = tester.getTopLeft(find.byKey(const ValueKey('mail-row-1'))).dy;
    expect(awaitingY, lessThan(unreadY));
    expect(unreadY, lessThan(otherY));
    expect(find.text('未対応'), findsOneWidget);
    expect(find.text('メッセージを選択してください'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('mail-row-2')));
    await tester.pumpAndSettle();

    expect(
      mock.requests.where((r) => r.url.path == '/api/messages/2/read'),
      hasLength(1),
    );
    expect(chat.selectedMessageId, '2');
    expect(chat.selectedMessage?.unread, isFalse);
    expect(chat.unreadFor(chat.channels.first), 0);
    // 既読化で末尾へ移動しても選択は維持される。
    expect(chat.messages.map((m) => m.id).toList(), ['3', '1', '2']);
    expect(
      tester.getTopLeft(find.byKey(const ValueKey('mail-row-2'))).dy,
      greaterThan(tester.getTopLeft(find.byKey(const ValueKey('mail-row-1'))).dy),
    );
    expect(find.text('3 / 3'), findsOneWidget);
    final prev = find.widgetWithText(TextButton, '前');
    final next = find.widgetWithText(TextButton, '次');
    expect(tester.widget<TextButton>(prev).onPressed, isNotNull);
    expect(tester.widget<TextButton>(next).onPressed, isNull);

    await tester.tap(prev);
    await tester.pumpAndSettle();
    expect(chat.selectedMessageId, '1');
    expect(find.text('2 / 3'), findsOneWidget);

    await tester.tap(find.widgetWithText(TextButton, '前'));
    await tester.pumpAndSettle();
    expect(chat.selectedMessageId, '3');
    expect(find.text('1 / 3'), findsOneWidget);
    expect(tester.widget<TextButton>(find.widgetWithText(TextButton, '前')).onPressed, isNull);

    events.add(
      RealtimeEvent(
        type: RealtimeEventType.update,
        channelId: 'c1',
        message: Message.fromJson(
          messageJson(id: 3, content: 'edited question', createdAt: 150),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(chat.selectedMessage?.content, 'edited question');
    expect(find.text('edited question'), findsWidgets);
  });

  testWidgets('narrow layout opens detail page and back returns to the list', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 700);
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
            messageJson(id: 1, content: 'older', createdAt: 100),
            messageJson(id: 2, content: 'newer', createdAt: 200),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: mock.client,
      ),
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
            wide: false,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('newer'), findsOneWidget);
    expect(find.text('older'), findsOneWidget);
    expect(find.text('メッセージを選択してください'), findsNothing);

    await tester.tap(find.byKey(const ValueKey('mail-row-2')));
    await tester.pumpAndSettle();

    expect(find.byType(MessageDetailPage), findsOneWidget);
    expect(chat.selectedMessageId, '2');
    expect(find.text('newer'), findsOneWidget);
    final prev = find.widgetWithText(TextButton, '前');
    final next = find.widgetWithText(TextButton, '次');
    expect(tester.widget<TextButton>(prev).onPressed, isNull);
    expect(tester.widget<TextButton>(next).onPressed, isNotNull);

    await tester.tap(next);
    await tester.pumpAndSettle();
    expect(chat.selectedMessageId, '1');
    expect(find.text('older'), findsOneWidget);

    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(MessageDetailPage), findsNothing);
    expect(find.text('newer'), findsOneWidget);
    expect(find.text('older'), findsOneWidget);
  });

  testWidgets('MessageTile keeps embed cards clear of the avatar', (
    tester,
  ) async {
    final message = Message.fromJson({
      'id': 1,
      'channel_id': 'c1',
      'username': 'alertbot',
      'content': 'Disk alert',
      'embeds': '[{"title":"Disk usage 92%","description":"host-1 /var is almost full"}]',
      'created_at': 1700000000,
    });

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: MessageTile(
            message: message,
            onInteract: (_, _, _) async {},
            onOpenUrl: (_) async {},
          ),
        ),
      ),
    );

    final avatarLeft = tester.getTopLeft(find.byType(CircleAvatar)).dx;
    final embedLeft = tester.getTopLeft(find.byType(EmbedCard)).dx;
    expect(embedLeft - avatarLeft, greaterThanOrEqualTo(56));
  });

  testWidgets('notification launch opens target message detail on narrow screen', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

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
            messageJson(id: 1, channelId: 'c2', content: 'older', createdAt: 100),
            messageJson(id: 2, channelId: 'c2', content: 'target body', createdAt: 200),
          ]);
        default:
          return jsonResponse({'error': 'not found'}, status: 404);
      }
    });
    final notifier = FakeNotifier()
      ..launchTarget = const NotificationTarget(channelId: 'c2', messageId: '2');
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

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, '2');
    expect(find.byType(MessageDetailPage), findsOneWidget);
    expect(find.text('target body'), findsWidgets);
  });

  testWidgets('notification tap opens target message detail while running', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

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
          return jsonResponse([messageJson(id: 10, content: 'home')]);
        case '/api/channels/c2/messages':
          return jsonResponse([
            messageJson(id: 2, channelId: 'c2', content: 'tap target'),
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

    notifier.emitTapTarget(
      const NotificationTarget(channelId: 'c2', messageId: '2'),
    );
    await tester.pumpAndSettle();

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, '2');
    expect(find.byType(MessageDetailPage), findsOneWidget);
    expect(find.text('tap target'), findsWidgets);
  });

  testWidgets('wide notification tap shows target message in detail pane', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1000, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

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
          return jsonResponse([messageJson(id: 10, content: 'home')]);
        case '/api/channels/c2/messages':
          return jsonResponse([
            messageJson(id: 2, channelId: 'c2', content: 'wide target'),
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

    notifier.emitTapTarget(
      const NotificationTarget(channelId: 'c2', messageId: '2'),
    );
    await tester.pumpAndSettle();

    expect(chat.selected?.id, 'c2');
    expect(chat.selectedMessageId, '2');
    expect(find.byType(MessageDetailPage), findsNothing);
    expect(find.byKey(const ValueKey('message-detail-2')), findsOneWidget);
    expect(find.text('wide target'), findsWidgets);
  });

  testWidgets('unknown notification message clears selection without detail', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 700);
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

    notifier.emitTapTarget(
      const NotificationTarget(channelId: 'c1', messageId: 'missing'),
    );
    await tester.pumpAndSettle();

    expect(chat.selectedMessageId, isNull);
    expect(chat.detailOpenRevision, 0);
    expect(find.byType(MessageDetailPage), findsNothing);
  });
}
