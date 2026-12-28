import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/app_controller.dart';
import 'package:noticord_client/src/auth/auth_repository.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/realtime/sse.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/channel_sidebar.dart';
import 'package:noticord_client/src/ui/connect_page.dart';
import 'package:noticord_client/src/ui/message_tile.dart';

import 'support/fakes.dart';

AppController _controller(_FakeHttp http) {
  final store = InMemorySessionStore();
  final browser = FakeBrowser();
  return AppController(
    auth: AuthRepository(store: store, browser: browser, httpClient: http.client),
    notifications: FakeNotifier(),
    browser: browser,
    createApi: (session) => ApiClient(
      baseUrl: session.baseUrl,
      token: session.token,
      httpClient: http.client,
    ),
    createEvents: (session, api) => const Stream<RealtimeEvent>.empty(),
  );
}

class _FakeHttp {
  late final RecordingMockClient _mock = RecordingMockClient((request) async {
    return jsonResponse({'error': 'not found'}, status: 404);
  });

  http.Client get client => _mock.client;
}

void main() {
  testWidgets('ConnectPage shows an error for an invalid URL', (tester) async {
    final controller = _controller(_FakeHttp());
    addTearDown(controller.dispose);

    await tester.pumpWidget(MaterialApp(
      theme: buildNoticordTheme(),
      home: ConnectPage(controller: controller),
    ));

    expect(find.text('noticord'), findsOneWidget);
    expect(find.text('ログイン'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'not-a-url');
    await tester.tap(find.text('ログイン'));
    await tester.pumpAndSettle();

    expect(find.textContaining('http:// または https://'), findsOneWidget);
    expect(controller.phase, AppPhase.connect);
  });

  testWidgets('MessageTile renders content, embed title/description and buttons', (tester) async {
    final message = Message.fromJson({
      'id': 1,
      'channel_id': 'c1',
      'username': 'alertbot',
      'content': 'Disk alert',
      'embeds':
          '[{"title":"Disk usage 92%","description":"host-1 /var is almost full"}]',
      'components':
          '[{"type":1,"components":[{"type":2,"style":1,"label":"Ack","custom_id":"ack:1"}]}]',
      'created_at': 1700000000,
    });
    String? interactedMessage;
    String? interactedCustomId;
    List<String>? interactedValues;

    await tester.pumpWidget(MaterialApp(
      theme: buildNoticordTheme(),
      home: Scaffold(
        body: MessageTile(
          message: message,
          onInteract: (messageId, customId, values) async {
            interactedMessage = messageId;
            interactedCustomId = customId;
            interactedValues = values;
          },
          onOpenUrl: (_) async {},
        ),
      ),
    ));

    expect(find.text('alertbot'), findsOneWidget);
    expect(find.text('Disk alert'), findsOneWidget);
    expect(find.text('Disk usage 92%'), findsOneWidget);
    expect(find.text('host-1 /var is almost full'), findsOneWidget);
    expect(find.text(formatMessageTime(1700000000)), findsOneWidget);

    await tester.tap(find.text('Ack'));
    await tester.pumpAndSettle();
    expect(interactedMessage, '1');
    expect(interactedCustomId, 'ack:1');
    expect(interactedValues, isEmpty);
  });

  testWidgets('ChannelSidebar renders groups, unread badges and selected channel', (tester) async {
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: _FakeHttp().client,
      ),
    );
    addTearDown(chat.dispose);
    chat.channels = [
      Channel.fromJson(channelJson(id: 'c1', name: 'general')),
      Channel.fromJson(
        channelJson(id: 'c2', name: 'alerts', groupId: 'g1', unreadCount: 100, awaitingCount: 20),
      ),
      Channel.fromJson(channelJson(id: 'c3', name: 'muted', groupId: 'g1', notify: false)),
    ];
    chat.groups = [
      ChannelGroup.fromJson(groupJson(id: 'g1', name: '運用', collapsed: true)),
    ];
    chat.selected = chat.channels.first;

    await tester.pumpWidget(MaterialApp(
      theme: buildNoticordTheme(),
      home: Scaffold(
        body: SizedBox(
          width: 320,
          height: 700,
          child: ChannelSidebar(
            chat: chat,
            baseUrl: 'https://noticord.example',
            onLogout: () {},
          ),
        ),
      ),
    ));

    expect(find.text('general'), findsOneWidget);
    expect(find.text('運用'), findsOneWidget);
    // Group is collapsed, so its channels are hidden and the unread total
    // is shown on the group header.
    expect(find.text('alerts'), findsNothing);
    expect(find.text('120'), findsNothing);
    expect(find.text('99+'), findsOneWidget);
    expect(find.text('https://noticord.example'), findsOneWidget);
    expect(find.byTooltip('ログアウト'), findsOneWidget);
    expect(find.byIcon(Icons.logout), findsOneWidget);
  });

  testWidgets('ChannelSidebar shows unread count on channel rows and honors badge setting', (tester) async {
    final chat = ChatController(
      api: ApiClient(
        baseUrl: 'https://noticord.example',
        token: 't',
        httpClient: _FakeHttp().client,
      ),
    );
    addTearDown(chat.dispose);
    chat.channels = [
      Channel.fromJson(channelJson(id: 'c1', name: 'general', unreadCount: 3)),
      Channel.fromJson(channelJson(id: 'c2', name: 'alerts', unreadCount: 2, awaitingCount: 2)),
      Channel.fromJson(channelJson(id: 'c3', name: 'silent', badge: false, unreadCount: 5)),
    ];
    chat.selected = chat.channels.first;

    final semantics = tester.ensureSemantics();
    try {
      await tester.pumpWidget(MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: SizedBox(
            width: 320,
            height: 700,
            child: ChannelSidebar(
              chat: chat,
              baseUrl: 'https://noticord.example',
              onLogout: () {},
            ),
          ),
        ),
      ));

      expect(find.text('3'), findsOneWidget);
      expect(find.text('4'), findsOneWidget);
      expect(find.bySemanticsLabel(RegExp('未読 2 件・未対応 2 件')), findsOneWidget);
      // badge=OFF のチャンネルは未読件数を表示しない。
      expect(find.text('5'), findsNothing);
    } finally {
      semantics.dispose();
    }
  });

}
