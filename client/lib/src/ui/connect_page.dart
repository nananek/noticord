import 'package:material_ui/material_ui.dart';

import '../app_controller.dart';
import '../theme.dart';

class ConnectPage extends StatefulWidget {
  const ConnectPage({super.key, required this.controller});

  final AppController controller;

  @override
  State<ConnectPage> createState() => _ConnectPageState();
}

class _ConnectPageState extends State<ConnectPage> {
  late final TextEditingController _urlController;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _urlController = TextEditingController(text: widget.controller.pendingBaseUrl);
  }

  @override
  void dispose() {
    _urlController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_busy) return;
    FocusScope.of(context).unfocus();
    setState(() => _busy = true);
    try {
      await widget.controller.startLogin(_urlController.text);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final controller = widget.controller;
    final waiting = controller.phase == AppPhase.waitingForBrowser;
    return Scaffold(
      backgroundColor: NoticordColors.bg,
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Container(
                padding: const EdgeInsets.all(24),
                decoration: BoxDecoration(
                  color: NoticordColors.surface,
                  border: Border.all(color: NoticordColors.line),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Container(
                          width: 40,
                          height: 40,
                          alignment: Alignment.center,
                          decoration: BoxDecoration(
                            color: NoticordColors.accent,
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: const Text(
                            'n',
                            style: TextStyle(
                              color: Colors.white,
                              fontSize: 22,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        const SizedBox(width: 12),
                        const Text(
                          'noticord',
                          style: TextStyle(
                            fontSize: 28,
                            fontWeight: FontWeight.w700,
                            color: NoticordColors.fg,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 20),
                    const Text(
                      'セルフホストの noticord サーバーに接続します。',
                      style: TextStyle(fontSize: 14, color: NoticordColors.muted),
                    ),
                    const SizedBox(height: 20),
                    TextField(
                      controller: _urlController,
                      enabled: !_busy,
                      keyboardType: TextInputType.url,
                      autocorrect: false,
                      enableSuggestions: false,
                      textInputAction: TextInputAction.done,
                      onChanged: (_) => controller.clearError(),
                      onSubmitted: (_) => _submit(),
                      decoration: const InputDecoration(
                        labelText: '接続先 URL',
                        hintText: 'https://noticord.example.com',
                      ),
                    ),
                    if (controller.error != null) ...[
                      const SizedBox(height: 8),
                      Text(
                        controller.error!,
                        style: const TextStyle(fontSize: 14, color: NoticordColors.danger),
                      ),
                    ],
                    if (waiting) ...[
                      const SizedBox(height: 12),
                      Container(
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: NoticordColors.accentSoft,
                          borderRadius: BorderRadius.circular(8),
                        ),
                        child: const Text(
                          'ブラウザでログインを完了すると、このアプリに戻ります。',
                          style: TextStyle(fontSize: 14, color: NoticordColors.fg),
                        ),
                      ),
                    ],
                    const SizedBox(height: 16),
                    SizedBox(
                      height: 44,
                      child: FilledButton(
                        onPressed: _busy ? null : _submit,
                        child: Text(
                          _busy
                              ? 'ブラウザを開いています…'
                              : waiting
                              ? 'ログインをやり直す'
                              : 'ログイン',
                        ),
                      ),
                    ),
                    const SizedBox(height: 12),
                    const Text(
                      'ログインすると端末用のトークンが安全なストレージに保存されます。',
                      style: TextStyle(fontSize: 13, color: NoticordColors.muted),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
