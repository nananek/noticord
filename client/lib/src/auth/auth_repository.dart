import 'dart:convert';
import 'dart:math';

import 'package:http/http.dart' as http;

import '../api/api_client.dart';
import '../platform/external_browser.dart';
import 'session_store.dart';

class AuthException implements Exception {
  const AuthException(this.message);

  final String message;

  @override
  String toString() => 'AuthException: $message';
}

/// Implements the app-auth contract:
/// 1. open `{base}/app-auth?redirect_uri=noticord://auth&state=<random>`
/// 2. receive `noticord://auth?code=<one-time>&state=<state>`
/// 3. exchange the code at `POST {base}/api/app-auth/exchange`
class AuthRepository {
  AuthRepository({
    required this.store,
    required this.browser,
    required this.httpClient,
    Random? random,
  }) : _random = random ?? Random.secure();

  final SessionStore store;
  final ExternalBrowser browser;
  final http.Client httpClient;
  final Random _random;

  static final Uri callbackUri = Uri.parse('noticord://auth');

  static String normalizeBaseUrl(String raw) {
    try {
      return ApiClient.normalizeBaseUrl(raw);
    } on ApiException catch (error) {
      throw AuthException(error.message);
    }
  }

  static bool isAuthCallback(Uri uri) {
    final path = uri.path;
    return uri.scheme.toLowerCase() == 'noticord' &&
        uri.host.toLowerCase() == 'auth' &&
        (path.isEmpty || path == '/');
  }

  /// Builds the browser start URL. Exposed for tests.
  static Uri buildLoginUri(String baseUrl, String state) {
    final base = Uri.parse(baseUrl);
    var path = base.path;
    if (path.endsWith('/')) path = path.substring(0, path.length - 1);
    return base.replace(
      path: '$path/app-auth',
      queryParameters: {'redirect_uri': callbackUri.toString(), 'state': state},
    );
  }

  /// Creates a random, unguessable state value for one login attempt.
  String generateState() {
    final bytes = List<int>.generate(32, (_) => _random.nextInt(256));
    return base64UrlEncode(bytes).replaceAll('=', '');
  }

  Future<StoredSession?> restore() => store.read();

  Future<String?> restoreSavedBaseUrl() => store.readSavedBaseUrl();

  /// Starts login by opening the system browser and remembering the pending
  /// state so the callback can be verified even after a process restart.
  Future<Uri> startLogin(String rawBaseUrl) async {
    final baseUrl = normalizeBaseUrl(rawBaseUrl);
    final state = generateState();
    final uri = buildLoginUri(baseUrl, state);
    await store.writeSavedBaseUrl(baseUrl);
    await store.writePendingLogin(PendingLogin(baseUrl: baseUrl, state: state));
    var opened = false;
    try {
      opened = await browser.open(uri);
    } catch (_) {
      opened = false;
    }
    if (!opened) {
      await store.clearPendingLogin();
      throw const AuthException('ブラウザを開けませんでした');
    }
    return uri;
  }

  /// Verifies the deep link state and exchanges the one-time code for a
  /// device token. The token is persisted in secure storage only.
  Future<StoredSession> handleCallback(Uri uri) async {
    if (!isAuthCallback(uri)) {
      throw const AuthException('ログインのコールバックではありません');
    }
    final pending = await store.readPendingLogin();
    await store.clearPendingLogin();

    final error = uri.queryParameters['error'];
    if (error != null && error.isNotEmpty) {
      throw const AuthException('ログインが完了しませんでした');
    }
    if (pending == null) {
      throw const AuthException('ログインを開始した情報が見つかりません。もう一度ログインしてください');
    }
    final code = uri.queryParameters['code'] ?? '';
    final state = uri.queryParameters['state'] ?? '';
    if (state.isEmpty || !_constantTimeEquals(state, pending.state)) {
      throw const AuthException('state が一致しません。もう一度ログインしてください');
    }
    if (code.isEmpty) {
      throw const AuthException('認証コードがありません');
    }

    http.Response response;
    try {
      response = await httpClient.post(
        Uri.parse('${pending.baseUrl}/api/app-auth/exchange'),
        headers: {'Content-Type': 'application/json', 'Accept': 'application/json'},
        body: jsonEncode({'code': code}),
      );
    } catch (_) {
      throw const AuthException('サーバーに接続できませんでした');
    }
    if (response.statusCode != 200) {
      throw AuthException('コードの交換に失敗しました (HTTP ${response.statusCode})');
    }
    Map<String, dynamic> body;
    try {
      final decoded = jsonDecode(utf8.decode(response.bodyBytes));
      if (decoded is! Map) {
        throw const FormatException('not an object');
      }
      body = decoded.cast<String, dynamic>();
    } catch (_) {
      throw const AuthException('サーバーの応答を解釈できませんでした');
    }
    final token = body['token'];
    if (token is! String || token.isEmpty) {
      throw const AuthException('デバイストークンを取得できませんでした');
    }
    final deviceId = body['device_id'] == null ? '' : body['device_id'].toString();
    final session = StoredSession(
      baseUrl: pending.baseUrl,
      token: token,
      deviceId: deviceId,
    );
    await store.writeSavedBaseUrl(pending.baseUrl);
    await store.write(session);
    return session;
  }

  /// Logging out is discarding the device token locally.
  Future<void> logout() async {
    await store.clear();
    await store.clearPendingLogin();
  }

  static bool _constantTimeEquals(String a, String b) {
    if (a.length != b.length) return false;
    var diff = 0;
    for (var i = 0; i < a.length; i++) {
      diff |= a.codeUnitAt(i) ^ b.codeUnitAt(i);
    }
    return diff == 0;
  }
}
