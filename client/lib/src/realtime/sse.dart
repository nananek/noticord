import 'dart:convert';

import '../models/models.dart';

/// A single SSE event (event name defaults to `message`).
class SseEvent {
  const SseEvent({this.event, required this.data});

  final String? event;
  final String data;
}

/// Incremental SSE parser. Feed decoded text chunks and collect events when a
/// blank line terminates the current frame. Comment lines (`: keepalive`) are
/// ignored.
class SseDecoder {
  String _buffer = '';
  String? _event;
  final List<String> _data = [];

  List<SseEvent> add(String chunk) {
    _buffer += chunk;
    final out = <SseEvent>[];
    while (true) {
      final newline = _buffer.indexOf('\n');
      if (newline < 0) break;
      var line = _buffer.substring(0, newline);
      _buffer = _buffer.substring(newline + 1);
      if (line.endsWith('\r')) line = line.substring(0, line.length - 1);
      if (line.isEmpty) {
        final event = _dispatch();
        if (event != null) out.add(event);
        continue;
      }
      if (line.startsWith(':')) continue;
      final colon = line.indexOf(':');
      final field = colon < 0 ? line : line.substring(0, colon);
      var value = colon < 0 ? '' : line.substring(colon + 1);
      if (value.startsWith(' ')) value = value.substring(1);
      if (field == 'event') {
        _event = value;
      } else if (field == 'data') {
        _data.add(value);
      }
    }
    return out;
  }

  SseEvent? _dispatch() {
    if (_data.isEmpty) {
      _event = null;
      return null;
    }
    final event = SseEvent(event: _event, data: _data.join('\n'));
    _event = null;
    _data.clear();
    return event;
  }
}

enum RealtimeEventType { message, update, delete, read, modal }

/// A parsed event from `GET /api/events`.
class RealtimeEvent {
  const RealtimeEvent({
    required this.type,
    required this.channelId,
    this.message,
    this.deletedId,
    this.readId,
    this.readAll = false,
    this.readUnread = false,
    this.bulkDelete = false,
    this.modal,
  });

  final RealtimeEventType type;
  final String channelId;
  final Message? message;
  final String? deletedId;
  final String? readId;
  final bool readAll;
  final bool readUnread;
  final bool bulkDelete;
  final ModalRequest? modal;

  /// Parses the server payload `{type, channel_id, data}`. Returns null for
  /// connection markers such as the initial `ready` event.
  static RealtimeEvent? parse(SseEvent sse) {
    if (sse.event != null && sse.event != 'message') return null;
    if (sse.data.trim().isEmpty) return null;
    Object? decoded;
    try {
      decoded = jsonDecode(sse.data);
    } catch (_) {
      return null;
    }
    if (decoded is! Map) return null;
    final map = decoded.cast<String, dynamic>();
    final type = map['type'];
    final channelId = map['channel_id'] == null ? '' : map['channel_id'].toString();
    if (channelId.isEmpty) return null;
    final data = map['data'];
    switch (type) {
      case 'message':
        if (data is! Map) return null;
        return RealtimeEvent(
          type: RealtimeEventType.message,
          channelId: channelId,
          message: Message.fromJson(data.cast<String, dynamic>()),
        );
      case 'update':
        if (data is! Map) return null;
        return RealtimeEvent(
          type: RealtimeEventType.update,
          channelId: channelId,
          message: Message.fromJson(data.cast<String, dynamic>()),
        );
      case 'delete':
        String? deletedId;
        var bulkDelete = false;
        if (data is Map) {
          if (data['id'] != null) deletedId = data['id'].toString();
          bulkDelete = data['bulk'] == true;
        }
        return RealtimeEvent(
          type: RealtimeEventType.delete,
          channelId: channelId,
          deletedId: deletedId,
          bulkDelete: bulkDelete,
        );
      case 'read':
        var readAll = false;
        var readUnread = false;
        String? readId;
        if (data is Map) {
          readAll = data['all'] == true;
          readUnread = data['unread'] == true;
          if (data['id'] != null) readId = data['id'].toString();
        }
        return RealtimeEvent(
          type: RealtimeEventType.read,
          channelId: channelId,
          readId: readId,
          readAll: readAll,
          readUnread: readUnread,
        );
      case 'modal':
        if (data is! Map) return null;
        final modalRaw = data['modal'];
        if (modalRaw is! Map) return null;
        final interactionId = data['interaction_id']?.toString() ?? '';
        if (interactionId.isEmpty) return null;
        return RealtimeEvent(
          type: RealtimeEventType.modal,
          channelId: channelId,
          modal: ModalRequest(
            interactionId: interactionId,
            definition: ModalDefinition.fromJson(
              modalRaw.cast<String, dynamic>(),
            ),
          ),
        );
      default:
        return null;
    }
  }
}
