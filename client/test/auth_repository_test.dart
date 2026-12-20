import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:noticord_client/src/auth/auth_repository.dart';
import 'package:noticord_client/src/auth/session_store.dart';

import 'support/fakes.dart';

void main() {
  AuthRepository buildRepo({
    required InMemorySessionStore store,
    required FakeBrowser browser,
    required Future<http.Response> Function(http.Request) handler,
    RecordingMockClient? mock,
  }) {
    final client = mock ?? RecordingMockClient(handler);
    return AuthRepository(store: store, browser: browser, httpClient: client.client);
  }

  test('generateState produces URL-safe random values', () {
    final repo = AuthRepository(
      store: InMemorySessionStore(),
      browser: FakeBrowser(),
      httpClient: RecordingMockClient((_) async => jsonResponse({})).client,
    );
    final a = repo.generateState();
    final b = repo.generateState();
    expect(a, isNot(equals(b)));
    expect(a.length, greaterThanOrEqualTo(32));
    expect(RegExp(r'^[A-Za-z0-9_-]+$').hasMatch(a), isTrue);
  });

  test('buildLoginUri matches the app-auth contract', () {
    final uri = AuthRepository.buildLoginUri('https://noticord.example', 'abc123');
    expect(uri.toString(), 'https://noticord.example/app-auth?redirect_uri=noticord%3A%2F%2Fauth&state=abc123');
    expect(uri.path, '/app-auth');
    expect(uri.queryParameters['redirect_uri'], 'noticord://auth');
    expect(uri.queryParameters['state'], 'abc123');

    final prefixed = AuthRepository.buildLoginUri('https://noticord.example/sub', 's');
    expect(prefixed.path, '/sub/app-auth');
  });

  test('startLogin opens the browser and persists pending state', () async {
    final store = InMemorySessionStore();
    final browser = FakeBrowser();
    final repo = buildRepo(store: store, browser: browser, handler: (_) async => jsonResponse({}));

    final uri = await repo.startLogin('https://noticord.example/');

    expect(browser.opened.single, uri);
    expect(uri.path, '/app-auth');
    expect(uri.queryParameters['redirect_uri'], 'noticord://auth');
    final state = uri.queryParameters['state'];
    expect(state, isNotNull);
    expect(store.pending?.baseUrl, 'https://noticord.example');
    expect(store.pending?.state, state);
    expect(store.savedBaseUrl, 'https://noticord.example');
  });

  test('startLogin fails cleanly when the browser cannot open', () async {
    final store = InMemorySessionStore();
    final browser = FakeBrowser()..result = false;
    final repo = buildRepo(store: store, browser: browser, handler: (_) async => jsonResponse({}));

    await expectLater(repo.startLogin('https://noticord.example'), throwsA(isA<AuthException>()));
    expect(store.pending, isNull);
  });

  test('startLogin rejects invalid URLs', () async {
    final repo = buildRepo(
      store: InMemorySessionStore(),
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({}),
    );
    await expectLater(repo.startLogin('not a url'), throwsA(isA<AuthException>()));
    await expectLater(repo.startLogin(''), throwsA(isA<AuthException>()));
  });

  test('handleCallback verifies state, exchanges the code and stores the token', () async {
    final store = InMemorySessionStore();
    final browser = FakeBrowser();
    final mock = RecordingMockClient((request) async {
      return jsonResponse({'token': 'device-token-1', 'device_id': 'dev-9'});
    });
    final repo = buildRepo(store: store, browser: browser, handler: (_) async => jsonResponse({}), mock: mock);

    final loginUri = await repo.startLogin('https://noticord.example/');
    final state = loginUri.queryParameters['state']!;
    final session = await repo.handleCallback(Uri.parse('noticord://auth?code=one-time&state=$state'));

    expect(session.baseUrl, 'https://noticord.example');
    expect(session.token, 'device-token-1');
    expect(session.deviceId, 'dev-9');
    expect(store.session?.token, 'device-token-1');
    expect(store.pending, isNull);

    final request = mock.requests.single;
    expect(request.method, 'POST');
    expect(request.url.toString(), 'https://noticord.example/api/app-auth/exchange');
    expect(request.headers['Content-Type'], startsWith('application/json'));
    expect(jsonDecode(request.body), {'code': 'one-time'});
  });

  test('pending login survives a process restart', () async {
    final store = InMemorySessionStore();
    final first = buildRepo(store: store, browser: FakeBrowser(), handler: (_) async => jsonResponse({}));
    final second = buildRepo(
      store: store,
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({'token': 'tok', 'device_id': 'dev'}),
    );

    final loginUri = await first.startLogin('https://noticord.example');

    final session = await second.handleCallback(
      Uri.parse('noticord://auth?code=abc&state=${loginUri.queryParameters['state']}'),
    );
    expect(session.token, 'tok');
  });

  test('handleCallback rejects a mismatched state without exchanging the code', () async {
    final store = InMemorySessionStore();
    final mock = RecordingMockClient((_) async => jsonResponse({'token': 'should-not-be-used'}));
    final repo = buildRepo(
      store: store,
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({}),
      mock: mock,
    );
    await repo.startLogin('https://noticord.example');

    await expectLater(
      repo.handleCallback(Uri.parse('noticord://auth?code=one-time&state=wrong')),
      throwsA(isA<AuthException>()),
    );
    expect(mock.requests, isEmpty);
    expect(store.session, isNull);
    expect(store.pending, isNull);
  });

  test('handleCallback rejects unknown pending login or missing code', () async {
    final repo = buildRepo(
      store: InMemorySessionStore(),
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({}),
    );
    await expectLater(
      repo.handleCallback(Uri.parse('noticord://auth?code=abc&state=xyz')),
      throwsA(isA<AuthException>()),
    );
  });

  test('handleCallback accepts a callback with an error parameter without exchanging', () async {
    final store = InMemorySessionStore();
    final mock = RecordingMockClient((_) async => jsonResponse({}));
    final repo = buildRepo(
      store: store,
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({}),
      mock: mock,
    );
    await repo.startLogin('https://noticord.example');

    await expectLater(
      repo.handleCallback(Uri.parse('noticord://auth?error=access_denied&state=x')),
      throwsA(isA<AuthException>()),
    );
    expect(mock.requests, isEmpty);
  });

  test('handleCallback surfaces exchange failures', () async {
    final store = InMemorySessionStore();
    final repo = buildRepo(
      store: store,
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({'error': 'invalid_code'}, status: 400),
    );
    final loginUri = await repo.startLogin('https://noticord.example');
    final state = loginUri.queryParameters['state']!;

    await expectLater(
      repo.handleCallback(Uri.parse('noticord://auth?code=bad&state=$state')),
      throwsA(isA<AuthException>()),
    );
    expect(store.session, isNull);
  });

  test('handleCallback requires a token in the exchange response', () async {
    final store = InMemorySessionStore();
    final repo = buildRepo(
      store: store,
      browser: FakeBrowser(),
      handler: (_) async => jsonResponse({'device_id': 'dev'}),
    );
    final loginUri = await repo.startLogin('https://noticord.example');
    final state = loginUri.queryParameters['state']!;

    await expectLater(
      repo.handleCallback(Uri.parse('noticord://auth?code=abc&state=$state')),
      throwsA(isA<AuthException>()),
    );
    expect(store.session, isNull);
  });

  test('only noticord://auth URIs are treated as auth callbacks', () {
    expect(AuthRepository.isAuthCallback(Uri.parse('noticord://auth?code=1&state=2')), isTrue);
    expect(AuthRepository.isAuthCallback(Uri.parse('noticord://auth/')), isTrue);
    expect(AuthRepository.isAuthCallback(Uri.parse('https://noticord.example/app-auth')), isFalse);
    expect(AuthRepository.isAuthCallback(Uri.parse('noticord://other?code=1')), isFalse);
    expect(AuthRepository.isAuthCallback(Uri.parse('noticord://auth/extra?code=1')), isFalse);
  });

  test('restore and logout manage the stored session', () async {
    final store = InMemorySessionStore();
    store.session = const StoredSession(baseUrl: 'https://noticord.example', token: 't', deviceId: 'd');
    final repo = buildRepo(store: store, browser: FakeBrowser(), handler: (_) async => jsonResponse({}));

    expect((await repo.restore())?.token, 't');
    await repo.logout();
    expect(store.session, isNull);
    expect(await repo.restore(), isNull);
  });
}
