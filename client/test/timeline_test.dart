import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/realtime/sse.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/embed_card.dart';
import 'package:noticord_client/src/ui/message_tile.dart';
import 'package:noticord_client/src/ui/timeline.dart';

import 'support/fakes.dart';

void main() {
  testWidgets('Timeline stays at the bottom when an update grows a message', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 600);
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
            for (var i = 30; i >= 1; i--)
              messageJson(id: i, content: 'message $i'),
          ]);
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
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final scrollable = find.byType(Scrollable).first;
    final position = tester.state<ScrollableState>(scrollable).position;
    position.jumpTo(position.maxScrollExtent);
    await tester.pumpAndSettle();
    expect(position.maxScrollExtent - position.pixels, lessThan(120));

    // An update event replaces the last message with a much taller one
    // (this is what a component button press can trigger). The message
    // count and the last id do not change.
    final grown = Message.fromJson(
      messageJson(id: 30, content: List.filled(40, 'grown line').join('\n')),
    );
    events.add(
      RealtimeEvent(
        type: RealtimeEventType.update,
        channelId: 'c1',
        message: grown,
      ),
    );
    await tester.pumpAndSettle();

    expect(position.maxScrollExtent - position.pixels, lessThan(1));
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
}
