import 'dart:async';

import 'package:app_links/app_links.dart';
import 'package:material_ui/material_ui.dart';

import 'app_controller.dart';
import 'theme.dart';
import 'ui/connect_page.dart';
import 'ui/home_page.dart';

class NoticordApp extends StatefulWidget {
  const NoticordApp({super.key, required this.controller});

  final AppController controller;

  @override
  State<NoticordApp> createState() => _NoticordAppState();
}

class _NoticordAppState extends State<NoticordApp> with WidgetsBindingObserver {
  StreamSubscription<Uri>? _linkSubscription;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    unawaited(widget.controller.initialize());
    _listenLinks();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    widget.controller.handleLifecycleState(state);
  }

  void _listenLinks() {
    try {
      // uriLinkStream emits the initial link (when the app was launched from
      // noticord://auth) as well as links received while running.
      _linkSubscription = AppLinks().uriLinkStream.listen(
        (uri) {
          if (mounted) unawaited(widget.controller.handleUri(uri));
        },
        onError: (Object _) {
          // Deep link support is unavailable on this platform.
        },
      );
    } catch (_) {
      // Ignore platforms without deep link support.
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _linkSubscription?.cancel();
    widget.controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'noticord',
      debugShowCheckedModeBanner: false,
      theme: buildNoticordTheme(),
      locale: const Locale('ja'),
      supportedLocales: const [Locale('ja')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      home: AnimatedBuilder(
        animation: widget.controller,
        builder: (context, _) {
          final controller = widget.controller;
          if (controller.phase == AppPhase.restoring) {
            return const Scaffold(
              backgroundColor: NoticordColors.bg,
              body: Center(child: CircularProgressIndicator(color: NoticordColors.accent)),
            );
          }
          if (controller.phase == AppPhase.home && controller.chat != null) {
            return HomePage(
              key: ValueKey('home-${controller.session?.baseUrl ?? ''}'),
              controller: controller,
            );
          }
          return ConnectPage(controller: controller);
        },
      ),
    );
  }
}
