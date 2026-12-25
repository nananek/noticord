import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/notifications/notification_settings.dart';

class _InMemoryStore implements NotificationSettingsStore {
  bool? value;
  bool? soundValue;

  @override
  Future<bool?> readEnabled() async => value;

  @override
  Future<void> writeEnabled(bool enabled) async {
    value = enabled;
  }

  @override
  Future<bool?> readSoundEnabled() async => soundValue;

  @override
  Future<void> writeSoundEnabled(bool sound) async {
    soundValue = sound;
  }
}

void main() {
  test('notifications and sound default to on when nothing is stored', () async {
    final settings = NotificationSettings(store: _InMemoryStore());
    addTearDown(settings.dispose);

    await settings.load();

    expect(settings.enabled, isTrue);
    expect(settings.sound, isTrue);
  });

  test('setEnabled persists and a fresh instance restores it', () async {
    final store = _InMemoryStore();
    final settings = NotificationSettings(store: store);
    addTearDown(settings.dispose);

    await settings.setEnabled(false);

    expect(settings.enabled, isFalse);
    expect(store.value, isFalse);

    final restored = NotificationSettings(store: store);
    addTearDown(restored.dispose);
    await restored.load();

    expect(restored.enabled, isFalse);
  });

  test('setSound persists and a fresh instance restores it', () async {
    final store = _InMemoryStore();
    final settings = NotificationSettings(store: store);
    addTearDown(settings.dispose);

    await settings.setSound(false);

    expect(settings.sound, isFalse);
    expect(store.soundValue, isFalse);
    expect(settings.enabled, isTrue);

    final restored = NotificationSettings(store: store);
    addTearDown(restored.dispose);
    await restored.load();

    expect(restored.sound, isFalse);
    expect(restored.enabled, isTrue);
  });

  test('load restores a stored sound choice independently', () async {
    final store = _InMemoryStore()
      ..value = false
      ..soundValue = false;
    final settings = NotificationSettings(store: store);
    addTearDown(settings.dispose);

    await settings.load();

    expect(settings.enabled, isFalse);
    expect(settings.sound, isFalse);
  });

  test('setEnabled and setSound notify listeners once per change', () async {
    final settings = NotificationSettings(store: _InMemoryStore());
    addTearDown(settings.dispose);
    var notifications = 0;
    settings.addListener(() => notifications++);

    await settings.setEnabled(false);
    await settings.setEnabled(false);
    await settings.setSound(false);
    await settings.setSound(false);

    expect(notifications, 2);
  });
}
