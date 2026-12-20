import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// An authenticated device session bound to a self-hosted server.
class StoredSession {
  const StoredSession({
    required this.baseUrl,
    required this.token,
    required this.deviceId,
  });

  final String baseUrl;
  final String token;
  final String deviceId;
}

/// Login attempt waiting for the browser callback.
class PendingLogin {
  const PendingLogin({required this.baseUrl, required this.state});

  final String baseUrl;
  final String state;
}

/// Storage boundary for credentials. The production implementation keeps the
/// device token only in platform secure storage, never in plain files.
abstract class SessionStore {
  Future<StoredSession?> read();
  Future<void> write(StoredSession session);
  Future<void> clear();

  Future<PendingLogin?> readPendingLogin();
  Future<void> writePendingLogin(PendingLogin pending);
  Future<void> clearPendingLogin();

  /// Last server URL entered by the user, kept across logout and restarts.
  Future<String?> readSavedBaseUrl();
  Future<void> writeSavedBaseUrl(String baseUrl);
}

class SecureSessionStore implements SessionStore {
  const SecureSessionStore(this._storage);

  final FlutterSecureStorage _storage;

  static const _keyBaseUrl = 'noticord.base_url';
  static const _keyToken = 'noticord.device_token';
  static const _keyDeviceId = 'noticord.device_id';
  static const _keyPendingBaseUrl = 'noticord.pending_base_url';
  static const _keyPendingState = 'noticord.pending_state';
  static const _keySavedBaseUrl = 'noticord.saved_base_url';

  @override
  Future<StoredSession?> read() async {
    final baseUrl = await _storage.read(key: _keyBaseUrl);
    final token = await _storage.read(key: _keyToken);
    if (baseUrl == null || baseUrl.isEmpty || token == null || token.isEmpty) {
      return null;
    }
    final deviceId = await _storage.read(key: _keyDeviceId) ?? '';
    return StoredSession(baseUrl: baseUrl, token: token, deviceId: deviceId);
  }

  @override
  Future<void> write(StoredSession session) async {
    await _storage.write(key: _keyBaseUrl, value: session.baseUrl);
    await _storage.write(key: _keyToken, value: session.token);
    await _storage.write(key: _keyDeviceId, value: session.deviceId);
  }

  @override
  Future<void> clear() async {
    await _storage.delete(key: _keyBaseUrl);
    await _storage.delete(key: _keyToken);
    await _storage.delete(key: _keyDeviceId);
  }

  @override
  Future<PendingLogin?> readPendingLogin() async {
    final baseUrl = await _storage.read(key: _keyPendingBaseUrl);
    final state = await _storage.read(key: _keyPendingState);
    if (baseUrl == null || baseUrl.isEmpty || state == null || state.isEmpty) {
      return null;
    }
    return PendingLogin(baseUrl: baseUrl, state: state);
  }

  @override
  Future<void> writePendingLogin(PendingLogin pending) async {
    await _storage.write(key: _keyPendingBaseUrl, value: pending.baseUrl);
    await _storage.write(key: _keyPendingState, value: pending.state);
  }

  @override
  Future<void> clearPendingLogin() async {
    await _storage.delete(key: _keyPendingBaseUrl);
    await _storage.delete(key: _keyPendingState);
  }

  @override
  Future<String?> readSavedBaseUrl() async {
    final baseUrl = await _storage.read(key: _keySavedBaseUrl);
    if (baseUrl == null || baseUrl.isEmpty) return null;
    return baseUrl;
  }

  @override
  Future<void> writeSavedBaseUrl(String baseUrl) async {
    await _storage.write(key: _keySavedBaseUrl, value: baseUrl);
  }
}
