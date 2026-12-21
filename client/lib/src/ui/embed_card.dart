import 'package:material_ui/material_ui.dart';

import '../models/models.dart';
import 'discord_timestamp.dart';
import '../theme.dart';

class EmbedCard extends StatelessWidget {
  const EmbedCard({super.key, required this.embed});

  final Embed embed;

  Color get _accent {
    final value = embed.color;
    if (value == null || value <= 0) return NoticordColors.lineStrong;
    return Color(0xFF000000 | (value & 0xFFFFFF));
  }

  @override
  Widget build(BuildContext context) {
    if (embed.isEmpty) return const SizedBox.shrink();
    return Container(
      margin: const EdgeInsets.only(top: 8),
      constraints: const BoxConstraints(maxWidth: 560),
      decoration: BoxDecoration(
        color: NoticordColors.surface,
        border: Border.all(color: NoticordColors.line),
        borderRadius: BorderRadius.circular(8),
      ),
      clipBehavior: Clip.antiAlias,
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(width: 4, color: _accent),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 12, 16, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (embed.authorName.isNotEmpty)
                      Text(
                        embed.authorName,
                        style: const TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: NoticordColors.muted,
                        ),
                      ),
                    if (embed.title.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(
                          renderDiscordTimestamps(embed.title),
                          style: const TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                            height: 1.4,
                            color: NoticordColors.fg,
                          ),
                        ),
                      ),
                    if (embed.description.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(
                          renderDiscordTimestamps(embed.description),
                          style: const TextStyle(
                            fontSize: 16,
                            height: 1.6,
                            color: NoticordColors.fg,
                          ),
                        ),
                      ),
                    for (final field in embed.fields)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            if (field.name.isNotEmpty)
                              Text(
                                field.name,
                                style: const TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w700,
                                  color: NoticordColors.fg,
                                ),
                              ),
                            if (field.value.isNotEmpty)
                              Text(
                                renderDiscordTimestamps(field.value),
                                style: const TextStyle(
                                  fontSize: 16,
                                  height: 1.5,
                                  color: NoticordColors.fg,
                                ),
                              ),
                          ],
                        ),
                      ),
                    if (embed.footerText.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text(
                          embed.footerText,
                          style: const TextStyle(fontSize: 14, color: NoticordColors.muted),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
