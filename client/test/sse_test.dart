import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/realtime/realtime_client.dart';
import 'package:noticord_client/src/realtime/sse.dart';

class _ScriptedClient extends http.BaseClient {
  _ScriptedClient(this.script);

  final List<http.StreamedResponse Function()> script;
  int requestCount = 0;
  final List<http.BaseRequest> requests = [];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requests.add(request);
    final index = requestCount < script.length ? requestCount : script.length - 1;
    requestCount++;
    return script[index]();
  }
}

http.StreamedResponse _sseResponse(List<String> chunks, {int status = 200}) {
  return http.StreamedResponse(
    Stream<List<int>>.fromIterable(chunks.map(utf8.encode)),
    status,
    headers: {'content-type': 'text/event-stream'},
  );
}

void main() {
  group('SseDecoder', () {
    test('parses events split across chunks and ignores comments', () {
      final decoder = SseDecoder();
      final first = decoder.add('event: ready\ndata: {}\n\n: keepalive\n\n');
      expect(first, hasLength(1));
      expect(first.single.event, 'ready');
      expect(first.single.data, '{}');

      final second = decoder.add('data: {"type":"message","channel_id":"c1",');
      expect(second, isEmpty);
      final third = decoder.add('"data":{"id":1,"channel_id":"c1","content":"hi","created_at":1}}\n\n');
      expect(third, hasLength(1));
      expect(third.single.event, isNull);
      final decoded = jsonDecode(third.single.data) as Map<String, dynamic>;
      expect(decoded['type'], 'message');
    });

    test('supports CRLF and multi-line data fields', () {
      final decoder = SseDecoder();
      final events = decoder.add('event: note\r\ndata: line1\r\ndata: line2\r\n\r\n');
      expect(events, hasLength(1));
      expect(events.single.event, 'note');
      expect(events.single.data, 'line1\nline2');
    });
  });

  group('RealtimeEvent.parse', () {
    test('parses message, update and delete payloads', () {
      final message = RealtimeEvent.parse(
        const SseEvent(
          data: '{"type":"message","channel_id":"c1","data":{"id":7,"channel_id":"c1","username":"bot","content":"hi","embeds":"[]","components":"[]","created_at":1700000000}}',
        ),
      );
      expect(message?.type, RealtimeEventType.message);
      expect(message?.channelId, 'c1');
      expect(message?.message?.id, '7');
      expect(message?.message?.content, 'hi');

      final update = RealtimeEvent.parse(
        const SseEvent(
          data: '{"type":"update","channel_id":"c1","data":{"id":7,"channel_id":"c1","content":"edited","created_at":1700000000,"edited_at":1700000010}}',
        ),
      );
      expect(update?.type, RealtimeEventType.update);
      expect(update?.message?.editedAt, 1700000010);

      final deleted = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"delete","channel_id":"c1","data":{"id":"7"}}'),
      );
      expect(deleted?.type, RealtimeEventType.delete);
      expect(deleted?.deletedId, '7');

      final readOne = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"read","channel_id":"c1","data":{"id":"7"}}'),
      );
      expect(readOne?.type, RealtimeEventType.read);
      expect(readOne?.channelId, 'c1');
      expect(readOne?.readId, '7');
      expect(readOne?.readAll, isFalse);

      final readAll = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"read","channel_id":"c1","data":{"all":true}}'),
      );
      expect(readAll?.type, RealtimeEventType.read);
      expect(readAll?.readAll, isTrue);
      expect(readAll?.readId, isNull);

      final readUnread = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"read","channel_id":"c1","data":{"id":"7","unread":true}}'),
      );
      expect(readUnread?.type, RealtimeEventType.read);
      expect(readUnread?.readId, '7');
      expect(readUnread?.readUnread, isTrue);

      final readMarked = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"read","channel_id":"c1","data":{"id":"7","unread":false}}'),
      );
      expect(readMarked?.readUnread, isFalse);

      final bulk = RealtimeEvent.parse(
        const SseEvent(data: '{"type":"delete","channel_id":"c1","data":{"bulk":true}}'),
      );
      expect(bulk?.type, RealtimeEventType.delete);
      expect(bulk?.bulkDelete, isTrue);
      expect(bulk?.deletedId, isNull);
    });

    test('ignores ready markers, unknown types and malformed payloads', () {
      expect(RealtimeEvent.parse(const SseEvent(event: 'ready', data: '{}')), isNull);
      expect(RealtimeEvent.parse(const SseEvent(data: '{"type":"unknown","channel_id":"c1"}')), isNull);
      expect(RealtimeEvent.parse(const SseEvent(data: 'not json')), isNull);
      expect(RealtimeEvent.parse(const SseEvent(data: '{"type":"message","data":{}}')), isNull);
    });
  });

  group('RealtimeClient', () {
    test('connects to /api/events with bearer auth and emits parsed events', () async {
      final client = _ScriptedClient([
        () => _sseResponse([
          'event: ready\ndata: {}\n\n',
          'data: {"type":"message","channel_id":"c1","data":{"id":1,"channel_id":"c1","content":"hello","created_at":1}}\n\n',
        ]),
      ]);
      final realtime = RealtimeClient(
        httpClient: client,
        uri: Uri.parse('https://noticord.example/api/events'),
        token: 'device-token',
        initialRetryDelay: const Duration(seconds: 5),
      );

      final events = <RealtimeEvent>[];
      final sub = realtime.connect().listen(events.add);
      await Future<void>.delayed(const Duration(milliseconds: 50));
      await sub.cancel();

      expect(client.requests, isNotEmpty);
      final request = client.requests.first;
      expect(request.url.toString(), 'https://noticord.example/api/events');
      expect(request.headers['Authorization'], 'Bearer device-token');
      expect(request.headers['Accept'], 'text/event-stream');
      expect(events, hasLength(1));
      expect(events.single.type, RealtimeEventType.message);
      expect(events.single.message?.content, 'hello');
    });

    test('reconnects after a failed response with backoff and then delivers events', () async {
      final client = _ScriptedClient([
        () => http.StreamedResponse(const Stream<List<int>>.empty(), 500),
        () => _sseResponse([
          'data: {"type":"message","channel_id":"c1","data":{"id":2,"channel_id":"c1","content":"after retry","created_at":2}}\n\n',
        ]),
        () => http.StreamedResponse(const Stream<List<int>>.empty(), 401),
      ]);
      final realtime = RealtimeClient(
        httpClient: client,
        uri: Uri.parse('https://noticord.example/api/events'),
        token: 'device-token',
        initialRetryDelay: const Duration(milliseconds: 20),
        maxRetryDelay: const Duration(milliseconds: 80),
      );

      final events = <RealtimeEvent>[];
      final errorCompleter = Completer<Object>();
      final doneCompleter = Completer<void>();
      final sub = realtime.connect().listen(
        events.add,
        onError: (Object error) {
          if (!errorCompleter.isCompleted) errorCompleter.complete(error);
        },
        onDone: () {
          if (!doneCompleter.isCompleted) doneCompleter.complete();
        },
      );

      final error = await errorCompleter.future.timeout(const Duration(seconds: 2));
      await doneCompleter.future.timeout(const Duration(seconds: 2));
      await sub.cancel();

      expect(error, isA<UnauthorizedException>());
      expect(events.single.message?.content, 'after retry');
      // 500 -> retry -> 200 stream -> retry -> 401 stops the loop.
      expect(client.requestCount, 3);
    });

    test('does not retry after a 401', () async {
      final client = _ScriptedClient([
        () => http.StreamedResponse(const Stream<List<int>>.empty(), 401),
      ]);
      final realtime = RealtimeClient(
        httpClient: client,
        uri: Uri.parse('https://noticord.example/api/events'),
        token: 'bad-token',
        initialRetryDelay: const Duration(milliseconds: 10),
      );
      final errorCompleter = Completer<Object>();
      realtime.connect().listen(
        (_) {},
        onError: (Object error) {
          if (!errorCompleter.isCompleted) errorCompleter.complete(error);
        },
      );
      final error = await errorCompleter.future.timeout(const Duration(seconds: 1));
      expect(error, isA<UnauthorizedException>());
      await Future<void>.delayed(const Duration(milliseconds: 80));
      expect(client.requestCount, 1);
    });

    test('nextDelay doubles and caps at maxRetryDelay', () {
      expect(RealtimeClient.nextDelay(const Duration(seconds: 1), const Duration(seconds: 30)),
          const Duration(seconds: 2));
      expect(RealtimeClient.nextDelay(const Duration(seconds: 20), const Duration(seconds: 30)),
          const Duration(seconds: 30));
    });
  });
}
