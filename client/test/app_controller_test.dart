import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/api/api_client.dart';
import 'package:noticord_client/src/app_controller.dart';
import 'package:noticord_client/src/auth/auth_repository.dart';
import 'package:noticord_client/src/auth/session_store.dart';
import 'package:noticord_client/src/realtime/sse.dart';

import 'support/fakes.dart';

class _Harness {
  _Harness({
    required this.store,
    required this.browser,
    required this.notifications,
    required this.foreground,
    required this.controller,
    required this.mock,
  });

  final InMemorySessionStore store;
  final FakeBrowser browser;
  final FakeNotifier notifications;
  final FakeForegroundService foreground;
  final AppController controller;
  final RecordingMockClient mock;
}

_Harness _buildHarness({
  String token = 'issued-token',
  int channelsStatus = 200,
  InMemorySessionStore? store,
  FakeBrowser? browser,
}) {
  final sessionStore = store ?? InMemorySessionStore();
  final fakeBrowser = browser ?? FakeBrowser();
  final notifications = FakeNotifier();
  final foreground = FakeForegroundService();
  final mock = RecordingMockClient((request) async {
    switch (request.url.path) {
      case '/api/app-auth/exchange':
        return jsonResponse({'token': token, 'device_id': 'device-1'});
      case '/api/channels':
        if (channelsStatus != 200) {
          return jsonResponse({'error': 'unauthorized'}, status: channelsStatus);
        }
        return jsonResponse([channelJson(id: 'c1', name: 'general')]);
      case '/api/groups':
        return jsonResponse([]);
      case '/api/channels/c1/messages':
        return jsonResponse([messageJson(id: 1, content: 'hello')]);
      default:
        return jsonResponse({'error': 'not found'}, status: 404);
    }
  });
  final auth = AuthRepository(
    store: sessionStore,
    browser: fakeBrowser,
    httpClient: mock.client,
  );
  final controller = AppController(
    auth: auth,
    notifications: notifications,
    foregroundService: foreground,
    browser: fakeBrowser,
    createApi: (session) => ApiClient(
      baseUrl: session.baseUrl,
      token: session.token,
      httpClient: mock.client,
    ),
    createEvents: (session, api) => const Stream<RealtimeEvent>.empty(),
  );
  return _Harness(
    store: sessionStore,
    browser: fakeBrowser,
    notifications: notifications,
    foreground: foreground,
    controller: controller,
    mock: mock,
  );
}

class _DelayedReadStore extends InMemorySessionStore {
  final Completer<void> gate = Completer<void>();

  @override
  Future<StoredSession?> read() async {
    await gate.future;
    return super.read();
  }
}

void main() {
  test('initialize without stored session shows the connect screen', () async {
    final h = _buildHarness();
    addTearDown(h.controller.dispose);

    await h.controller.initialize();

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.chat, isNull);
    expect(h.notifications.initializeCalls, 1);
    expect(h.foreground.starts, 0);
  });

  test('initialize with a stored session opens the chat', () async {
    final store = InMemorySessionStore()
      ..session = const StoredSession(
        baseUrl: 'https://noticord.example',
        token: 'stored-token',
        deviceId: 'device-1',
      );
    final h = _buildHarness(store: store);
    addTearDown(h.controller.dispose);

    await h.controller.initialize();

    expect(h.controller.phase, AppPhase.home);
    expect(h.controller.chat?.selected?.name, 'general');
    expect(h.controller.chat?.messages.single.content, 'hello');
    expect(h.foreground.running, isTrue);
    final channelsRequest = h.mock.requests.firstWhere((r) => r.url.path == '/api/channels');
    expect(channelsRequest.headers['Authorization'], 'Bearer stored-token');
  });

  test('startLogin rejects invalid URLs without opening the browser', () async {
    final h = _buildHarness();
    addTearDown(h.controller.dispose);
    await h.controller.initialize();

    await h.controller.startLogin('not-a-url');

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.error, isNotNull);
    expect(h.browser.opened, isEmpty);
  });

  test('startLogin opens the browser and the deep link completes login', () async {
    final h = _buildHarness(token: 'fresh-token');
    addTearDown(h.controller.dispose);
    await h.controller.initialize();

    await h.controller.startLogin('https://noticord.example/');

    expect(h.controller.phase, AppPhase.waitingForBrowser);
    expect(h.controller.error, isNull);
    final loginUri = h.browser.opened.single;
    expect(loginUri.path, '/app-auth');
    expect(loginUri.queryParameters['redirect_uri'], 'noticord://auth');
    final state = loginUri.queryParameters['state']!;

    await h.controller.handleUri(Uri.parse('noticord://auth?code=one-time&state=$state'));

    expect(h.controller.phase, AppPhase.home);
    expect(h.controller.session?.token, 'fresh-token');
    expect(h.controller.session?.deviceId, 'device-1');
    expect(h.store.session?.token, 'fresh-token');
    expect(h.store.pending, isNull);
    expect(h.foreground.running, isTrue);
    final exchange = h.mock.requests.firstWhere((r) => r.url.path == '/api/app-auth/exchange');
    expect(jsonDecode(exchange.body), {'code': 'one-time'});
    final channelsRequest = h.mock.requests.firstWhere((r) => r.url.path == '/api/channels');
    expect(channelsRequest.headers['Authorization'], 'Bearer fresh-token');
  });

  test('deep link handled before initialize waits for session restore', () async {
    final h = _buildHarness(token: 'cold-start-token');
    addTearDown(h.controller.dispose);

    await h.controller.startLogin('https://noticord.example');
    final state = h.browser.opened.single.queryParameters['state']!;

    // Cold start from the callback: handleUri arrives before initialize().
    await h.controller.handleUri(Uri.parse('noticord://auth?code=one-time&state=$state'));

    expect(h.controller.phase, AppPhase.home);
    expect(h.controller.session?.token, 'cold-start-token');
    expect(h.notifications.initializeCalls, 1);
    expect(h.foreground.starts, 1);
  });

  test('concurrent initialize and deep link activates the session once', () async {
    final store = _DelayedReadStore();
    final h = _buildHarness(store: store, token: 'concurrent-token');
    addTearDown(h.controller.dispose);

    await h.controller.startLogin('https://noticord.example');
    final state = h.browser.opened.single.queryParameters['state']!;

    final init = h.controller.initialize();
    final callback = h.controller.handleUri(
      Uri.parse('noticord://auth?code=one-time&state=$state'),
    );
    store.gate.complete();
    await Future.wait([init, callback]);

    expect(h.controller.phase, AppPhase.home);
    expect(h.controller.session?.token, 'concurrent-token');
    expect(h.notifications.initializeCalls, 1);
    expect(h.foreground.starts, 1);
  });

  test('saved base URL is restored on the connect screen and kept after logout', () async {
    final store = InMemorySessionStore()
      ..savedBaseUrl = 'https://saved.example'
      ..session = const StoredSession(
        baseUrl: 'https://saved.example',
        token: 'stored-token',
        deviceId: 'device-1',
      );
    final h = _buildHarness(store: store);
    addTearDown(h.controller.dispose);

    await h.controller.initialize();
    await h.controller.logout();

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.pendingBaseUrl, 'https://saved.example');
    expect(store.savedBaseUrl, 'https://saved.example');
  });

  test('saved base URL pre-fills the connect screen after an app restart', () async {
    final store = InMemorySessionStore()..savedBaseUrl = 'https://saved.example';
    final h = _buildHarness(store: store);
    addTearDown(h.controller.dispose);

    await h.controller.initialize();

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.pendingBaseUrl, 'https://saved.example');
  });

  test('a deep link with a wrong state stays on the connect screen', () async {
    final h = _buildHarness();
    addTearDown(h.controller.dispose);
    await h.controller.initialize();
    await h.controller.startLogin('https://noticord.example');

    await h.controller.handleUri(Uri.parse('noticord://auth?code=one-time&state=wrong'));

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.session, isNull);
    expect(h.controller.error, contains('state'));
    expect(h.mock.requests.where((r) => r.url.path == '/api/app-auth/exchange'), isEmpty);
  });

  test('unrelated URIs are ignored', () async {
    final h = _buildHarness();
    addTearDown(h.controller.dispose);
    await h.controller.initialize();

    await h.controller.handleUri(Uri.parse('https://noticord.example/app-auth?code=x'));

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.error, isNull);
  });

  test('logout discards the token and stops the foreground service', () async {
    final store = InMemorySessionStore()
      ..session = const StoredSession(
        baseUrl: 'https://noticord.example',
        token: 'stored-token',
        deviceId: 'device-1',
      );
    final h = _buildHarness(store: store);
    addTearDown(h.controller.dispose);
    await h.controller.initialize();
    expect(h.controller.phase, AppPhase.home);

    await h.controller.logout();

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.chat, isNull);
    expect(h.controller.session, isNull);
    expect(h.store.session, isNull);
    expect(h.foreground.running, isFalse);
    expect(h.foreground.stops, 1);
  });

  test('an expired token returns to the connect screen with a message', () async {
    final store = InMemorySessionStore()
      ..session = const StoredSession(
        baseUrl: 'https://noticord.example',
        token: 'expired-token',
        deviceId: 'device-1',
      );
    final h = _buildHarness(store: store, channelsStatus: 401);
    addTearDown(h.controller.dispose);

    await h.controller.initialize();

    expect(h.controller.phase, AppPhase.connect);
    expect(h.controller.chat, isNull);
    expect(h.controller.session, isNull);
    expect(h.store.session, isNull);
    expect(h.controller.error, contains('有効期限'));
    expect(h.foreground.running, isFalse);
  });
}
