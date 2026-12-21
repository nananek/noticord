import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/chat/chat_controller.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/realtime/sse.dart';

import 'support/fakes.dart';

Message _message(int id, String channelId, String content) {
  return Message.fromJson(
    messageJson(id: id, channelId: channelId, content: content),
  );
}

void main() {
  group('suspend and resume', () {
    test('resume refetches messages and reconnects with a fresh stream',
        () async {
      var messageFetches = 0;
      final mock = RecordingMockClient((request) async {
        switch (request.url.path) {
          case '/api/channels':
            return jsonResponse([channelJson(id: 'c1', name: 'general')]);
          case '/api/groups':
            return jsonResponse([]);
          case '/api/channels/c1/messages':
            messageFetches++;
            if (messageFetches == 1) {
              return jsonResponse([messageJson(id: 1, content: 'first')]);
            }
            return jsonResponse([
              messageJson(id: 2, content: 'while away'),
              messageJson(id: 1, content: 'first'),
            ]);
          default:
            return jsonResponse({'error': 'not found'}, status: 404);
        }
      });
      final controllers = <StreamController<RealtimeEvent>>[];
      final chat = ChatController(
        api: ApiClient(
          baseUrl: 'https://noticord.example',
          token: 't',
          httpClient: mock.client,
        ),
        notifications: FakeNotifier(),
        eventStreamFactory: () {
          final controller = StreamController<RealtimeEvent>();
          controllers.add(controller);
          return controller.stream;
        },
      );
      addTearDown(() async {
        chat.dispose();
        for (final controller in controllers) {
          await controller.close();
        }
      });

      await chat.start();
      expect(controllers, hasLength(1));
      expect(chat.messages.map((m) => m.id), ['1']);

      chat.suspendEvents();
      controllers[0].add(
        RealtimeEvent(
          type: RealtimeEventType.message,
          channelId: 'c1',
          message: _message(9, 'c1', 'must not arrive'),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(chat.messages.map((m) => m.id), ['1']);

      await chat.resumeEvents();
      expect(controllers, hasLength(2));
      expect(chat.messages.map((m) => m.id), ['1', '2']);

      controllers[1].add(
        RealtimeEvent(
          type: RealtimeEventType.message,
          channelId: 'c1',
          message: _message(3, 'c1', 'after resume'),
        ),
      );
      await Future<void>.delayed(Duration.zero);
      expect(chat.messages.map((m) => m.id), ['1', '2', '3']);
    });

    test('resume without a preceding suspend is a no-op', () async {
      final mock = RecordingMockClient((request) async {
        switch (request.url.path) {
          case '/api/channels':
            return jsonResponse([channelJson(id: 'c1', name: 'general')]);
          case '/api/groups':
            return jsonResponse([]);
          case '/api/channels/c1/messages':
            return jsonResponse([messageJson(id: 1, content: 'first')]);
          default:
            return jsonResponse({'error': 'not found'}, status: 404);
        }
      });
      var factoryCalls = 0;
      final chat = ChatController(
        api: ApiClient(
          baseUrl: 'https://noticord.example',
          token: 't',
          httpClient: mock.client,
        ),
        notifications: FakeNotifier(),
        eventStreamFactory: () {
          factoryCalls++;
          return const Stream<RealtimeEvent>.empty();
        },
      );
      addTearDown(chat.dispose);

      await chat.start();
      expect(factoryCalls, 1);
      await chat.resumeEvents();
      expect(factoryCalls, 1);
    });

    test('suspend during resume keeps the stream disconnected', () async {
      final gate = Completer<void>();
      var channelFetches = 0;
      final mock = RecordingMockClient((request) async {
        switch (request.url.path) {
          case '/api/channels':
            channelFetches++;
            if (channelFetches > 1) await gate.future;
            return jsonResponse([channelJson(id: 'c1', name: 'general')]);
          case '/api/groups':
            return jsonResponse([]);
          case '/api/channels/c1/messages':
            return jsonResponse([messageJson(id: 1, content: 'first')]);
          default:
            return jsonResponse({'error': 'not found'}, status: 404);
        }
      });
      var factoryCalls = 0;
      final chat = ChatController(
        api: ApiClient(
          baseUrl: 'https://noticord.example',
          token: 't',
          httpClient: mock.client,
        ),
        notifications: FakeNotifier(),
        eventStreamFactory: () {
          factoryCalls++;
          return const Stream<RealtimeEvent>.empty();
        },
      );
      addTearDown(chat.dispose);

      await chat.start();
      expect(factoryCalls, 1);

      chat.suspendEvents();
      final resume = chat.resumeEvents();
      chat.suspendEvents();
      gate.complete();
      await resume;
      expect(factoryCalls, 1);
    });
  });
}
