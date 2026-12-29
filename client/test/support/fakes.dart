import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:noticord_client/src/auth/session_store.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';
import 'package:noticord_client/src/platform/external_browser.dart';

http.Response jsonResponse(Object? body, {int status = 200}) {
  return http.Response.bytes(
    utf8.encode(jsonEncode(body)),
    status,
    headers: {'content-type': 'application/json; charset=utf-8'},
  );
}

class InMemorySessionStore implements SessionStore {
  StoredSession? session;
  PendingLogin? pending;
  String? savedBaseUrl;

  @override
  Future<StoredSession?> read() async => session;

  @override
  Future<void> write(StoredSession value) async {
    session = value;
  }

  @override
  Future<void> clear() async {
    session = null;
  }

  @override
  Future<PendingLogin?> readPendingLogin() async => pending;

  @override
  Future<void> writePendingLogin(PendingLogin value) async {
    pending = value;
  }

  @override
  Future<void> clearPendingLogin() async {
    pending = null;
  }

  @override
  Future<String?> readSavedBaseUrl() async => savedBaseUrl;

  @override
  Future<void> writeSavedBaseUrl(String baseUrl) async {
    savedBaseUrl = baseUrl;
  }
}

class FakeBrowser implements ExternalBrowser {
  final List<Uri> opened = [];
  bool result = true;

  @override
  Future<bool> open(Uri uri) async {
    opened.add(uri);
    return result;
  }
}

class FakeNotifier implements LocalNotifier {
  FakeNotifier() {
    taps.stream.listen((channelId) {
      _targetTaps.add(NotificationTarget(channelId: channelId));
    });
  }

  int initializeCalls = 0;
  final List<({String channelId, String channelName, Message message})> shown = [];
  final List<String> cancelledChannels = [];

  @override
  Future<void> initialize() async {
    initializeCalls++;
  }

  @override
  Future<void> showMessage({
    required String channelId,
    required String channelName,
    required Message message,
  }) async {
    shown.add((channelId: channelId, channelName: channelName, message: message));
  }

  @override
  Future<void> cancelForChannel(String channelId) async {
    cancelledChannels.add(channelId);
  }

  final List<({String channelId, String title, String body, String? messageId})>
  shownPush = [];

  @override
  Future<void> showPush({
    required String channelId,
    required String title,
    required String body,
    String? messageId,
  }) async {
    shownPush.add((
      channelId: channelId,
      title: title,
      body: body,
      messageId: messageId,
    ));
  }

  final StreamController<String> taps = StreamController<String>.broadcast();
  final StreamController<NotificationTarget> _targetTaps =
      StreamController<NotificationTarget>.broadcast();
  String? launchChannelId;
  NotificationTarget? launchTarget;

  @override
  Stream<String> get channelTaps => taps.stream;

  @override
  Stream<NotificationTarget> get notificationTaps => _targetTaps.stream;

  void emitTapTarget(NotificationTarget target) => _targetTaps.add(target);

  @override
  Future<String?> takeLaunchChannelId() async {
    final target = launchTarget;
    if (target != null) {
      launchTarget = null;
      return target.channelId;
    }
    final id = launchChannelId;
    launchChannelId = null;
    return id;
  }

  @override
  Future<NotificationTarget?> takeLaunchTarget() async {
    final target = launchTarget;
    if (target != null) {
      launchTarget = null;
      return target;
    }
    final id = launchChannelId;
    launchChannelId = null;
    if (id == null) return null;
    return NotificationTarget(channelId: id);
  }
}

class RecordingMockClient {
  RecordingMockClient(this.handler);

  final Future<http.Response> Function(http.Request request) handler;
  final List<http.Request> requests = [];

  late final MockClient client = MockClient((request) async {
    requests.add(request);
    return handler(request);
  });
}

Map<String, dynamic> channelJson({
  String id = 'c1',
  String name = 'general',
  String topic = '',
  int position = 0,
  String groupId = '',
  bool notify = true,
  bool badge = true,
  int unreadCount = 0,
  int awaitingCount = 0,
}) {
  return {
    'id': id,
    'name': name,
    'topic': topic,
    'position': position,
    'group_id': groupId,
    'notify': notify,
    'sound': true,
    'badge': badge,
    'created_at': 1700000000,
    'unread_count': unreadCount,
    'awaiting_count': awaitingCount,
  };
}

Map<String, dynamic> groupJson({
  String id = 'g1',
  String name = 'Group',
  int position = 0,
  bool collapsed = false,
}) {
  return {
    'id': id,
    'name': name,
    'position': position,
    'collapsed': collapsed,
    'created_at': 1700000000,
  };
}

Map<String, dynamic> messageJson({
  Object id = 1,
  String channelId = 'c1',
  String username = 'alertbot',
  String content = 'hello',
  String embeds = '[]',
  String components = '[]',
  int createdAt = 1700000000,
  int editedAt = 0,
  int readAt = 0,
  bool awaiting = false,
  bool unread = false,
}) {
  return {
    'id': id,
    'channel_id': channelId,
    'username': username,
    'avatar': '',
    'content': content,
    'embeds': embeds,
    'components': components,
    'created_at': createdAt,
    if (editedAt > 0) 'edited_at': editedAt,
    'read_at': readAt,
    'awaiting': awaiting,
    'unread': unread,
  };
}
