import 'dart:convert';

int _asInt(Object? value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value) ?? fallback;
  return fallback;
}

bool _asBool(Object? value, [bool fallback = false]) {
  if (value is bool) return value;
  if (value is num) return value != 0;
  if (value is String) {
    final v = value.toLowerCase();
    return v == 'true' || v == '1';
  }
  return fallback;
}

String _asString(Object? value) => value == null ? '' : value.toString();

Map<String, dynamic> _asMap(Object? value) {
  if (value is Map<String, dynamic>) return value;
  if (value is Map) return value.map((key, v) => MapEntry(key.toString(), v));
  return const <String, dynamic>{};
}

List<Object?> _asList(Object? value) {
  if (value is List) return value;
  return const <Object?>[];
}

List<Object?> _decodeJsonList(Object? raw) {
  Object? decoded = raw;
  if (decoded is String) {
    if (decoded.trim().isEmpty) return const <Object?>[];
    try {
      decoded = jsonDecode(decoded);
    } catch (_) {
      return const <Object?>[];
    }
  }
  return _asList(decoded);
}

/// A noticord channel as returned by `GET /api/channels`.
class Channel {
  const Channel({
    required this.id,
    required this.name,
    required this.topic,
    required this.position,
    required this.groupId,
    required this.notify,
    required this.sound,
    required this.badge,
    required this.createdAt,
    this.unreadCount = 0,
    this.awaitingCount = 0,
  });

  factory Channel.fromJson(Map<String, dynamic> json) {
    return Channel(
      id: _asString(json['id']),
      name: _asString(json['name']),
      topic: _asString(json['topic']),
      position: _asInt(json['position']),
      groupId: _asString(json['group_id']),
      notify: _asBool(json['notify'], true),
      sound: _asBool(json['sound'], true),
      badge: _asBool(json['badge'], true),
      createdAt: _asInt(json['created_at']),
      unreadCount: _asInt(json['unread_count']),
      awaitingCount: _asInt(json['awaiting_count']),
    );
  }

  final String id;
  final String name;
  final String topic;
  final int position;
  final String groupId;
  final bool notify;
  final bool sound;
  final bool badge;
  final int createdAt;
  final int unreadCount;
  final int awaitingCount;

  Channel copyWith({int? unreadCount, int? awaitingCount}) {
    return Channel(
      id: id,
      name: name,
      topic: topic,
      position: position,
      groupId: groupId,
      notify: notify,
      sound: sound,
      badge: badge,
      createdAt: createdAt,
      unreadCount: unreadCount ?? this.unreadCount,
      awaitingCount: awaitingCount ?? this.awaitingCount,
    );
  }
}

/// A channel group (category) as returned by `GET /api/groups`.
class ChannelGroup {
  const ChannelGroup({
    required this.id,
    required this.name,
    required this.position,
    required this.collapsed,
    required this.createdAt,
  });

  factory ChannelGroup.fromJson(Map<String, dynamic> json) {
    return ChannelGroup(
      id: _asString(json['id']),
      name: _asString(json['name']),
      position: _asInt(json['position']),
      collapsed: _asBool(json['collapsed']),
      createdAt: _asInt(json['created_at']),
    );
  }

  final String id;
  final String name;
  final int position;
  final bool collapsed;
  final int createdAt;

  ChannelGroup copyWith({bool? collapsed}) {
    return ChannelGroup(
      id: id,
      name: name,
      position: position,
      collapsed: collapsed ?? this.collapsed,
      createdAt: createdAt,
    );
  }
}

/// An embed attached to a message. The admin API stores embeds as a JSON
/// string inside the message object, so parsing accepts both string and list.
class Embed {
  const Embed({
    required this.title,
    required this.description,
    required this.url,
    required this.color,
    required this.authorName,
    required this.footerText,
    required this.fields,
  });

  factory Embed.fromJson(Map<String, dynamic> json) {
    final author = _asMap(json['author']);
    final footer = _asMap(json['footer']);
    final fields = <EmbedField>[];
    for (final item in _asList(json['fields'])) {
      if (item is Map) {
        fields.add(EmbedField.fromJson(_asMap(item)));
      }
    }
    final colorValue = json['color'];
    return Embed(
      title: _asString(json['title']),
      description: _asString(json['description']),
      url: _asString(json['url']),
      color: colorValue is num ? colorValue.toInt() : null,
      authorName: _asString(author['name']),
      footerText: _asString(footer['text']),
      fields: fields,
    );
  }

  static List<Embed> listFromJson(Object? raw) {
    final out = <Embed>[];
    for (final item in _decodeJsonList(raw)) {
      if (item is Map) {
        out.add(Embed.fromJson(_asMap(item)));
      }
    }
    return out;
  }

  final String title;
  final String description;
  final String url;
  final int? color;
  final String authorName;
  final String footerText;
  final List<EmbedField> fields;

  bool get isEmpty =>
      title.isEmpty &&
      description.isEmpty &&
      authorName.isEmpty &&
      footerText.isEmpty &&
      fields.isEmpty;
}

class EmbedField {
  const EmbedField({required this.name, required this.value});

  factory EmbedField.fromJson(Map<String, dynamic> json) {
    return EmbedField(
      name: _asString(json['name']),
      value: _asString(json['value']),
    );
  }

  final String name;
  final String value;
}

/// One option of a string select menu (component type 3).
class ComponentOption {
  const ComponentOption({
    required this.label,
    required this.value,
    required this.description,
  });

  factory ComponentOption.fromJson(Map<String, dynamic> json) {
    return ComponentOption(
      label: _asString(json['label']),
      value: _asString(json['value']),
      description: _asString(json['description']),
    );
  }

  final String label;
  final String value;
  final String description;
}

/// One button or string select inside a Discord-style action row.
class ComponentItem {
  const ComponentItem({
    required this.type,
    required this.style,
    required this.label,
    required this.customId,
    required this.url,
    required this.disabled,
    this.placeholder = '',
    this.minValues = 1,
    this.maxValues = 1,
    this.options = const [],
  });

  factory ComponentItem.fromJson(Map<String, dynamic> json) {
    return ComponentItem(
      type: _asInt(json['type']),
      style: _asInt(json['style']),
      label: _asString(json['label']),
      customId: _asString(json['custom_id']),
      url: _asString(json['url']),
      disabled: _asBool(json['disabled']),
      placeholder: _asString(json['placeholder']),
      minValues: json['min_values'] is num
          ? (json['min_values'] as num).toInt()
          : 1,
      maxValues: json['max_values'] is num
          ? (json['max_values'] as num).toInt()
          : 1,
      options: [
        for (final o in _asList(json['options']))
          if (o is Map) ComponentOption.fromJson(_asMap(o)),
      ],
    );
  }

  final int type;
  final int style;
  final String label;
  final String customId;
  final String url;
  final bool disabled;
  final String placeholder;
  final int minValues;
  final int maxValues;
  final List<ComponentOption> options;

  bool get isButton => type == 2;
  bool get isSelect => type == 3;
  bool get isLinkButton => style == 5;
  bool get isMultiSelect => maxValues > 1;
}

/// A component row (`type == 1` is an action row).
class ComponentRow {
  const ComponentRow({required this.type, required this.items});

  factory ComponentRow.fromJson(Map<String, dynamic> json) {
    final items = <ComponentItem>[];
    for (final item in _asList(json['components'])) {
      if (item is Map) {
        items.add(ComponentItem.fromJson(_asMap(item)));
      }
    }
    return ComponentRow(type: _asInt(json['type']), items: items);
  }

  static List<ComponentRow> listFromJson(Object? raw) {
    final out = <ComponentRow>[];
    for (final item in _decodeJsonList(raw)) {
      if (item is Map) {
        out.add(ComponentRow.fromJson(_asMap(item)));
      }
    }
    return out;
  }

  final int type;
  final List<ComponentItem> items;
}

/// A message returned by the admin API and the SSE stream.
class Message {
  const Message({
    required this.id,
    required this.channelId,
    required this.username,
    required this.avatar,
    required this.content,
    required this.embeds,
    required this.components,
    required this.createdAt,
    required this.editedAt,
    this.attachmentNames = const [],
    this.readAt = 0,
    this.awaiting = false,
    this.unread = false,
  });

  factory Message.fromJson(Map<String, dynamic> json) {
    final attachmentNames = <String>[];
    for (final item in _asList(json['attachments'])) {
      if (item is Map) {
        final name = _asString(_asMap(item)['filename']).trim();
        if (name.isNotEmpty) attachmentNames.add(name);
      }
    }
    return Message(
      id: _asString(json['id']),
      channelId: _asString(json['channel_id']),
      username: _asString(json['username']),
      avatar: _asString(json['avatar']),
      content: _asString(json['content']),
      embeds: Embed.listFromJson(json['embeds']),
      components: ComponentRow.listFromJson(json['components']),
      createdAt: _asInt(json['created_at']),
      editedAt: _asInt(json['edited_at']),
      attachmentNames: attachmentNames,
      readAt: _asInt(json['read_at']),
      awaiting: _asBool(json['awaiting']),
      unread: _asBool(json['unread']),
    );
  }

  final String id;
  final String channelId;
  final String username;
  final String avatar;
  final String content;
  final List<Embed> embeds;
  final List<ComponentRow> components;
  final List<String> attachmentNames;
  final int createdAt;
  final int editedAt;
  final int readAt;
  final bool awaiting;
  final bool unread;

  Message copyWith({int? readAt, bool? awaiting, bool? unread}) {
    return Message(
      id: id,
      channelId: channelId,
      username: username,
      avatar: avatar,
      content: content,
      embeds: embeds,
      components: components,
      attachmentNames: attachmentNames,
      createdAt: createdAt,
      editedAt: editedAt,
      readAt: readAt ?? this.readAt,
      awaiting: awaiting ?? this.awaiting,
      unread: unread ?? this.unread,
    );
  }

  String get initial {
    final name = username.isEmpty ? 'noticord' : username;
    return name.substring(0, 1).toUpperCase();
  }

  /// Short text used for notification bodies.
  String get notificationBody {
    final text = content.trim();
    if (text.isNotEmpty) return text;
    for (final embed in embeds) {
      final parts = <String>[];
      if (embed.authorName.trim().isNotEmpty) {
        parts.add(embed.authorName.trim());
      }
      if (embed.title.trim().isNotEmpty) parts.add(embed.title.trim());
      if (embed.description.trim().isNotEmpty) {
        parts.add(embed.description.trim());
      }
      if (parts.isEmpty) {
        for (final field in embed.fields) {
          final name = field.name.trim();
          final value = field.value.trim();
          if (name.isNotEmpty || value.isNotEmpty) {
            parts.add('$name: $value');
          }
        }
      }
      if (parts.isNotEmpty) return parts.join('\n');
    }
    if (attachmentNames.isNotEmpty) {
      return 'Image attachment: ${attachmentNames.join(', ')}';
    }
    return '';
  }
}

/// One selectable option of a string select inside a modal.
class ModalOption {
  const ModalOption({required this.label, required this.value});

  factory ModalOption.fromJson(Map<String, dynamic> json) {
    return ModalOption(
      label: _asString(json['label']),
      value: _asString(json['value']),
    );
  }

  final String label;
  final String value;
}

/// One input field of a modal: a text input (type 4) or a string select
/// (type 3), flattened out of its action row.
class ModalField {
  const ModalField({
    required this.type,
    required this.customId,
    required this.label,
    required this.style,
    required this.required,
    required this.placeholder,
    required this.value,
    required this.minLength,
    required this.maxLength,
    required this.options,
  });

  factory ModalField.fromJson(Map<String, dynamic> json) {
    return ModalField(
      type: _asInt(json['type']),
      customId: _asString(json['custom_id']),
      label: _asString(json['label']),
      style: _asInt(json['style']),
      required: _asBool(json['required']),
      placeholder: _asString(json['placeholder']),
      value: _asString(json['value']),
      minLength: json['min_length'] is num
          ? (json['min_length'] as num).toInt()
          : null,
      maxLength: json['max_length'] is num
          ? (json['max_length'] as num).toInt()
          : null,
      options: [
        for (final o in _asList(json['options']))
          if (o is Map) ModalOption.fromJson(_asMap(o)),
      ],
    );
  }

  final int type;
  final String customId;
  final String label;
  final int style;
  final bool required;
  final String placeholder;
  final String value;
  final int? minLength;
  final int? maxLength;
  final List<ModalOption> options;

  bool get isTextInput => type == 4;
  bool get isSelect => type == 3;
  bool get isParagraph => style == 2;
}

/// A modal definition delivered by a bot as an interaction response
/// (type 9), with its fields flattened out of the action rows.
class ModalDefinition {
  const ModalDefinition({
    required this.customId,
    required this.title,
    required this.fields,
  });

  factory ModalDefinition.fromJson(Map<String, dynamic> json) {
    final fields = <ModalField>[];
    for (final row in _asList(json['components'])) {
      if (row is! Map) continue;
      for (final item in _asList(_asMap(row)['components'])) {
        if (item is Map) {
          fields.add(ModalField.fromJson(_asMap(item)));
        }
      }
    }
    return ModalDefinition(
      customId: _asString(json['custom_id']),
      title: _asString(json['title']),
      fields: fields,
    );
  }

  final String customId;
  final String title;
  final List<ModalField> fields;
}

/// A modal delivered to this client over SSE, waiting for user input.
class ModalRequest {
  const ModalRequest({required this.interactionId, required this.definition});

  /// The id of the original interaction that produced the modal. The submit
  /// endpoint is addressed by this id.
  final String interactionId;
  final ModalDefinition definition;
}
