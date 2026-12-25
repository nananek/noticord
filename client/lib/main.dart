import 'package:material_ui/material_ui.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;

import 'src/api/api_client.dart';
import 'src/app.dart';
import 'src/app_controller.dart';
import 'src/auth/auth_repository.dart';
import 'src/auth/session_store.dart';
import 'src/notifications/fcm_service.dart';
import 'src/notifications/notification_service.dart';
import 'src/notifications/notification_settings.dart';
import 'src/platform/external_browser.dart';
import 'src/realtime/realtime_client.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  registerNoticordFcmBackgroundHandler();
  final httpClient = http.Client();
  final store = SecureSessionStore(const FlutterSecureStorage());
  final browser = UrlLauncherBrowser();
  final auth = AuthRepository(
    store: store,
    browser: browser,
    httpClient: httpClient,
  );
  final notificationSettings = NotificationSettings();
  await notificationSettings.load();
  final notifier = FlutterLocalNotifier(
    isEnabled: () => notificationSettings.enabled,
    isSoundEnabled: () => notificationSettings.sound,
  );
  final controller = AppController(
    auth: auth,
    notifications: notifier,
    fcm: FcmService(notifier: notifier),
    notificationSettings: notificationSettings,
    browser: browser,
    createApi: (session) => ApiClient(
      baseUrl: session.baseUrl,
      token: session.token,
      httpClient: httpClient,
    ),
    createEvents: (session, api) => RealtimeClient(
      httpClient: httpClient,
      uri: api.endpoint('/api/events'),
      token: session.token,
    ).connect(),
  );
  runApp(NoticordApp(controller: controller));
}
