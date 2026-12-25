import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Storage boundary for notification preferences. The production
/// implementation keeps them in platform secure storage, alongside the
/// session, so the choices survive restarts without a plain settings file.
abstract class NotificationSettingsStore {
  Future<bool?> readEnabled();
  Future<void> writeEnabled(bool enabled);
  Future<bool?> readSoundEnabled();
  Future<void> writeSoundEnabled(bool sound);
}

class SecureNotificationSettingsStore implements NotificationSettingsStore {
  const SecureNotificationSettingsStore(this._storage);

  final FlutterSecureStorage _storage;

  static const _keyEnabled = 'noticord.notifications_enabled';
  static const _keySound = 'noticord.notification_sound';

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

  @override
  Future<bool?> readSoundEnabled() async {
    final value = await _storage.read(key: _keySound);
    if (value == 'true') return true;
    if (value == 'false') return false;
    return null;
  }

  @override
  Future<void> writeSoundEnabled(bool sound) {
    return _storage.write(key: _keySound, value: sound ? 'true' : 'false');
  }
}

/// The user's notification and notification-sound choices. Both default to
/// on; [load] restores stored values at startup and the setters persist
/// changes. SSE/FCM display paths consult [enabled] and [sound] through the
/// local notifier.
class NotificationSettings extends ChangeNotifier {
  NotificationSettings({NotificationSettingsStore? store})
    : _store =
          store ??
          const SecureNotificationSettingsStore(FlutterSecureStorage());

  final NotificationSettingsStore _store;

  bool enabled = true;
  bool sound = true;

  Future<void> load() async {
    bool? storedEnabled;
    bool? storedSound;
    try {
      storedEnabled = await _store.readEnabled();
    } catch (_) {
      // A broken store must not block startup; the default stays on.
      storedEnabled = null;
    }
    try {
      storedSound = await _store.readSoundEnabled();
    } catch (_) {
      storedSound = null;
    }
    var changed = false;
    if (storedEnabled != null && storedEnabled != enabled) {
      enabled = storedEnabled;
      changed = true;
    }
    if (storedSound != null && storedSound != sound) {
      sound = storedSound;
      changed = true;
    }
    if (changed) notifyListeners();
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

  Future<void> setSound(bool value) async {
    if (value == sound) return;
    sound = value;
    notifyListeners();
    try {
      await _store.writeSoundEnabled(value);
    } catch (_) {
      // The in-memory choice still applies for this session.
    }
  }
}
