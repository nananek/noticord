import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import '../models/models.dart';

/// Base error for API failures. Messages never include credentials or tokens.
class ApiException implements Exception {
  const ApiException(this.message, {this.statusCode});

  final String message;
  final int? statusCode;

  @override
  String toString() => 'ApiException($statusCode): $message';
}

/// Raised when the server rejects the device token (HTTP 401).
class UnauthorizedException implements Exception {
  const UnauthorizedException();

  @override
  String toString() => 'UnauthorizedException';
}

/// Raised when a component interaction could not be delivered.
class InteractionException extends ApiException {
  const InteractionException(this.code, {super.statusCode}) : super(code);

  /// Machine-readable error from the server, e.g. `bot_not_connected`.
  final String code;
}

/// Thin client for the noticord admin API using a device bearer token.
class ApiClient {
  ApiClient({
    required String baseUrl,
    required this.token,
    http.Client? httpClient,
  }) : baseUrl = normalizeBaseUrl(baseUrl),
       _client = httpClient ?? http.Client(),
       _ownsClient = httpClient == null;

  final String baseUrl;
  final String token;
  final http.Client _client;
  final bool _ownsClient;

  /// Normalizes a user-entered server URL: validates scheme/host and removes
  /// trailing slashes so endpoints can be joined with a leading `/`.
  static String normalizeBaseUrl(String raw) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) {
      throw const ApiException('接続先 URL を入力してください');
    }
    final uri = Uri.tryParse(trimmed);
    if (uri == null || (uri.scheme != 'http' && uri.scheme != 'https') || uri.host.isEmpty) {
      throw const ApiException('http:// または https:// で始まる URL を入力してください');
    }
    if (uri.userInfo.isNotEmpty || uri.hasQuery || uri.hasFragment) {
      throw const ApiException('接続先 URL に認証情報やクエリは含められません');
    }
    var path = uri.path;
    while (path.endsWith('/')) {
      path = path.substring(0, path.length - 1);
    }
    final normalized = uri.replace(path: path, query: null, fragment: null);
    final text = normalized.toString();
    return text.endsWith('/') ? text.substring(0, text.length - 1) : text;
  }

  /// Builds an absolute URL for a path such as `/api/channels`.
  Uri endpoint(String path, [Map<String, String>? query]) {
    final uri = Uri.parse('$baseUrl$path');
    if (query == null || query.isEmpty) return uri;
    return uri.replace(queryParameters: query);
  }

  Map<String, String> get headers => {
    'Authorization': 'Bearer $token',
    'Accept': 'application/json',
  };

  void close() {
    if (_ownsClient) _client.close();
  }

  Future<dynamic> _requestJson(
    String method,
    String path, {
    Map<String, String>? query,
    Object? body,
  }) async {
    final uri = endpoint(path, query);
    final requestHeaders = Map<String, String>.from(headers);
    if (body != null) requestHeaders['Content-Type'] = 'application/json';
    http.Response response;
    try {
      switch (method) {
        case 'GET':
          response = await _client.get(uri, headers: requestHeaders);
        case 'POST':
          response = await _client.post(
            uri,
            headers: requestHeaders,
            body: body == null ? null : jsonEncode(body),
          );
        case 'PATCH':
          response = await _client.patch(
            uri,
            headers: requestHeaders,
            body: body == null ? null : jsonEncode(body),
          );
        case 'DELETE':
          response = await _client.delete(
            uri,
            headers: requestHeaders,
            body: body == null ? null : jsonEncode(body),
          );
        default:
          throw UnsupportedError('unsupported method: $method');
      }
    } on TimeoutException {
      throw const ApiException('サーバーの応答がありませんでした');
    } on http.ClientException {
      throw const ApiException('サーバーに接続できませんでした');
    }
    return _decode(response);
  }

  dynamic _decode(http.Response response) {
    if (response.statusCode == 401) {
      throw const UnauthorizedException();
    }
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw ApiException(_errorMessage(response), statusCode: response.statusCode);
    }
    if (response.bodyBytes.isEmpty) return null;
    final text = utf8.decode(response.bodyBytes, allowMalformed: true);
    if (text.trim().isEmpty) return null;
    try {
      return jsonDecode(text);
    } catch (_) {
      throw const ApiException('サーバーの応答を解釈できませんでした');
    }
  }

  String _errorMessage(http.Response response) {
    try {
      final text = utf8.decode(response.bodyBytes, allowMalformed: true);
      final decoded = jsonDecode(text);
      if (decoded is Map && decoded['error'] is String) {
        return decoded['error'] as String;
      }
    } catch (_) {
      // Fall through to a generic status message.
    }
    return 'HTTP ${response.statusCode}';
  }

  List<T> _parseList<T>(dynamic data, T Function(Map<String, dynamic>) parse) {
    if (data is! List) return <T>[];
    final out = <T>[];
    for (final item in data) {
      if (item is Map) {
        out.add(parse(item.cast<String, dynamic>()));
      }
    }
    return out;
  }

  Future<List<Channel>> fetchChannels() async {
    final data = await _requestJson('GET', '/api/channels');
    return _parseList(data, Channel.fromJson);
  }

  Future<List<ChannelGroup>> fetchGroups() async {
    final data = await _requestJson('GET', '/api/groups');
    return _parseList(data, ChannelGroup.fromJson);
  }

  Future<List<Message>> fetchMessages(String channelId, {int limit = 500}) async {
    final data = await _requestJson(
      'GET',
      '/api/channels/${Uri.encodeComponent(channelId)}/messages',
      query: {'limit': '$limit'},
    );
    return _parseList(data, Message.fromJson);
  }

  /// Sends a component interaction (button press or string select). The PWA
  /// posts `{custom_id, values}` to the same endpoint with the numeric message
  /// id from the admin API. Buttons omit `values`.
  Future<void> interact(
    String messageId,
    String customId, [
    List<String>? values,
  ]) async {
    try {
      final body = <String, dynamic>{'custom_id': customId};
      if (values != null && values.isNotEmpty) body['values'] = values;
      await _requestJson(
        'POST',
        '/api/messages/${Uri.encodeComponent(messageId)}/interact',
        body: body,
      );
    } on ApiException catch (error) {
      if (error.statusCode == 503) {
        throw InteractionException(error.message, statusCode: 503);
      }
      rethrow;
    }
  }

  /// Submits a modal's values (`POST /api/interactions/{id}/submit`). The id
  /// is the original interaction that produced the modal.
  Future<void> submitModal(
    String interactionId,
    Map<String, String> values,
  ) async {
    try {
      await _requestJson(
        'POST',
        '/api/interactions/${Uri.encodeComponent(interactionId)}/submit',
        body: {'values': values},
      );
    } on ApiException catch (error) {
      throw InteractionException(error.message, statusCode: error.statusCode);
    }
  }

  /// Marks a message as read (`POST /api/messages/{id}/read`).
  Future<void> markMessageRead(String messageId) async {
    await _requestJson(
      'POST',
      '/api/messages/${Uri.encodeComponent(messageId)}/read',
    );
  }

  /// Marks a message as unread (`POST /api/messages/{id}/unread`).
  Future<void> markMessageUnread(String messageId) async {
    await _requestJson(
      'POST',
      '/api/messages/${Uri.encodeComponent(messageId)}/unread',
    );
  }

  /// Deletes a message (`DELETE /api/messages/{id}`).
  Future<void> deleteMessage(String messageId) async {
    await _requestJson(
      'DELETE',
      '/api/messages/${Uri.encodeComponent(messageId)}',
    );
  }

  /// Permanently deletes read, non-awaiting messages in a channel
  /// (`POST /api/channels/{id}/archive`) and returns the deleted count.
  Future<int> archiveReadMessages(String channelId) async {
    final data = await _requestJson(
      'POST',
      '/api/channels/${Uri.encodeComponent(channelId)}/archive',
    );
    if (data is Map && data['deleted'] is num) {
      return (data['deleted'] as num).toInt();
    }
    return 0;
  }

  /// Marks a channel as read (`POST /api/channels/{id}/read`). The server
  /// marks all unread messages read and dismisses the channel's notifications.
  Future<void> markChannelRead(String channelId) async {
    await _requestJson(
      'POST',
      '/api/channels/${Uri.encodeComponent(channelId)}/read',
    );
  }

  /// Dismisses a channel's active FCM notifications without changing message
  /// read state (`POST /api/channels/{id}/dismiss`).
  Future<void> dismissChannelNotifications(String channelId) async {
    await _requestJson(
      'POST',
      '/api/channels/${Uri.encodeComponent(channelId)}/dismiss',
    );
  }

  /// Registers this device's FCM token (`POST /api/push/fcm/register`).
  Future<void> registerFcmToken(String token) async {
    await _requestJson(
      'POST',
      '/api/push/fcm/register',
      body: {'token': token, 'data_only': true},
    );
  }

  /// Removes this device's FCM token (`DELETE /api/push/fcm/register`).
  Future<void> unregisterFcmToken(String token) async {
    await _requestJson(
      'DELETE',
      '/api/push/fcm/register',
      body: {'token': token},
    );
  }

  /// Persists a group fold state (`PATCH /api/groups/{id}`).
  Future<void> setGroupCollapsed(String groupId, bool collapsed) async {
    await _requestJson(
      'PATCH',
      '/api/groups/${Uri.encodeComponent(groupId)}',
      body: {'collapsed': collapsed},
    );
  }
}
