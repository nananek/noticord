import 'package:url_launcher/url_launcher.dart';

/// Abstraction around opening a system browser so login flow is testable.
abstract class ExternalBrowser {
  Future<bool> open(Uri uri);
}

class UrlLauncherBrowser implements ExternalBrowser {
  const UrlLauncherBrowser();

  @override
  Future<bool> open(Uri uri) async {
    try {
      return await launchUrl(uri, mode: LaunchMode.externalApplication);
    } catch (_) {
      return false;
    }
  }
}
