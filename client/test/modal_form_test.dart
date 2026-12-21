import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:noticord_client/src/models/models.dart';
import 'package:noticord_client/src/ui/modal_form.dart';

void main() {
  ModalDefinition definition() => ModalDefinition.fromJson({
    'custom_id': 'question:1',
    'title': '質問を返す',
    'components': [
      {
        'type': 1,
        'components': [
          {
            'type': 4,
            'custom_id': 'answer',
            'label': '質問',
            'style': 1,
            'required': true,
            'max_length': 100,
          },
        ],
      },
    ],
  });

  Future<void> openDialog(
    WidgetTester tester,
    Future<String?> Function(Map<String, String> values) onSubmit,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => TextButton(
            onPressed: () => showDialog<void>(
              context: context,
              builder: (_) => ModalFormDialog(
                definition: definition(),
                onSubmit: onSubmit,
              ),
            ),
            child: const Text('開く'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('開く'));
    await tester.pumpAndSettle();
    expect(find.byType(ModalFormDialog), findsOneWidget);
    expect(find.text('質問を返す'), findsOneWidget);
  }

  testWidgets('submitting returns the entered values and closes', (
    tester,
  ) async {
    Map<String, String>? submitted;
    await openDialog(tester, (values) async {
      submitted = values;
      return null;
    });
    await tester.enterText(find.byType(TextFormField), '進捗はどうですか');
    await tester.tap(find.text('送信'));
    await tester.pumpAndSettle();
    expect(submitted, {'answer': '進捗はどうですか'});
    expect(find.byType(ModalFormDialog), findsNothing);
  });

  testWidgets('a required field blocks an empty submit', (tester) async {
    var called = false;
    await openDialog(tester, (values) async {
      called = true;
      return null;
    });
    await tester.tap(find.text('送信'));
    await tester.pumpAndSettle();
    expect(called, isFalse);
    expect(find.text('必須項目です'), findsOneWidget);
  });

  testWidgets('a server error stays in the dialog', (tester) async {
    await openDialog(tester, (values) async => '送信できませんでした');
    await tester.enterText(find.byType(TextFormField), '回答');
    await tester.tap(find.text('送信'));
    await tester.pumpAndSettle();
    expect(find.byType(ModalFormDialog), findsOneWidget);
    expect(find.text('送信できませんでした'), findsOneWidget);
  });
}
