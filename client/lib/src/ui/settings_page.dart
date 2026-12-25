import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';

import '../app_controller.dart';
import '../notifications/fcm_service.dart';
import '../theme.dart';

class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key, required this.controller});

  final AppController controller;

  static const _reregisterLabel = '権限の確認とFCM登録を再実行';

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: NoticordColors.bg,
      appBar: AppBar(
        backgroundColor: NoticordColors.sidebar,
        foregroundColor: NoticordColors.fg,
        surfaceTintColor: Colors.transparent,
        title: const Text(
          '設定',
          style: TextStyle(
            fontSize: 20,
            fontWeight: FontWeight.w700,
            color: NoticordColors.fg,
          ),
        ),
      ),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            _SectionCard(
              title: '接続',
              children: [
                _SettingRow(
                  label: 'サーバー',
                  value: controller.session?.baseUrl ?? '未接続',
                ),
              ],
            ),
            const SizedBox(height: 16),
            _buildNotificationSection(context),
          ],
        ),
      ),
    );
  }

  Widget _buildNotificationSection(BuildContext context) {
    final fcm = controller.fcm;
    final settings = controller.notificationSettings;
    if (fcm == null && settings == null) {
      return const _SectionCard(
        title: '通知',
        children: [
          Text(
            'FCMが設定されていません。',
            style: TextStyle(fontSize: 14, color: NoticordColors.muted),
          ),
        ],
      );
    }
    return AnimatedBuilder(
      animation: Listenable.merge([fcm, settings]),
      builder: (context, _) {
        final registering =
            fcm?.registrationStatus == FcmRegistrationStatus.registering;
        return _SectionCard(
          title: '通知',
          children: [
            if (settings != null)
              _SettingSwitch(
                title: '通知',
                description: 'オフにすると、新着メッセージの通知を表示しません。',
                value: settings.enabled,
                onChanged: settings.setEnabled,
              ),
            if (settings != null) const SizedBox(height: 8),
            if (settings != null)
              _SettingSwitch(
                title: '通知音',
                description: 'オフにすると、通知を表示しても音を鳴らしません。',
                value: settings.sound,
                onChanged: settings.setSound,
              ),
            if (settings != null && fcm != null) const SizedBox(height: 8),
            if (fcm == null)
              const Text(
                'FCMが設定されていません。',
                style: TextStyle(fontSize: 14, color: NoticordColors.muted),
              )
            else ...[
              _SettingRow(
                label: 'FCM',
                value: fcm.available ? '利用可能' : '利用不可（このビルドにはFirebase設定がありません）',
              ),
              // The permission state comes from Firebase Messaging, which
              // does not run on Linux; the row would stay at 不明 forever.
              if (defaultTargetPlatform != TargetPlatform.linux)
                _SettingRow(
                  label: '通知権限',
                  value: _permissionLabel(fcm.permissionState),
                ),
              _SettingRow(
                label: 'サーバー登録',
                value: _registrationLabel(fcm.registrationStatus),
                detail: fcm.lastRegisteredAt == null
                    ? null
                    : '最終登録: ${_formatDateTime(fcm.lastRegisteredAt!)}',
              ),
              if (fcm.lastError != null) ...[
                const SizedBox(height: 4),
                Text(
                  fcm.lastError!,
                  style: TextStyle(
                    fontSize: 14,
                    color: Theme.of(context).colorScheme.error,
                  ),
                ),
              ],
              const SizedBox(height: 16),
              FilledButton(
                onPressed: registering ? null : () => _reregister(context, fcm),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    if (registering) ...[
                      const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          color: NoticordColors.fg,
                        ),
                      ),
                      const SizedBox(width: 8),
                    ],
                    const Flexible(child: Text(_reregisterLabel)),
                  ],
                ),
              ),
              const SizedBox(height: 8),
              const Text(
                '通知権限の状態を確認し、この端末をサーバーに再登録します。',
                style: TextStyle(fontSize: 13, color: NoticordColors.muted),
              ),
            ],
          ],
        );
      },
    );
  }

  Future<void> _reregister(BuildContext context, FcmService fcm) async {
    final registered = await fcm.reregister();
    if (!context.mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(registered ? '登録しました' : '登録に失敗しました')),
    );
  }

  String _permissionLabel(String? state) {
    switch (state) {
      case 'authorized':
      case 'provisional':
        return '許可';
      case 'denied':
        return '拒否';
      case 'notDetermined':
        return '未決定';
      default:
        return '不明';
    }
  }

  String _registrationLabel(FcmRegistrationStatus status) {
    switch (status) {
      case FcmRegistrationStatus.idle:
        return '未登録';
      case FcmRegistrationStatus.unavailable:
        return '利用不可';
      case FcmRegistrationStatus.registering:
        return '登録中';
      case FcmRegistrationStatus.registered:
        return '登録済み';
      case FcmRegistrationStatus.failed:
        return '失敗';
    }
  }

  String _formatDateTime(DateTime value) {
    final local = value.toLocal();
    String two(int number) => number.toString().padLeft(2, '0');
    return '${local.year}/${two(local.month)}/${two(local.day)} '
        '${two(local.hour)}:${two(local.minute)}';
  }
}

class _SettingSwitch extends StatelessWidget {
  const _SettingSwitch({
    required this.title,
    required this.description,
    required this.value,
    required this.onChanged,
  });

  final String title;
  final String description;
  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: const TextStyle(fontSize: 16, color: NoticordColors.fg),
              ),
              const SizedBox(height: 2),
              Text(
                description,
                style: const TextStyle(
                  fontSize: 13,
                  color: NoticordColors.muted,
                ),
              ),
            ],
          ),
        ),
        Switch(value: value, onChanged: onChanged),
      ],
    );
  }
}

class _SectionCard extends StatelessWidget {
  const _SectionCard({required this.title, required this.children});

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: NoticordColors.surface,
        border: Border.all(color: NoticordColors.line),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            title,
            style: const TextStyle(
              fontSize: 16,
              fontWeight: FontWeight.w700,
              color: NoticordColors.fg,
            ),
          ),
          const SizedBox(height: 12),
          ...children,
        ],
      ),
    );
  }
}

class _SettingRow extends StatelessWidget {
  const _SettingRow({required this.label, required this.value, this.detail});

  final String label;
  final String value;
  final String? detail;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 112,
            child: Text(
              label,
              style: const TextStyle(fontSize: 14, color: NoticordColors.muted),
            ),
          ),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  value,
                  style: const TextStyle(
                    fontSize: 16,
                    color: NoticordColors.fg,
                  ),
                ),
                if (detail != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(
                      detail!,
                      style: const TextStyle(
                        fontSize: 13,
                        color: NoticordColors.muted,
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
