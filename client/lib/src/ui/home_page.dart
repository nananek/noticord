import 'package:material_ui/material_ui.dart';

import '../app_controller.dart';
import '../models/models.dart';
import '../theme.dart';
import '../chat/chat_controller.dart';
import 'channel_sidebar.dart';
import 'modal_form.dart';
import 'settings_page.dart';
import 'timeline.dart';

class HomePage extends StatefulWidget {
  const HomePage({super.key, required this.controller});

  final AppController controller;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  static const double _wideBreakpoint = 760;
  final GlobalKey<ScaffoldState> _scaffoldKey = GlobalKey<ScaffoldState>();
  ChatController? _modalChat;

  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_wireModal);
    _wireModal();
  }

  @override
  void dispose() {
    widget.controller.removeListener(_wireModal);
    _modalChat?.onModal = null;
    _modalChat?.onModalClosed = null;
    super.dispose();
  }

  /// Keeps the chat controller's modal callback pointed at this page while
  /// the signed-in chat instance changes.
  void _wireModal() {
    final chat = widget.controller.chat;
    if (identical(chat, _modalChat)) return;
    _modalChat?.onModal = null;
    _modalChat?.onModalClosed = null;
    _modalChat = chat;
    chat?.onModal = _showModal;
    chat?.onModalClosed = _closeModal;
  }

  String? _openModalInteractionId;
  BuildContext? _modalDialogContext;

  Future<void> _showModal(ModalRequest request) async {
    if (!mounted) return;
    final chat = _modalChat;
    if (chat == null) return;
    _openModalInteractionId = request.interactionId;
    await showDialog<void>(
      context: context,
      builder: (dialogContext) {
        _modalDialogContext = dialogContext;
        return ModalFormDialog(
          definition: request.definition,
          onSubmit: (values) =>
              chat.submitModal(request.interactionId, values),
        );
      },
    );
    if (_openModalInteractionId == request.interactionId) {
      _openModalInteractionId = null;
      _modalDialogContext = null;
    }
  }

  /// Closes the open modal when it was answered on another client.
  void _closeModal(String interactionId) {
    if (_openModalInteractionId != interactionId) return;
    final dialogContext = _modalDialogContext;
    if (dialogContext != null && dialogContext.mounted) {
      Navigator.of(dialogContext).pop();
    }
  }

  Future<void> _handleInteract(String messageId, String customId) async {
    final chat = widget.controller.chat;
    if (chat == null) return;
    final error = await chat.interact(messageId, customId);
    if (error == null || !mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(error)));
  }

  Future<void> _openUrl(Uri uri) => widget.controller.openUrl(uri);

  void _openSettings() {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => SettingsPage(controller: widget.controller),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final controller = widget.controller;
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final chat = controller.chat;
        if (chat == null) {
          return const Scaffold(
            backgroundColor: NoticordColors.bg,
            body: Center(child: CircularProgressIndicator(color: NoticordColors.accent)),
          );
        }
        return AnimatedBuilder(
          animation: chat,
          builder: (context, _) {
            final baseUrl = controller.session?.baseUrl ?? chat.api.baseUrl;
            return LayoutBuilder(
              builder: (context, constraints) {
                final wide = constraints.maxWidth >= _wideBreakpoint;
                final timeline = Timeline(
                  chat: chat,
                  onInteract: _handleInteract,
                  onOpenUrl: _openUrl,
                );
                if (wide) {
                  return Scaffold(
                    backgroundColor: NoticordColors.bg,
                    body: Row(
                      children: [
                        Container(
                          width: 300,
                          decoration: const BoxDecoration(
                            color: NoticordColors.sidebar,
                            border: Border(
                              right: BorderSide(color: NoticordColors.line),
                            ),
                          ),
                          child: SafeArea(
                            right: false,
                            child: ChannelSidebar(
                              chat: chat,
                              baseUrl: baseUrl,
                              onLogout: controller.logout,
                              onOpenSettings: _openSettings,
                            ),
                          ),
                        ),
                        Expanded(
                          child: Column(
                            children: [
                              _Header(channel: chat.selected),
                              const Divider(height: 1, color: NoticordColors.line),
                              Expanded(child: timeline),
                            ],
                          ),
                        ),
                      ],
                    ),
                  );
                }
                return Scaffold(
                  key: _scaffoldKey,
                  backgroundColor: NoticordColors.bg,
                  drawer: Drawer(
                    backgroundColor: NoticordColors.sidebar,
                    child: SafeArea(
                      right: false,
                      child: ChannelSidebar(
                        chat: chat,
                        baseUrl: baseUrl,
                        onLogout: controller.logout,
                        onOpenSettings: () {
                          _scaffoldKey.currentState?.closeDrawer();
                          _openSettings();
                        },
                        onChannelSelected: () => _scaffoldKey.currentState?.closeDrawer(),
                      ),
                    ),
                  ),
                  body: SafeArea(
                    bottom: false,
                    child: Column(
                      children: [
                        _Header(
                          channel: chat.selected,
                          onMenu: () => _scaffoldKey.currentState?.openDrawer(),
                        ),
                        const Divider(height: 1, color: NoticordColors.line),
                        Expanded(child: timeline),
                      ],
                    ),
                  ),
                );
              },
            );
          },
        );
      },
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.channel, this.onMenu});

  final Channel? channel;
  final VoidCallback? onMenu;

  @override
  Widget build(BuildContext context) {
    final current = channel;
    return Container(
      height: 64,
      padding: EdgeInsets.only(left: onMenu == null ? 16 : 4, right: 16),
      child: Row(
        children: [
          if (onMenu != null)
            IconButton(
              onPressed: onMenu,
              tooltip: 'チャンネル',
              icon: const Icon(Icons.menu, color: NoticordColors.fg),
            ),
          Expanded(
            child: Row(
              children: [
                if (current == null)
                  const Text(
                    'noticord',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                      color: NoticordColors.fg,
                    ),
                  )
                else ...[
                  const Text(
                    '#',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                      color: NoticordColors.muted,
                    ),
                  ),
                  const SizedBox(width: 4),
                  Flexible(
                    child: Text(
                      current.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w700,
                        color: NoticordColors.fg,
                      ),
                    ),
                  ),
                  if (current.topic.isNotEmpty) ...[
                    const SizedBox(width: 8),
                    Flexible(
                      child: Container(
                        padding: const EdgeInsets.only(left: 8),
                        decoration: const BoxDecoration(
                          border: Border(
                            left: BorderSide(color: NoticordColors.line),
                          ),
                        ),
                        child: Text(
                          current.topic,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 14,
                            color: NoticordColors.muted,
                          ),
                        ),
                      ),
                    ),
                  ],
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}
