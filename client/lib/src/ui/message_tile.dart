import 'package:material_ui/material_ui.dart';

import '../models/models.dart';
import '../theme.dart';
import 'component_buttons.dart';
import 'message_content.dart';
import 'embed_card.dart';

/// Formats unix seconds for the timeline header (`yyyy/MM/dd HH:mm:ss`).
String formatMessageTime(int unixSeconds) {
  if (unixSeconds <= 0) return '';
  final date = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  String two(int value) => value.toString().padLeft(2, '0');
  return '${date.year}/${two(date.month)}/${two(date.day)} '
      '${two(date.hour)}:${two(date.minute)}:${two(date.second)}';
}

class MessageTile extends StatelessWidget {
  const MessageTile({
    super.key,
    required this.message,
    required this.onInteract,
    required this.onOpenUrl,
  });

  final Message message;
  final InteractCallback onInteract;
  final OpenUrlCallback onOpenUrl;

  @override
  Widget build(BuildContext context) {
    final name = message.username.isEmpty ? 'noticord' : message.username;
    final time = formatMessageTime(message.createdAt);
    final embeds = message.embeds.where((embed) => !embed.isEmpty).toList();
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
      child: Stack(
        children: [
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(left: 56),
                child: Row(
                  children: [
                    Flexible(
                      child: Text(
                        name,
                        overflow: TextOverflow.ellipsis,
                        maxLines: 1,
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                          color: NoticordColors.fg,
                        ),
                      ),
                    ),
                    if (time.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(left: 8),
                        child: Text(
                          time,
                          style: const TextStyle(
                            fontSize: 14,
                            color: NoticordColors.muted,
                          ),
                        ),
                      ),
                    if (message.editedAt > 0)
                      const Padding(
                        padding: EdgeInsets.only(left: 8),
                        child: Text(
                          '編集済み',
                          style: TextStyle(
                            fontSize: 14,
                            color: NoticordColors.muted,
                          ),
                        ),
                      ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.only(left: 20),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (message.content.trim().isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 2),
                        child: MessageContent(content: message.content, onOpenUrl: onOpenUrl),
                      ),
                    for (final embed in embeds)
                      Padding(
                        // The body column starts at 20px while the avatar
                        // is 40px wide, so an embed card placed here would
                        // slide under the avatar. Shift embeds right so
                        // their left edge aligns with the name row (56px).
                        padding: const EdgeInsets.only(left: 36),
                        child: EmbedCard(embed: embed, onOpenUrl: onOpenUrl),
                      ),
                    if (message.components.isNotEmpty)
                      ComponentButtons(
                        messageId: message.id,
                        rows: message.components,
                        onInteract: onInteract,
                        onOpenUrl: onOpenUrl,
                      ),
                  ],
                ),
              ),
            ],
          ),
          Positioned(
            left: 0,
            top: 0,
            child: CircleAvatar(
              radius: 20,
              backgroundColor: NoticordColors.accentSoft,
              child: Text(
                message.initial,
                style: const TextStyle(
                  color: NoticordColors.accent,
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
