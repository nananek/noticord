import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import '../api/api_client.dart';
import 'sse.dart';

/// Subscribes to `GET /api/events` with the device bearer token and reconnects
/// automatically with exponential backoff.
class RealtimeClient {
  RealtimeClient({
    required this.httpClient,
    required this.uri,
    required this.token,
    this.initialRetryDelay = const Duration(seconds: 1),
    this.maxRetryDelay = const Duration(seconds: 30),
  });

  final http.Client httpClient;
  final Uri uri;
  final String token;
  final Duration initialRetryDelay;
  final Duration maxRetryDelay;

  StreamController<RealtimeEvent>? _controller;
  StreamSubscription<String>? _subscription;
  Timer? _retryTimer;
  Duration _nextDelay = Duration.zero;
  bool _closed = false;

  /// Computes the next backoff delay, capped at [maxRetryDelay].
  static Duration nextDelay(Duration current, Duration max) {
    final doubled = current * 2;
    return doubled > max ? max : doubled;
  }

  Stream<RealtimeEvent> connect() {
    final controller = StreamController<RealtimeEvent>(
      onListen: () {
        _closed = false;
        _nextDelay = initialRetryDelay;
        unawaited(_connectOnce());
      },
      onCancel: _dispose,
    );
    _controller = controller;
    return controller.stream;
  }

  Future<void> _connectOnce() async {
    final controller = _controller;
    if (_closed || controller == null) return;

    final request = http.Request('GET', uri);
    request.headers['Authorization'] = 'Bearer $token';
    request.headers['Accept'] = 'text/event-stream';
    request.headers['Cache-Control'] = 'no-cache';

    try {
      final response = await httpClient.send(request);
      if (_closed) {
        unawaited(response.stream.drain<void>().catchError((Object _) {}));
        return;
      }
      if (response.statusCode == 401) {
        _closed = true;
        controller.addError(const UnauthorizedException());
        await controller.close();
        return;
      }
      if (response.statusCode != 200) {
        unawaited(response.stream.drain<void>().catchError((Object _) {}));
        _scheduleRetry();
        return;
      }

      // A successful connection resets the backoff.
      _nextDelay = initialRetryDelay;
      final decoder = SseDecoder();
      final done = Completer<void>();
      _subscription = response.stream.transform(utf8.decoder).listen(
        (chunk) {
          if (_closed) return;
          for (final sse in decoder.add(chunk)) {
            final event = RealtimeEvent.parse(sse);
            if (event != null && !controller.isClosed) controller.add(event);
          }
        },
        onError: (Object _) {
          if (!done.isCompleted) done.complete();
        },
        onDone: () {
          if (!done.isCompleted) done.complete();
        },
        cancelOnError: true,
      );
      await done.future;
    } catch (_) {
      // Network failure: retry below.
    }

    _subscription = null;
    if (!_closed) _scheduleRetry();
  }

  void _scheduleRetry() {
    if (_closed || _controller == null) return;
    final delay = _nextDelay;
    _nextDelay = nextDelay(_nextDelay, maxRetryDelay);
    _retryTimer?.cancel();
    _retryTimer = Timer(delay, () {
      _retryTimer = null;
      if (!_closed) unawaited(_connectOnce());
    });
  }

  void _dispose() {
    _closed = true;
    _retryTimer?.cancel();
    _retryTimer = null;
    final subscription = _subscription;
    _subscription = null;
    if (subscription != null) unawaited(subscription.cancel());
  }
}
