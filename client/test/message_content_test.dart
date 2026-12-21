import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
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
