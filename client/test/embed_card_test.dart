import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/ui/embed_card.dart';
import 'package:noticord_client/src/ui/message_content.dart';

void main() {
  testWidgets('embed description renders fenced code as a code block', (
    tester,
  ) async {
    const embed = Embed(
      title: '',
      description: '説明です\n```sh\necho hi\necho bye\n```',
      url: '',
      color: null,
      authorName: '',
      footerText: '',
      fields: [],
    );
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(body: EmbedCard(embed: embed)),
      ),
    );
    expect(find.byType(CodeBlockView), findsOneWidget);
    expect(find.text('echo hi'), findsOneWidget);
    expect(find.textContaining('```'), findsNothing);
  });

  testWidgets('embed field values render fenced code as a code block', (
    tester,
  ) async {
    const embed = Embed(
      title: '',
      description: '',
      url: '',
      color: null,
      authorName: '',
      footerText: '',
      fields: [
        EmbedField(name: 'コマンド', value: '```\nls -la\npwd\n```'),
      ],
    );
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(body: EmbedCard(embed: embed)),
      ),
    );
    expect(find.byType(CodeBlockView), findsOneWidget);
    expect(find.text('ls -la'), findsOneWidget);
  });
}
