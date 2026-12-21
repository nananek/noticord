import 'package:material_ui/material_ui.dart';

import '../models/models.dart';
import '../theme.dart';

/// A form dialog for a modal delivered by a bot (interaction response
/// type 9). [onSubmit] receives the entered values keyed by custom_id and
/// returns an error message to show in the dialog, or null on success,
/// which closes the dialog.
class ModalFormDialog extends StatefulWidget {
  const ModalFormDialog({
    super.key,
    required this.definition,
    required this.onSubmit,
  });

  final ModalDefinition definition;
  final Future<String?> Function(Map<String, String> values) onSubmit;

  @override
  State<ModalFormDialog> createState() => _ModalFormDialogState();
}

class _ModalFormDialogState extends State<ModalFormDialog> {
  final _formKey = GlobalKey<FormState>();
  final Map<String, TextEditingController> _controllers = {};
  final Map<String, String> _selectValues = {};
  String? _error;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    for (final field in widget.definition.fields) {
      if (field.isTextInput) {
        _controllers[field.customId] = TextEditingController(
          text: field.value,
        );
      } else if (field.isSelect) {
        _selectValues[field.customId] = field.value.isNotEmpty
            ? field.value
            : (field.options.isNotEmpty ? field.options.first.value : '');
      }
    }
  }

  @override
  void dispose() {
    for (final controller in _controllers.values) {
      controller.dispose();
    }
    super.dispose();
  }

  Future<void> _submit() async {
    if (_submitting) return;
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final values = <String, String>{
      for (final entry in _controllers.entries) entry.key: entry.value.text,
      ..._selectValues,
    };
    setState(() {
      _submitting = true;
      _error = null;
    });
    final error = await widget.onSubmit(values);
    if (!mounted) return;
    if (error == null) {
      Navigator.of(context).pop();
    } else {
      setState(() {
        _submitting = false;
        _error = error;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: NoticordColors.surface,
      title: Text(
        widget.definition.title,
        style: const TextStyle(color: NoticordColors.fg),
      ),
      content: Form(
        key: _formKey,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final field in widget.definition.fields) _buildField(field),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    _error!,
                    style: const TextStyle(color: NoticordColors.danger),
                  ),
                ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _submitting ? null : () => Navigator.of(context).pop(),
          child: const Text('キャンセル'),
        ),
        FilledButton(
          onPressed: _submitting ? null : _submit,
          child: const Text('送信'),
        ),
      ],
    );
  }

  Widget _buildField(ModalField field) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: field.isSelect ? _buildSelect(field) : _buildText(field),
    );
  }

  Widget _buildSelect(ModalField field) {
    return DropdownButtonFormField<String>(
      initialValue: _selectValues[field.customId],
      decoration: InputDecoration(labelText: field.label),
      items: [
        for (final option in field.options)
          DropdownMenuItem(value: option.value, child: Text(option.label)),
      ],
      onChanged: _submitting
          ? null
          : (value) =>
                setState(() => _selectValues[field.customId] = value ?? ''),
      validator: (value) =>
          field.required && (value == null || value.isEmpty)
          ? '必須項目です'
          : null,
    );
  }

  Widget _buildText(ModalField field) {
    return TextFormField(
      controller: _controllers[field.customId],
      enabled: !_submitting,
      maxLength: field.maxLength,
      maxLines: field.isParagraph ? 4 : 1,
      decoration: InputDecoration(
        labelText: field.label,
        hintText: field.placeholder.isEmpty ? null : field.placeholder,
      ),
      validator: (value) {
        final text = value ?? '';
        if (field.required && text.isEmpty) return '必須項目です';
        final min = field.minLength;
        if (min != null && text.length < min) return '$min 文字以上で入力してください';
        return null;
      },
    );
  }
}
