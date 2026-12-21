import 'package:material_ui/material_ui.dart';

import '../theme.dart';
import 'discord_timestamp.dart';

/// Number of lines above which a code block starts out collapsed.
const codeBlockCollapseLines = 12;

/// A parsed piece of a message body: plain text or a fenced code block.
sealed class ContentSegment {
  const ContentSegment();
}

class TextSegment extends ContentSegment {
  const TextSegment(this.text);
  final String text;
}

class CodeSegment extends ContentSegment {
  const CodeSegment(this.lang, this.code);
  final String lang;
  final String code;
}

/// Splits a message body into text and fenced code block segments,
/// mirroring the Web front-end's fence handling.
List<ContentSegment> parseMessageContent(String src) {
  final fence = RegExp(r'```([^\n`]*)\n([\s\S]*?)(?:```|$)');
  final segments = <ContentSegment>[];
  var last = 0;
  for (final m in fence.allMatches(src)) {
    if (m.start > last) segments.add(TextSegment(src.substring(last, m.start)));
    segments.add(CodeSegment(m.group(1)!.trim(), m.group(2)!));
    last = m.end;
  }
  if (last < src.length) segments.add(TextSegment(src.substring(last)));
  if (segments.isEmpty) segments.add(TextSegment(src));
  return segments;
}

/// Renders a message body: plain text with Discord timestamps plus
/// styled code blocks (line numbers, horizontal scrolling, collapsing
/// of long blocks), matching the Web front-end.
class MessageContent extends StatelessWidget {
  const MessageContent({super.key, required this.content});

  final String content;

  @override
  Widget build(BuildContext context) {
    final children = <Widget>[];
    for (final segment in parseMessageContent(content)) {
      switch (segment) {
        case TextSegment(:final text):
          if (text.trim().isNotEmpty) {
            children.add(
              Text(
                renderDiscordTimestamps(text.trim()),
                style: const TextStyle(
                  fontSize: 16,
                  height: 1.6,
                  color: NoticordColors.fg,
                ),
              ),
            );
          }
        case CodeSegment(:final lang, :final code):
          children.add(
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: CodeBlockView(lang: lang, code: code),
            ),
          );
      }
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: children,
    );
  }
}

/// A single fenced code block with an optional language label, line
/// numbers for multi-line blocks and a collapsed preview for long
/// ones. Long blocks are read in full in a modal dialog instead of
/// expanding inline.
class CodeBlockView extends StatelessWidget {
  const CodeBlockView({super.key, required this.lang, required this.code});

  final String lang;
  final String code;

  @override
  Widget build(BuildContext context) {
    var body = code;
    if (body.endsWith('\n')) body = body.substring(0, body.length - 1);
    final lines = body.isEmpty ? const <String>[] : body.split('\n');
    final multiLine = lines.length >= 2;
    final collapsible = lines.length > codeBlockCollapseLines;
    final visible = collapsible
        ? lines.take(codeBlockCollapseLines).toList()
        : lines;
    final numWidth = lines.length.toString().length * 8.0 + 20;

    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: NoticordColors.surfaceAlt,
        border: Border.all(color: NoticordColors.line),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (lang.isNotEmpty || collapsible)
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
              decoration: const BoxDecoration(
                border: Border(bottom: BorderSide(color: NoticordColors.line)),
              ),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    lang,
                    style: const TextStyle(
                      fontFamily: 'monospace',
                      fontSize: 12,
                      color: NoticordColors.muted,
                    ),
                  ),
                  if (collapsible)
                    TextButton(
                      onPressed: () => _showFullText(
                        context,
                        lines,
                        multiLine,
                        numWidth,
                      ),
                      style: TextButton.styleFrom(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 4,
                          vertical: 2,
                        ),
                        minimumSize: Size.zero,
                        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      ),
                      child: Text(
                        '全文を表示（全 ${lines.length} 行）',
                        style: const TextStyle(
                          fontSize: 12,
                          color: NoticordColors.accent,
                        ),
                      ),
                    ),
                ],
              ),
            ),
          _linesPadding(visible, multiLine, numWidth),
        ],
      ),
    );
  }

  /// The numbered source lines of the block, shared by the inline
  /// preview and the full-text dialog.
  Widget _linesPadding(List<String> rows, bool multiLine, double numWidth) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (var i = 0; i < rows.length; i++)
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (multiLine)
                  Container(
                    width: numWidth,
                    padding: const EdgeInsets.only(right: 12),
                    margin: const EdgeInsets.only(right: 12),
                    decoration: const BoxDecoration(
                      border: Border(
                        right: BorderSide(color: NoticordColors.line),
                      ),
                    ),
                    child: Text(
                      '${i + 1}',
                      textAlign: TextAlign.right,
                      style: const TextStyle(
                        fontFamily: 'monospace',
                        fontSize: 13,
                        height: 20 / 13,
                        color: NoticordColors.muted,
                      ),
                    ),
                  ),
                Expanded(
                  child: Padding(
                    padding: EdgeInsets.only(
                      left: multiLine ? 0 : 12,
                      right: 12,
                    ),
                    child: Text(
                      rows[i].isEmpty ? ' ' : rows[i],
                      style: const TextStyle(
                        fontFamily: 'monospace',
                        fontSize: 13,
                        height: 20 / 13,
                        color: NoticordColors.fg,
                      ),
                    ),
                  ),
                ),
              ],
            ),
        ],
      ),
    );
  }

  /// Shows the whole block in a modal dialog: monospace, numbered and
  /// scrollable, instead of expanding it inline.
  void _showFullText(
    BuildContext context,
    List<String> lines,
    bool multiLine,
    double numWidth,
  ) {
    showDialog<void>(
      context: context,
      builder: (dialogContext) => Dialog(
        backgroundColor: NoticordColors.surface,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: 880,
            maxHeight: MediaQuery.sizeOf(dialogContext).height * 0.85,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 12, 8, 8),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        lang.isEmpty ? '全文' : lang,
                        style: const TextStyle(
                          fontFamily: 'monospace',
                          fontSize: 12,
                          color: NoticordColors.muted,
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: () => Navigator.of(dialogContext).pop(),
                      child: const Text('閉じる'),
                    ),
                  ],
                ),
              ),
              Flexible(
                child: SingleChildScrollView(
                  child: _linesPadding(lines, multiLine, numWidth),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
