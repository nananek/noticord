import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/theme.dart';
import 'package:noticord_client/src/ui/component_buttons.dart';

Message _messageWithSelect({
  int maxValues = 1,
  int minValues = 1,
  String customId = 'v',
}) {
  return Message.fromJson({
    'id': 7,
    'channel_id': 'c1',
    'username': 'bot',
    'content': 'choose',
    'embeds': '[]',
    'components':
        '[{"type":1,"components":[{"type":3,"custom_id":"$customId","placeholder":"選んでください","min_values":$minValues,"max_values":$maxValues,"options":[{"label":"Zero","value":"0","description":"最初"},{"label":"One","value":"1"},{"label":"Two","value":"2"}]}]}]',
    'created_at': 1700000000,
  });
}

void main() {
  test('parses type 3 component fields and options', () {
    final message = _messageWithSelect(maxValues: 2);
    final item = message.components.single.items.single;
    expect(item.isSelect, isTrue);
    expect(item.customId, 'v');
    expect(item.placeholder, '選んでください');
    expect(item.minValues, 1);
    expect(item.maxValues, 2);
    expect(item.isMultiSelect, isTrue);
    expect(item.options, hasLength(3));
    expect(item.options.first.label, 'Zero');
    expect(item.options.first.value, '0');
    expect(item.options.first.description, '最初');
  });

  testWidgets('single select sends the selected value immediately', (
    tester,
  ) async {
    final message = _messageWithSelect();
    String? sentId;
    String? sentCustomId;
    List<String>? sentValues;

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: ComponentButtons(
            messageId: message.id,
            rows: message.components,
            onInteract: (messageId, customId, values) async {
              sentId = messageId;
              sentCustomId = customId;
              sentValues = values;
            },
            onOpenUrl: (_) async {},
          ),
        ),
      ),
    );

    expect(find.text('選んでください'), findsOneWidget);
    await tester.tap(find.byType(DropdownButtonFormField<String>));
    await tester.pumpAndSettle();
    expect(find.text('Zero — 最初'), findsOneWidget);
    await tester.tap(find.text('Zero — 最初').last);
    await tester.pumpAndSettle();
    expect(sentId, '7');
    expect(sentCustomId, 'v');
    expect(sentValues, ['0']);
  });

  testWidgets('multi select collects values and respects max_values', (
    tester,
  ) async {
    final message = _messageWithSelect(maxValues: 2);
    List<String>? sentValues;

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: ComponentButtons(
            messageId: message.id,
            rows: message.components,
            onInteract: (_, _, values) async {
              sentValues = values;
            },
            onOpenUrl: (_) async {},
          ),
        ),
      ),
    );

    expect(find.text('選んでください'), findsOneWidget);
    expect(find.text('最初'), findsOneWidget);
    final submit = find.widgetWithText(FilledButton, '送信');
    expect(tester.widget<FilledButton>(submit).onPressed, isNull);

    await tester.tap(find.text('Zero'));
    await tester.pump();
    expect(tester.widget<FilledButton>(submit).onPressed, isNotNull);
    await tester.tap(find.text('One'));
    await tester.pump();
    // max_values=2 を超える 3 件目は選択できない。
    await tester.tap(find.text('Two'));
    await tester.pump();
    await tester.tap(submit);
    await tester.pumpAndSettle();
    expect(sentValues, ['0', '1']);
  });

  testWidgets('multi select does not double submit while in flight', (
    tester,
  ) async {
    final message = _messageWithSelect(maxValues: 2);
    final completer = Completer<void>();
    var calls = 0;

    await tester.pumpWidget(
      MaterialApp(
        theme: buildNoticordTheme(),
        home: Scaffold(
          body: ComponentButtons(
            messageId: message.id,
            rows: message.components,
            onInteract: (_, _, values) {
              calls++;
              return completer.future;
            },
            onOpenUrl: (_) async {},
          ),
        ),
      ),
    );

    await tester.tap(find.text('Zero'));
    await tester.pump();
    final submit = find.widgetWithText(FilledButton, '送信');
    await tester.tap(submit);
    await tester.pump();
    expect(calls, 1);
    expect(tester.widget<FilledButton>(submit).onPressed, isNull);
    await tester.tap(submit, warnIfMissed: false);
    await tester.pump();
    expect(calls, 1);
    completer.complete();
    await tester.pumpAndSettle();
  });
}
