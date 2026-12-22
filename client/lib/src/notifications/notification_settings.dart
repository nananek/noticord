import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Storage boundary for the notification on/off preference. The production
/// implementation keeps it in platform secure storage, alongside the
/// session, so the choice survives restarts without a plain settings file.
abstract class NotificationSettingsStore {
  Future<bool?> readEnabled();
  Future<void> writeEnabled(bool enabled);
}

class SecureNotificationSettingsStore implements NotificationSettingsStore {
  const SecureNotificationSettingsStore(this._storage);

  final FlutterSecureStorage _storage;

  static const _keyEnabled = 'noticord.notifications_enabled';

  @override
  Future<bool?> readEnabled() async {
    final value = await _storage.read(key: _keyEnabled);
    if (value == 'true') return true;
    if (value == 'false') return false;
    return null;
  }

  @override
  Future<void> writeEnabled(bool enabled) {
    return _storage.write(key: _keyEnabled, value: enabled ? 'true' : 'false');
  }
}

/// The user's notification on/off choice. Defaults to on; [load] restores
/// the stored value at startup and [setEnabled] persists changes. Both the
/// SSE path and the FCM path consult this through the local notifier, so a
/// single switch stops every local notification.
class NotificationSettings extends ChangeNotifier {
  NotificationSettings({NotificationSettingsStore? store})
    : _store =
          store ??
          const SecureNotificationSettingsStore(FlutterSecureStorage());

  final NotificationSettingsStore _store;

  bool enabled = true;

  Future<void> load() async {
    bool? stored;
    try {
      stored = await _store.readEnabled();
    } catch (_) {
      // A broken store must not block startup; the default stays on.
      stored = null;
    }
    if (stored != null && stored != enabled) {
      enabled = stored;
      notifyListeners();
    }
  }

  Future<void> setEnabled(bool value) async {
    if (value == enabled) return;
    enabled = value;
    notifyListeners();
    try {
      await _store.writeEnabled(value);
    } catch (_) {
      // The in-memory choice still applies for this session.
    }
  }
}
