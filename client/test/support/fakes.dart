import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:noticord_client/src/auth/session_store.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/notifications/notification_service.dart';
import 'package:noticord_client/src/platform/external_browser.dart';
import 'package:noticord_client/src/platform/foreground_service.dart';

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

  final List<({String channelId, String title, String body})> shownPush = [];

  @override
  Future<void> showPush({
    required String channelId,
    required String title,
    required String body,
  }) async {
    shownPush.add((channelId: channelId, title: title, body: body));
  }

  final StreamController<String> taps = StreamController<String>.broadcast();
  String? launchChannelId;

  @override
  Stream<String> get channelTaps => taps.stream;

  @override
  Future<String?> takeLaunchChannelId() async {
    final id = launchChannelId;
    launchChannelId = null;
    return id;
  }
}

class FakeForegroundService implements ForegroundConnectionService {
  int starts = 0;
  int stops = 0;
  bool running = false;

  @override
  Future<void> start() async {
    starts++;
    running = true;
  }

  @override
  Future<void> stop() async {
    stops++;
    running = false;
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
  };
}
