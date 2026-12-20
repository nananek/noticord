import 'package:flutter/services.dart';

/// Keeps the SSE connection alive on Android through a foreground service.
abstract class ForegroundConnectionService {
  Future<void> start();
  Future<void> stop();
}

class AndroidForegroundConnectionService implements ForegroundConnectionService {
  AndroidForegroundConnectionService({MethodChannel? channel})
    : _channel = channel ?? const MethodChannel('work.chromoly.noticord/foreground_service');

  final MethodChannel _channel;

  @override
  Future<void> start() => _invoke('start');

  @override
  Future<void> stop() => _invoke('stop');

  Future<void> _invoke(String method) async {
    try {
      await _channel.invokeMethod<void>(method);
    } on MissingPluginException {
      // Not running on a platform with the Android implementation.
    } on PlatformException {
      // The service start can be rejected while the app is in background;
      // the SSE client still reconnects when the app comes back.
    }
  }
}
