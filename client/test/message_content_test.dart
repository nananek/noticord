import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/ui/discord_timestamp.dart';
import 'package:noticord_client/src/ui/message_content.dart';

void main() {
  group('parseMessageContent', () {
    test('plain text stays one text segment', () {
      final segments = parseMessageContent('hello world');
      expect(segments, hasLength(1));
      expect(segments.single, isA<TextSegment>());
    });

    test('fenced block becomes a code segment with language', () {
      final segments = parseMessageContent(
        'before\n```dart\nprint(1);\nprint(2);\n```\nafter',
      );
      expect(segments, hasLength(3));
      final code = segments[1] as CodeSegment;
      expect(code.lang, 'dart');
      expect(code.code, 'print(1);\nprint(2);\n');
    });

    test('unterminated fence still becomes a code segment', () {
      final segments = parseMessageContent('```\ncode only');
      expect(segments.whereType<CodeSegment>(), hasLength(1));
    });
  });


  group('parseInlineMarkdown', () {
    test('plain text stays one text segment', () {
      final segments = parseInlineMarkdown('hello ** world');
      expect(segments, hasLength(1));
      expect(segments.single, isA<InlineText>());
    });

    test('bold, italic, underline and strike parse as containers', () {
      final bold = parseInlineMarkdown('**太字**').single as InlineBold;
      expect((bold.children.single as InlineText).text, '太字');
      expect(parseInlineMarkdown('*斜体*').single, isA<InlineItalic>());
      expect(parseInlineMarkdown('__下線__').single, isA<InlineUnderline>());
      expect(parseInlineMarkdown('~~取消~~').single, isA<InlineStrike>());
    });

    test('inline code stays literal', () {
      final code = parseInlineMarkdown('`**not bold**`').single as InlineCode;
      expect(code.text, '**not bold**');
    });

    test('link parses label children and url', () {
      final link =
          parseInlineMarkdown('[**文書**](https://example.com)').single
              as InlineLink;
      expect(link.url, 'https://example.com');
      expect(link.children.single, isA<InlineBold>());
    });

    test('containers nest', () {
      final bold = parseInlineMarkdown('**a `b` c**').single as InlineBold;
      expect(bold.children, hasLength(3));
      expect(bold.children[1], isA<InlineCode>());
    });

    test('discord timestamps become formatted text', () {
      final segment = parseInlineMarkdown('<t:1700000000>').single;
      expect(segment, isA<InlineText>());
      expect(
        (segment as InlineText).text,
        formatDiscordTimestamp(1700000000, null),
      );
    });
  });

  testWidgets('inline markdown renders bold and code spans', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: InlineMarkdownText(
            text: '**太字** と `code` です',
            style: TextStyle(fontSize: 16),
          ),
        ),
      ),
    );
    final rich = tester.widget<Text>(find.byType(Text).first);
    final spans = <TextSpan>[];
    void walk(InlineSpan span) {
      if (span is TextSpan) {
        spans.add(span);
        span.children?.forEach(walk);
      }
    }

    walk(rich.textSpan!);
    final bold = spans.firstWhere((s) => s.text == '太字');
    expect(bold.style?.fontWeight, FontWeight.w700);
    final code = spans.firstWhere((s) => s.text == 'code');
    expect(code.style?.fontFamily, 'monospace');
  });
  testWidgets('code block shows line numbers and opens full text in a dialog', (
    tester,
  ) async {
    final long = List.generate(15, (i) => 'line ${i + 1}').join('\n');
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: CodeBlockView(lang: 'sh', code: long),
        ),
      ),
    );
    expect(find.text('全文を表示（全 15 行）'), findsOneWidget);
    expect(find.text('line 12'), findsOneWidget);
    expect(find.text('line 13'), findsNothing);
    expect(find.text('1'), findsOneWidget);
    expect(find.text('12'), findsOneWidget);

    await tester.tap(find.text('全文を表示（全 15 行）'));
    await tester.pumpAndSettle();
    final dialog = find.byType(Dialog);
    expect(dialog, findsOneWidget);
    expect(
      find.descendant(of: dialog, matching: find.text('line 13')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: dialog, matching: find.text('line 15')),
      findsOneWidget,
    );

    await tester.tap(
      find.descendant(of: dialog, matching: find.text('閉じる')),
    );
    await tester.pumpAndSettle();
    expect(find.byType(Dialog), findsNothing);
    expect(find.text('line 13'), findsNothing);
  });

  testWidgets('single-line code block has no line numbers', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: CodeBlockView(lang: '', code: 'one liner'),
        ),
      ),
    );
    expect(find.text('one liner'), findsOneWidget);
    expect(find.text('1'), findsNothing);
  });
  testWidgets('long lines wrap instead of scrolling sideways', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: SizedBox(
            width: 200,
            child: CodeBlockView(
              lang: '',
              code: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\nsecond line',
            ),
          ),
        ),
      ),
    );
    expect(find.byType(SingleChildScrollView), findsNothing);
    final size = tester.getSize(find.byType(CodeBlockView));
    expect(size.height, greaterThan(70));
  });
}
