'use strict';

const $ = (id) => document.getElementById(id);

// ---- i18n ----
// サーバー(/api/me の lang)が選んだ言語で UI を切り替える。対応は en/ja のみ、既定 en。
// 文言の一部は {name} 等のプレースホルダを持ち、tr(key, {name}) で差し込む。
const I18N = {
  en: {
    'login.password_ph': 'Password',
    'login.button': 'Log in',
    'login.wrong': 'Wrong password',
    'notif.label': 'Alerts',
    'notif.enable': 'Enable notifications',
    'notif.sound': 'Notification sound',
    'notif.test': 'Send a test notification',
    'notif.disable': 'Disable notifications',
    'notif.settings': 'Notifications',
    'notif.test_label': 'Test',
    'notif.unsupported': 'Unsupported',
    'notif.on': 'Alerts ON',
    'notif.off': 'Alerts OFF',
    'logout': 'Log out',
    'sidebar.channels': 'Channels',
    'sidebar.add_channel': 'Add channel',
    'sidebar.add_group': 'Add group',
    'group.new_prompt': 'New group name',
    'group.rename_prompt': 'Group name',
    'group.menu': 'Rename / delete',
    'group.none': '(no group)',
    'confirm.delete_group': 'Delete the group "{name}"?\nIts channels will be moved out of the group (not deleted).',
    'toast.group_created': 'Group created',
    'toast.group_deleted': 'Group deleted',
    'header.menu': 'Channels',
    'ctx.menu_label': 'Channel menu',
    'ctx.settings': 'Channel settings',
    'ctx.copy_id': 'Copy channel ID',
    'ctx.copy_name': 'Copy channel name',
    'ctx.archive_read': 'Delete read messages',
    'confirm.archive_read': 'Permanently delete read messages in #{name}?\nOnly read messages that are not awaiting are deleted. This cannot be undone.',
    'toast.archive_failed': 'Could not delete read messages',
    'toast.archived': 'Deleted {count} read messages',
    'timeline.select_channel': 'Select a channel',
    'timeline.no_channels': 'Create a channel with the "+" button',
    'addch.title': 'Add channel',
    'addch.name_label': 'Channel name (lowercased; symbols become -)',
    'addch.topic_label': 'Topic (optional)',
    'addch.topic_ph': 'Server monitoring alerts',
    'common.cancel': 'Cancel',
    'common.create': 'Create',
    'common.close': 'Close',
    'common.save': 'Save',
    'common.delete': 'Delete',
    'common.copy': 'Copy',
    'app_settings.open': 'Settings',
    'app_settings.title': 'Settings',
    'app_settings.tabs_label': 'Settings sections',
    'app_settings.tab_security': 'Security',
    'app_settings.tab_bots': 'Bots',
    'app_settings.tab_devices': 'Devices',
    'app_settings.tab_notifications': 'Notifications',
    'app_settings.tab_connection': 'Connection',
    'security.login_heading': 'Login',
    'security.login_desc': 'Sign out on this device.',
    'bots.new_name_label': 'New bot name',
    'bots.new_name_ph': 'e.g. Alert helper',
    'bots.create': 'Create bot',
    'bots.empty': 'No bots yet.',
    'bots.name_aria': 'Bot name',
    'bots.id_label': 'Bot ID',
    'bots.token_issued': 'Token issued',
    'bots.token_none': 'No token',
    'bots.token_issued_at': 'Issued',
    'bots.save_name': 'Rename',
    'bots.reissue': 'Reissue token',
    'bots.issue': 'Issue token',
    'bots.delete': 'Delete',
    'bots.default_badge': 'Default',
    'bots.confirm_reissue': 'Reissue the token for "{name}"? Its old token stops working and its Gateway connection is closed.',
    'bots.confirm_delete': 'Delete the bot "{name}"? Its token stops working and its Gateway connection is closed. Past messages remain.',
    'bots.created': 'Bot created',
    'bots.renamed': 'Bot renamed',
    'bots.deleted': 'Bot deleted',
    'bots.token_issued_toast': 'Token issued for {name}',
    'bots.token_once_for': 'Token for {name} — shown only once. Copy it now.',
    'bots.name_required': 'Enter a bot name',
    'bots.name_too_long': 'The bot name is too long',
    'bots.create_failed': 'Could not create the bot',
    'bots.rename_failed': 'Could not rename the bot',
    'bots.delete_failed': 'Could not delete the bot',
    'bots.token_failed': 'Could not update the bot token',
    'connection.heading': 'Connection info',
    'connection.desc': 'Values you need to connect a bot or an AI client.',
    'connection.bot_ids_heading': 'Bot IDs (Application ID)',
    'connection.bot_ids_desc': 'Each bot has one bot ID. To connect, use the bot token and the channel ID.',
    'created.heading': 'Created #{name}',
    'created.desc': "A Webhook URL for this channel has been issued. Paste it into the Discord webhook target of the sending service.",
    'created.copy': 'Copy URL',
    'settings.heading': 'Channel settings: #{name}',
    'settings.name_label': 'Channel name',
    'settings.topic_label': 'Topic',
    'settings.group_label': 'Group',
    'settings.notify_label': 'Push notifications',
    'settings.sound_label': 'Notification sound',
    'settings.badge_label': 'Unread badge',
    'settings.delete_channel': 'Delete channel',
    'settings.webhook_heading': 'Webhook URL',
    'settings.webhook_desc': 'A Discord-compatible URL that delivers to this channel. Paste it into the webhook target of the sending service.',
    'settings.webhook_name_ph': 'Purpose (e.g. Grafana)',
    'settings.webhook_create': 'Issue',
    'settings.clear_history': 'Delete all history in this channel',
    'settings.no_channel': 'No channel selected',
    'toast.copied': 'Copied',
    'toast.copy_failed': 'Could not copy',
    'toast.add_to_home': 'First add to the Home Screen, then open from that icon',
    'toast.webpush_unsupported': 'This browser does not support Web Push',
    'toast.notif_blocked': 'Notifications are blocked. Allow them in your device settings',
    'toast.notif_denied': 'Notification permission was not granted',
    'toast.notif_enabled': 'Notifications enabled',
    'toast.subscribe_failed': 'Subscription failed: {msg}',
    'toast.notif_disabled': 'Notifications disabled',
    'toast.reorder_failed': 'Could not save the new order',
    'toast.name_required': 'Enter a name',
    'toast.create_failed': 'Could not create',
    'toast.channel_created': 'Created #{name}',
    'toast.save_failed': 'Could not save',
    'toast.saved': 'Saved',
    'toast.delete_failed': 'Could not delete',
    'toast.channel_deleted': 'Channel deleted',
    'toast.webhook_created': 'Webhook issued',
    'push.guide_ios_pwa': 'On iPhone / iPad, use the share menu’s "Add to Home Screen", <b>launch from that icon</b>, and then enable notifications. They will not fire in a Safari tab.',
    'push.guide_ios_old': 'This device cannot receive notifications. Update to iOS 16.4+ and launch from the icon added to the Home Screen.',
    'push.guide_unsupported': 'This browser does not support Web Push.',
    'push.sent': 'Sent: {sent}/{subs}{detail}',
    'push.expired': 'expired ({status})',
    'push.dev_apple': 'iPhone (apple)',
    'push.dev_fcm': 'Android/Chrome (fcm)',
    'push.dev_unknown': 'device',
    'grip.title': 'Drag to reorder',
    'msg.none': "No notifications yet.<br>Send to this channel's Webhook URL and they will show up here.",
    'msg.delete': 'Delete',
    'msg.mark_read': 'Mark as read',
    'msg.mark_unread': 'Mark as unread',
    'msg.menu_label': 'Message menu',
    'confirm.delete_message': 'Delete this message?\nThis cannot be undone.',
    'toast.message_deleted': 'Message deleted',
    'split.label': 'Resize message list and detail',
    'webhook.none': 'No webhooks yet.',
    'webhook.last_used': 'Last used {time}',
    'webhook.unused': 'Unused',
    'webhook.noname': '(unnamed)',
    'confirm.delete_channel': 'Delete #{name}?\nIts webhooks and history will all be deleted.',
    'confirm.delete_webhook': 'Delete this webhook?',
    'confirm.clear_history': 'Delete all history in this channel?',
    'login.lead': 'Sign in to the account that receives your notifications.',
    'login.username_label': 'Username',
    'login.password_label': 'Password',
    'login.show_password': 'Show',
    'login.hide_password': 'Hide',
    'login.or': 'or',
    'login.passkey': 'Sign in with a passkey',
    'login.invalid_credentials': 'Wrong username or password',
    'login.required': 'Enter your username and password',
    'login.failed': 'Could not sign in',
    'login.network': 'Network error. Check your connection and try again',
    'login.too_many': 'Too many attempts. Try again in {seconds} seconds',
    'login.too_many_generic': 'Too many attempts. Wait a while and try again',
    'passkey.err_invalid_state': 'This passkey is already registered on this device',
    'passkey.err_cancelled': 'The passkey operation was cancelled',
    'passkey.err_security': 'Passkeys are not configured correctly (check HTTPS and the RP ID)',
    'passkey.err_generic': 'Could not complete the passkey operation',
    'passkey.err_unknown': 'This device passkey is not registered. Delete it and register it again',
    'passkey.err_login': 'Could not sign in with the passkey',
    'passkey.err_unavailable': 'Passkeys are not available',
    'passkey.register_exists': 'This passkey is already registered',
    'passkey.register_failed': 'Could not register the passkey',
    'security.title': 'Security',
    'security.account_desc': 'Signed in as',
    'security.passkeys_heading': 'Passkeys',
    'security.passkeys_desc': 'Sign in without a password using a registered passkey.',
    'security.unavailable': 'Passkeys are not configured on the server. Set NOTICORD_ORIGIN and restart.',
    'security.browser_unsupported': 'This browser does not support passkeys.',
    'security.passkey_name_label': 'Passkey name (optional)',
    'security.current_password_label': 'Current password',
    'security.add_button': 'Add passkey',
    'security.empty': 'No passkeys registered yet.',
    'security.created_label': 'Created',
    'security.last_used_label': 'Last used',
    'security.never': 'Never',
    'security.rename': 'Rename',
    'security.delete': 'Delete',
    'security.delete_password_label': 'Current password to delete',
    'security.delete_confirm': 'Delete passkey',
    'security.cancel': 'Cancel',
    'security.name_required': 'Enter a passkey name',
    'security.name_too_long': 'The passkey name is too long',
    'security.password_required': 'Enter your current password',
    'security.invalid_password': 'Wrong password',
    'security.register_failed': 'Could not register the passkey',
    'security.delete_failed': 'Could not delete the passkey',
    'security.rename_failed': 'Could not rename the passkey',
    'security.added': 'Passkey added',
    'security.deleted': 'Passkey deleted',
    'security.renamed': 'Passkey renamed',
    'security.passkey_name_aria': 'Passkey name',
    'security.bot_heading': 'Bot',
    'security.bot_desc': 'Create a bot here and issue the bot token it uses to connect. Set the bot token and a channel ID in your bot or AI client to post messages to this server. The values you need are on the Connection tab.',
    'security.bot_token_label': 'Bot token',
    'security.bot_token_issue': 'Issue token',
    'security.bot_token_reissue': 'Reissue token',
    'security.bot_token_revoke': 'Revoke token',
    'security.bot_token_none': 'No token issued',
    'security.bot_token_issued': 'Token issued',
    'security.bot_token_issued_at': 'Issued',
    'security.bot_token_once': 'This token is shown only once. Copy it now.',
    'security.bot_token_revoked': 'Token revoked',
    'security.bot_token_failed': 'Could not update the Bot token',
    'security.bot_confirm_reissue': 'Reissue the token? The old token stops working.',
    'security.bot_confirm_revoke': 'Revoke the token? The Bot will stop working.',
    'security.bot_base_url': 'Base URL',
    'security.bot_application_id': 'Application ID',
    'security.bot_guild_id': 'Guild ID',
    'security.bot_gateway_url': 'Gateway URL',
    'security.devices_heading': 'Linked devices',
    'security.devices_desc': 'Devices you signed in from the app. Revoke a device you no longer use to stop it from working.',
    'security.devices_empty': 'No linked devices.',
    'security.device_unnamed': 'Unnamed device',
    'security.device_issued_label': 'Issued',
    'security.device_last_used_label': 'Last used',
    'security.device_revoke': 'Revoke',
    'security.device_revoke_confirm': 'Revoke this device? Its token stops working.',
    'security.device_revoked': 'Device revoked',
    'security.device_revoke_failed': 'Could not revoke the device',
    'msg.bot_disconnected': 'Bot is not connected',
    'msg.interact_failed': 'Could not send the interaction',
    'component.select_placeholder': 'Select an option',
    'component.select_submit': 'Send',
    'modal.submit': 'Submit',
    'msg.modal_required': 'Please fill in the required fields',
    'msg.modal_failed': 'Could not submit the form',
    'msg.modal_expired': 'This form has expired',
    'msg.modal_already': 'This form was already submitted',
    'timeline.new_messages': 'New messages',
    'mailbox.empty': 'No messages',
    'mailbox.select_message': 'Select a message',
    'mailbox.unread': 'Unread',
    'mailbox.awaiting': 'Awaiting',
    'mailbox.back': 'Back',
    'mailbox.prev': 'Prev',
    'mailbox.next': 'Next',
    'mailbox.prev_title': 'Previous message',
    'mailbox.next_title': 'Next message',
    'channel.counts': 'Unread {unread}, awaiting {awaiting}',
    'channel.muted': 'Muted',
  },
  ja: {
    'login.password_ph': 'パスワード',
    'login.button': 'ログイン',
    'login.wrong': 'パスワードが違います',
    'notif.label': '通知',
    'notif.enable': '通知を有効化',
    'notif.sound': '通知音',
    'notif.test': 'テスト通知を送信',
    'notif.disable': '通知を無効化',
    'notif.settings': '通知設定',
    'notif.test_label': 'テスト',
    'notif.unsupported': '非対応',
    'notif.on': '通知 ON',
    'notif.off': '通知 OFF',
    'logout': 'ログアウト',
    'sidebar.channels': 'チャンネル',
    'sidebar.add_channel': 'チャンネルを追加',
    'sidebar.add_group': 'グループを追加',
    'group.new_prompt': '新しいグループ名',
    'group.rename_prompt': 'グループ名',
    'group.menu': '名前変更 / 削除',
    'group.none': '(グループなし)',
    'confirm.delete_group': 'グループ「{name}」を削除しますか?\n所属チャンネルはグループ解除されます(削除はされません)。',
    'toast.group_created': 'グループを作成しました',
    'toast.group_deleted': 'グループを削除しました',
    'header.menu': 'チャンネル',
    'ctx.menu_label': 'チャンネルメニュー',
    'ctx.settings': 'チャンネル設定',
    'ctx.copy_id': 'チャンネル ID をコピー',
    'ctx.copy_name': 'チャンネル名をコピー',
    'ctx.archive_read': '既読を一括削除',
    'confirm.archive_read': '#{name} の既読メッセージを完全に削除しますか？\n既読で未対応でないメッセージが対象です。この操作は取り消せません。',
    'toast.archive_failed': '既読メッセージを削除できませんでした',
    'toast.archived': '既読メッセージを {count} 件削除しました',
    'timeline.select_channel': 'チャンネルを選択してください',
    'timeline.no_channels': '「＋」からチャンネルを作成してください',
    'addch.title': 'チャンネルを追加',
    'addch.name_label': 'チャンネル名(小文字・記号は - に変換されます)',
    'addch.topic_label': 'トピック(任意)',
    'addch.topic_ph': 'サーバー監視アラート',
    'common.cancel': 'キャンセル',
    'common.create': '作成',
    'common.close': '閉じる',
    'common.save': '保存',
    'common.delete': '削除',
    'common.copy': 'コピー',
    'app_settings.open': '設定',
    'app_settings.title': '設定',
    'app_settings.tabs_label': '設定の分類',
    'app_settings.tab_security': 'セキュリティ',
    'app_settings.tab_bots': 'Bot',
    'app_settings.tab_devices': '端末',
    'app_settings.tab_notifications': '通知',
    'app_settings.tab_connection': '接続情報',
    'security.login_heading': 'ログイン',
    'security.login_desc': 'この端末からログアウトします。',
    'bots.new_name_label': '新しい Bot の名前',
    'bots.new_name_ph': '例: 通知アシスタント',
    'bots.create': 'Bot を作成',
    'bots.empty': 'Bot はまだありません。',
    'bots.name_aria': 'Bot の名前',
    'bots.id_label': 'Bot ID',
    'bots.token_issued': 'トークン発行済み',
    'bots.token_none': 'トークン未発行',
    'bots.token_issued_at': '発行日時',
    'bots.save_name': '名前を変更',
    'bots.reissue': 'トークンを再発行',
    'bots.issue': 'トークンを発行',
    'bots.delete': '削除',
    'bots.default_badge': '既定',
    'bots.confirm_reissue': '「{name}」のトークンを再発行しますか？旧トークンは使えなくなり、Gateway 接続も切れます。',
    'bots.confirm_delete': 'Bot「{name}」を削除しますか？トークンは使えなくなり、Gateway 接続も切れます。過去のメッセージは残ります。',
    'bots.created': 'Bot を作成しました',
    'bots.renamed': 'Bot の名前を変更しました',
    'bots.deleted': 'Bot を削除しました',
    'bots.token_issued_toast': '{name} のトークンを発行しました',
    'bots.token_once_for': '{name} のトークンです。一度だけ表示されるので、今すぐコピーしてください。',
    'bots.name_required': 'Bot の名前を入力してください',
    'bots.name_too_long': 'Bot の名前が長すぎます',
    'bots.create_failed': 'Bot を作成できませんでした',
    'bots.rename_failed': 'Bot の名前を変更できませんでした',
    'bots.delete_failed': 'Bot を削除できませんでした',
    'bots.token_failed': 'Bot トークンを更新できませんでした',
    'connection.heading': '接続情報',
    'connection.desc': 'Bot や AI クライアントをつなぐときに使う値です。',
    'connection.bot_ids_heading': 'Bot ID(Application ID)',
    'connection.bot_ids_desc': 'Bot ID は Bot 1 つにつき 1 つです。接続に使うのは Bot トークンとチャンネル ID です。',
    'created.heading': '#{name} を作成しました',
    'created.desc': 'このチャンネル宛の Webhook URL を発行しました。送信元サービスの Discord Webhook 先に貼り付けてください。',
    'created.copy': 'URL をコピー',
    'settings.heading': 'チャンネル設定: #{name}',
    'settings.name_label': 'チャンネル名',
    'settings.topic_label': 'トピック',
    'settings.group_label': 'グループ',
    'settings.notify_label': 'プッシュ通知',
    'settings.sound_label': '通知音',
    'settings.badge_label': '未読バッジ',
    'settings.delete_channel': 'チャンネルを削除',
    'settings.webhook_heading': 'Webhook URL',
    'settings.webhook_desc': 'このチャンネルに届くDiscord互換URLです。送信元サービスのWebhook先に貼り付けてください。',
    'settings.webhook_name_ph': '用途名 (例: Grafana)',
    'settings.webhook_create': '発行',
    'settings.clear_history': 'このチャンネルの履歴を全削除',
    'settings.no_channel': 'チャンネルがありません',
    'toast.copied': 'コピーしました',
    'toast.copy_failed': 'コピーできませんでした',
    'toast.add_to_home': 'まず「ホーム画面に追加」して、そのアイコンから開いてください',
    'toast.webpush_unsupported': 'このブラウザはWeb Push非対応です',
    'toast.notif_blocked': '通知がブロックされています。端末の設定から許可してください',
    'toast.notif_denied': '通知が許可されませんでした',
    'toast.notif_enabled': '通知を有効化しました',
    'toast.subscribe_failed': '購読に失敗しました: {msg}',
    'toast.notif_disabled': '通知を無効化しました',
    'toast.reorder_failed': '並び替えの保存に失敗しました',
    'toast.name_required': '名前を入力してください',
    'toast.create_failed': '作成失敗',
    'toast.channel_created': '#{name} を作成しました',
    'toast.save_failed': '保存失敗',
    'toast.saved': '保存しました',
    'toast.delete_failed': '削除失敗',
    'toast.channel_deleted': 'チャンネルを削除しました',
    'toast.webhook_created': 'Webhookを発行しました',
    'push.guide_ios_pwa': 'iPhone / iPad では、共有メニューの「ホーム画面に追加」で追加し、その<b>アイコンから起動</b>してから通知を有効化してください。Safari のタブでは通知が鳴りません。',
    'push.guide_ios_old': 'この端末では通知に未対応です。iOS 16.4 以上にして、ホーム画面に追加したアイコンから起動してください。',
    'push.guide_unsupported': 'このブラウザは Web Push に対応していません。',
    'push.sent': '送信: {sent}/{subs} 件{detail}',
    'push.expired': '失効({status})',
    'push.dev_apple': 'iPhone(apple)',
    'push.dev_fcm': 'Android/Chrome(fcm)',
    'push.dev_unknown': 'device',
    'grip.title': 'ドラッグで並び替え',
    'msg.none': 'まだ通知はありません。<br>このチャンネルのWebhook URLに送ると、ここに表示されます。',
    'msg.delete': '削除',
    'msg.mark_read': '既読にする',
    'msg.mark_unread': '未読にする',
    'msg.menu_label': 'メッセージメニュー',
    'confirm.delete_message': 'このメッセージを削除しますか？\nこの操作は元に戻せません。',
    'toast.message_deleted': 'メッセージを削除しました',
    'split.label': '一覧と本文の高さを調整',
    'webhook.none': 'まだWebhookがありません。',
    'webhook.last_used': '最終利用 {time}',
    'webhook.unused': '未使用',
    'webhook.noname': '(無名)',
    'confirm.delete_channel': '#{name} を削除しますか?\nWebhookと履歴もすべて削除されます。',
    'confirm.delete_webhook': 'このWebhookを削除しますか?',
    'confirm.clear_history': 'このチャンネルの履歴をすべて削除しますか?',
    'login.lead': '通知を受け取るアカウントにログインしてください。',
    'login.username_label': 'ユーザー名',
    'login.password_label': 'パスワード',
    'login.show_password': '表示',
    'login.hide_password': '隠す',
    'login.or': 'または',
    'login.passkey': 'パスキーでログイン',
    'login.invalid_credentials': 'ユーザー名またはパスワードが違います',
    'login.required': 'ユーザー名とパスワードを入力してください',
    'login.failed': 'ログインに失敗しました',
    'login.network': '通信に失敗しました。接続を確認してもう一度お試しください',
    'login.too_many': '試行回数が多すぎます。{seconds}秒後にもう一度お試しください',
    'login.too_many_generic': '試行回数が多すぎます。しばらく待ってからもう一度お試しください',
    'passkey.err_invalid_state': 'この端末には既にこのパスキーが登録されています',
    'passkey.err_cancelled': '操作がキャンセルされました',
    'passkey.err_security': 'パスキーを使える設定になっていません（HTTPS と RP ID を確認してください）',
    'passkey.err_generic': 'パスキーの処理に失敗しました',
    'passkey.err_unknown': 'この端末のパスキーは登録されていません。削除して登録し直してください',
    'passkey.err_login': 'パスキーでログインできませんでした',
    'passkey.err_unavailable': 'パスキーは利用できません',
    'passkey.register_exists': 'このパスキーは既に登録されています',
    'passkey.register_failed': 'パスキーを登録できませんでした',
    'security.title': 'セキュリティ',
    'security.account_desc': 'ログイン中のユーザー',
    'security.passkeys_heading': 'パスキー',
    'security.passkeys_desc': '登録したパスキーで、パスワードなしでログインできます。',
    'security.unavailable': 'パスキーはサーバーで設定されていません。NOTICORD_ORIGIN を設定して再起動してください。',
    'security.browser_unsupported': 'このブラウザはパスキーに対応していません。',
    'security.passkey_name_label': 'パスキーの名前（任意）',
    'security.current_password_label': '現在のパスワード',
    'security.add_button': 'パスキーを追加',
    'security.empty': '登録済みのパスキーはありません。',
    'security.created_label': '作成',
    'security.last_used_label': '最終利用',
    'security.never': '未使用',
    'security.rename': '名前を変更',
    'security.delete': '削除',
    'security.delete_password_label': '削除するには現在のパスワードを入力',
    'security.delete_confirm': 'パスキーを削除',
    'security.cancel': 'キャンセル',
    'security.name_required': 'パスキーの名前を入力してください',
    'security.name_too_long': 'パスキーの名前が長すぎます',
    'security.password_required': '現在のパスワードを入力してください',
    'security.invalid_password': 'パスワードが違います',
    'security.register_failed': 'パスキーを登録できませんでした',
    'security.delete_failed': 'パスキーを削除できませんでした',
    'security.rename_failed': 'パスキー名を変更できませんでした',
    'security.added': 'パスキーを追加しました',
    'security.deleted': 'パスキーを削除しました',
    'security.renamed': 'パスキー名を変更しました',
    'security.passkey_name_aria': 'パスキーの名前',
    'security.bot_heading': 'Bot',
    'security.bot_desc': 'ここで Bot を作成し、接続に使う Bot トークンを発行します。Bot トークンとチャンネル ID を Bot や AI クライアントに設定すると、このサーバーにメッセージを送れます。必要な値は「接続情報」タブで確認できます。',
    'security.bot_token_label': 'Bot トークン',
    'security.bot_token_issue': 'トークンを発行',
    'security.bot_token_reissue': 'トークンを再発行',
    'security.bot_token_revoke': 'トークンを失効',
    'security.bot_token_none': 'トークンは未発行です',
    'security.bot_token_issued': 'トークン発行済み',
    'security.bot_token_issued_at': '発行日時',
    'security.bot_token_once': 'このトークンは一度だけ表示されます。今すぐコピーしてください。',
    'security.bot_token_revoked': 'トークンを失効しました',
    'security.bot_token_failed': 'Bot トークンを更新できませんでした',
    'security.bot_confirm_reissue': 'トークンを再発行しますか？旧トークンは使えなくなります。',
    'security.bot_confirm_revoke': 'トークンを失効しますか？Bot は接続できなくなります。',
    'security.bot_base_url': 'Base URL',
    'security.bot_application_id': 'Application ID',
    'security.bot_guild_id': 'Guild ID',
    'security.bot_gateway_url': 'Gateway URL',
    'security.devices_heading': '連携済み端末',
    'security.devices_desc': 'アプリからログインした端末の一覧です。使わなくなった端末を「失効」すると、その端末からは使えなくなります。',
    'security.devices_empty': '連携済みの端末はありません。',
    'security.device_unnamed': '名前なし',
    'security.device_issued_label': '発行',
    'security.device_last_used_label': '最終利用',
    'security.device_revoke': '失効',
    'security.device_revoke_confirm': 'この端末を失効しますか？トークンは使えなくなります。',
    'security.device_revoked': '端末を失効しました',
    'security.device_revoke_failed': '端末を失効できませんでした',
    'msg.bot_disconnected': 'Bot が接続していません',
    'msg.interact_failed': '操作を送信できませんでした',
    'component.select_placeholder': '選択してください',
    'component.select_submit': '送信',
    'modal.submit': '送信',
    'msg.modal_required': '必須項目を入力してください',
    'msg.modal_failed': '送信できませんでした',
    'msg.modal_expired': 'このフォームは期限切れです',
    'msg.modal_already': 'このフォームは送信済みです',
    'timeline.new_messages': '新着メッセージ',
    'mailbox.empty': 'メッセージはありません',
    'mailbox.select_message': 'メッセージを選択してください',
    'mailbox.unread': '未読',
    'mailbox.awaiting': '未対応',
    'mailbox.back': '戻る',
    'mailbox.prev': '前',
    'mailbox.next': '次',
    'mailbox.prev_title': '前のメッセージ',
    'mailbox.next_title': '次のメッセージ',
    'channel.counts': '未読 {unread}・未対応 {awaiting}',
    'channel.muted': 'ミュート',
  },
};

let LANG = 'en';

// tr はキーを現在の言語へ訳す。未知キーは en へフォールバックし、なお無ければキー自身を返す。
// params があれば {name} 形式のプレースホルダを置換する。
function tr(key, params) {
  const table = I18N[LANG] || I18N.en;
  let s = table[key];
  if (s == null) s = I18N.en[key];
  if (s == null) s = key;
  if (params) for (const k in params) s = s.split('{' + k + '}').join(params[k]);
  return s;
}

// applyI18n は lang を確定し、静的 DOM の data-i18n 系属性をまとめて訳語に差し替える。
function applyI18n(lang) {
  LANG = (lang === 'ja') ? 'ja' : 'en';
  document.documentElement.lang = LANG;
  document.querySelectorAll('[data-i18n]').forEach((el) => { el.textContent = tr(el.getAttribute('data-i18n')); });
  document.querySelectorAll('[data-i18n-ph]').forEach((el) => { el.placeholder = tr(el.getAttribute('data-i18n-ph')); });
  document.querySelectorAll('[data-i18n-title]').forEach((el) => { el.title = tr(el.getAttribute('data-i18n-title')); });
  document.querySelectorAll('[data-i18n-aria-label]').forEach((el) => { el.setAttribute('aria-label', tr(el.getAttribute('data-i18n-aria-label'))); });
}

// 日付表示用ロケール(言語に追従)。
function dateLocale() { return LANG === 'ja' ? 'ja-JP' : 'en-US'; }

// ---- 状態 ----
const state = {
  channels: [],
  groups: [],      // チャンネルグループ(カテゴリ)
  current: null,   // 選択中チャンネル id
  authRequired: false,
  username: '',
  passkeyAvailable: false,
  relTimer: null,
  messages: [],    // 現在チャンネルのメッセージ(未対応→未読→その他の順)
  selectedId: null, // 選択中メッセージ id
  detailOpen: false, // モバイルで本文ビューを表示中か
  es: null,        // EventSource
  // 音通知。既定 ON。localStorage で永続化。
  sound: (typeof localStorage === 'undefined' || localStorage.getItem('sound') !== '0'),
  // ?debug=1 か localStorage.debug=1 でクライアント側 SSE ログを有効化。
  debug: new URL(location.href).searchParams.get('debug') === '1' ||
    (typeof localStorage !== 'undefined' && localStorage.getItem('debug') === '1'),
};

// インライン SVG アイコン。絵文字をボタン代わりに使わないため、操作ボタンには
// アクセシブルな名前(aria-label / title)と組み合わせて使う。
function iconSvg(inner) {
  return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${inner}</svg>`;
}
const ICONS = {
  grip: iconSvg('<circle cx="9" cy="6" r="1"></circle><circle cx="15" cy="6" r="1"></circle><circle cx="9" cy="12" r="1"></circle><circle cx="15" cy="12" r="1"></circle><circle cx="9" cy="18" r="1"></circle><circle cx="15" cy="18" r="1"></circle>'),
  chevron: iconSvg('<path d="m6 9 6 6 6-6"></path>'),
  edit: iconSvg('<path d="M12 20h9"></path><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"></path>'),
  trash: iconSvg('<path d="M3 6h18"></path><path d="M8 6V4h8v2"></path><path d="m19 6-1 14H6L5 6"></path><path d="M10 11v6"></path><path d="M14 11v6"></path>'),
  muted: iconSvg('<path d="M11 5 6 9H3v6h3l5 4z"></path><path d="m16 9 5 6"></path><path d="m21 9-5 6"></path>'),
};

// ---- 汎用 ----
function toast(msg, ms) {
  const t = $('toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toast._t);
  // 複数行(テスト結果など)は長めに表示する。
  const dur = ms || (msg.indexOf('\n') >= 0 ? 6000 : 2500);
  toast._t = setTimeout(() => t.classList.remove('show'), dur);
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    ...opts,
  });
  if (res.status === 401) {
    showLogin();
    throw new Error('unauthorized');
  }
  return res;
}

function fmtTime(unix) {
  if (!unix) return '';
  return new Date(unix * 1000).toLocaleString(dateLocale(), { hour12: false });
}
function fmtIso(s) {
  const d = new Date(s);
  return isNaN(d) ? s : d.toLocaleString(dateLocale(), { hour12: false });
}

// Discord タイムスタンプ <t:UNIX:STYLE> のスタイル別フォーマット。
// STYLE: t=短時刻 T=長時刻 d=短日付 D=長日付 f=日付+時刻(既定) F=曜日+日付+時刻 R=相対。
const TS_STYLE_OPTS = {
  t: { timeStyle: 'short' },
  T: { timeStyle: 'medium' },
  d: { dateStyle: 'short' },
  D: { dateStyle: 'long' },
  f: { dateStyle: 'long', timeStyle: 'short' },
  F: { dateStyle: 'full', timeStyle: 'short' },
};
function relTime(unix) {
  const diff = unix - Math.floor(Date.now() / 1000);
  const abs = Math.abs(diff);
  const rtf = new Intl.RelativeTimeFormat(dateLocale(), { numeric: 'auto' });
  const units = [['year', 31536000], ['month', 2592000], ['week', 604800],
    ['day', 86400], ['hour', 3600], ['minute', 60], ['second', 1]];
  for (const [unit, secs] of units) {
    if (abs >= secs || unit === 'second') return rtf.format(Math.round(diff / secs), unit);
  }
}
// 表示文字列とツールチップ(常に完全表記)を返す。不正な値なら null。
function fmtDiscordTs(unix, style) {
  const n = Number(unix);
  if (!Number.isFinite(n)) return null;
  const d = new Date(n * 1000);
  if (isNaN(d)) return null;
  const loc = dateLocale();
  const s = TS_STYLE_OPTS[style] ? style : 'f';
  const text = style === 'R' ? relTime(n)
    : d.toLocaleString(loc, { hour12: false, ...TS_STYLE_OPTS[s] });
  const title = d.toLocaleString(loc, { hour12: false, dateStyle: 'full', timeStyle: 'short' });
  return { text, title };
}
// 相対表記(:R)は時間経過で古くなるので定期的に貼り替える。
function tickRelativeTimestamps() {
  document.querySelectorAll('.md-ts[data-rel]').forEach((el) => {
    const r = fmtDiscordTs(el.getAttribute('data-ts'), 'R');
    if (r) el.textContent = r.text;
  });
}
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[c]));
}
const escapeAttr = escapeHtml;
function safeUrl(u) {
  return typeof u === 'string' && /^https?:\/\//i.test(u.trim());
}
// 添付 URL はサーバーが管理 API 応答にだけ付ける同一オリジンの固定 route
// に限定する。Webhook の raw payload に任意 URL を混ぜても画像として開かない。
function attachmentUrl(a) {
  if (!a || typeof a.url !== 'string') return '';
  try {
    const u = new URL(a.url, location.origin);
    if (u.origin !== location.origin || !/^\/api\/attachments\/\d+$/.test(u.pathname) || u.search || u.hash) return '';
    return u.pathname;
  } catch (_) { return ''; }
}
// 外部画像(avatar・embed の画像)は、サーバーが署名して返す同一オリジンの /api/media URL
// だけを画像として開く。Webhook が与えた外部 URL は、サーバーが署名しない限り届かない上、
// CSP(img-src 'self')でもブラウザが直接取得できない。
function mediaUrl(u) {
  if (typeof u !== 'string') return '';
  try {
    const p = new URL(u, location.origin);
    if (p.origin !== location.origin || p.pathname !== '/api/media' || p.hash) return '';
    return p.pathname + p.search;
  } catch (_) { return ''; }
}
function attachmentUrlForFilename(filename, attachments) {
  if (typeof filename !== 'string' || !filename.startsWith('attachment://') || !Array.isArray(attachments)) return '';
  const name = filename.slice('attachment://'.length);
  const match = attachments.find((a) => a && a.filename === name);
  return attachmentUrl(match);
}
function imageUrl(raw, attachments) {
  return attachmentUrlForFilename(raw, attachments) || mediaUrl(raw);
}
function formatBytes(n) {
  n = Number(n);
  if (!Number.isFinite(n) || n < 0) return '';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MiB`;
}
async function copyText(text) {
  try { await navigator.clipboard.writeText(text); toast(tr('toast.copied')); }
  catch (_) { toast(tr('toast.copy_failed')); }
}

// ---- 簡易 Markdown ----
function markdownInline(s) {
  let t = escapeHtml(String(s));
  t = t.replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
    (_, text, url) => `<a href="${url}" target="_blank" rel="noopener">${text}</a>`);
  t = t.replace(/`([^`]+)`/g, '<code>$1</code>');
  t = t.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  t = t.replace(/__([^_]+)__/g, '<u>$1</u>');
  t = t.replace(/~~([^~]+)~~/g, '<s>$1</s>');
  t = t.replace(/\*([^*]+)\*/g, '<em>$1</em>');
  // Discord タイムスタンプ。escapeHtml 済みなので < > は &lt; &gt; で来る。最後に処理する。
  t = t.replace(/&lt;t:(\d{1,15})(?::([tTdDfFR]))?&gt;/g, (m, unix, style) => {
    const r = fmtDiscordTs(unix, style);
    if (!r) return m;
    const rel = style === 'R' ? ` data-ts="${unix}" data-rel="1"` : '';
    return `<span class="md-ts"${rel} title="${escapeAttr(r.title)}">${escapeHtml(r.text)}</span>`;
  });
  return t;
}
const CODEBLOCK_COLLAPSE_LINES = 12;

function renderCodeBlock(lang, code) {
  const body = code.replace(/\n$/, '');
  const lines = body === '' ? [] : body.split('\n');
  const multiLine = lines.length >= 2;
  const collapsible = lines.length > CODEBLOCK_COLLAPSE_LINES;
  const bar = (lang || collapsible)
    ? `<div class="codeblock-bar"><span class="codeblock-lang">${escapeHtml(lang || '')}</span>${
        collapsible
          ? `<button type="button" class="codeblock-full" aria-haspopup="dialog">全文を表示（全 ${lines.length} 行）</button>`
          : ''}</div>`
    : '';
  // 行番号と本文を同じ行ボックス(flex の行)に置く。別要素に分けると、
  // 行高の丸めの差で行数分のズレが積み重なるため、1 行を 1 要素にする。
  const rows = lines
    .map((line, i) => {
      const num = multiLine ? `<span class="cb-num" aria-hidden="true">${i + 1}</span>` : '';
      const src = line === '' ? ' ' : escapeHtml(line);
      return `<span class="cb-line">${num}<span class="cb-src">${src}</span></span>`;
    })
    .join('');
  const numStyle = multiLine ? ` style="--cb-numw:${String(lines.length).length}ch"` : '';
  return `<div class="codeblock${collapsible ? ' collapsed' : ''}" data-lines="${lines.length}">${bar}<pre class="codeblock-pre"${numStyle}><code>${rows}</code></pre></div>`;
}

function markdown(s) {
  const src = String(s);
  const fence = /```([^\n`]*)\n([\s\S]*?)(?:```|$)/g;
  let out = '';
  let last = 0;
  let m;
  while ((m = fence.exec(src)) !== null) {
    out += markdownInline(src.slice(last, m.index)).replace(/\n/g, '<br>');
    out += renderCodeBlock(m[1].trim(), m[2]);
    last = m.index + m[0].length;
  }
  out += markdownInline(src.slice(last)).replace(/\n/g, '<br>');
  return out;
}

document.addEventListener('click', (e) => {
  const btn = e.target.closest('.codeblock-full');
  if (!btn) return;
  const block = btn.closest('.codeblock');
  if (!block) return;
  const pre = block.querySelector('.codeblock-pre');
  if (!pre) return;
  const wrap = document.createElement('div');
  wrap.className = 'codeblock';
  wrap.appendChild(pre.cloneNode(true));
  $('fullTextBody').replaceChildren(wrap);
  openModal('fullTextModal');
});

// ---- 画面切り替え ----
function showLogin() {
  abortConditionalPasskey();
  closeModals();
  disconnectSSE();
  $('app').classList.remove('drawer-open');
  $('app').classList.add('hidden');
  $('loginScreen').classList.remove('hidden');
  $('loginError').textContent = '';
  updatePasswordToggle();
  updatePasskeyUi();
  retryConditionalPasskey().catch(() => {});
}
function showApp() {
  abortConditionalPasskey();
  $('loginScreen').classList.add('hidden');
  $('app').classList.remove('hidden');
  updateAccountUi();
  updatePasskeyUi();
}

// ---- 認証 ----
function setLoginError(msg) {
  $('loginError').textContent = msg || '';
}

function retryAfterText(body, res) {
  const fromBody = body && Number(body.retry_after);
  const fromHeader = res && res.headers ? Number(res.headers.get('Retry-After')) : NaN;
  const secs = Number.isFinite(fromBody) && fromBody > 0 ? Math.ceil(fromBody)
    : (Number.isFinite(fromHeader) && fromHeader > 0 ? Math.ceil(fromHeader) : 0);
  return secs > 0 ? tr('login.too_many', { seconds: secs }) : tr('login.too_many_generic');
}

function updatePasswordToggle() {
  const inp = $('password');
  const shown = inp && inp.type === 'text';
  const btn = $('togglePasswordBtn');
  if (btn) btn.setAttribute('aria-pressed', shown ? 'true' : 'false');
  const label = $('togglePasswordLabel');
  if (label) label.textContent = tr(shown ? 'login.hide_password' : 'login.show_password');
}

function togglePasswordVisibility() {
  const inp = $('password');
  inp.type = inp.type === 'password' ? 'text' : 'password';
  updatePasswordToggle();
  inp.focus();
}

async function login(ev) {
  if (ev) ev.preventDefault();
  abortConditionalPasskey();
  const username = $('loginUsername').value.trim();
  const password = $('password').value;
  if (!username || !password) {
    setLoginError(tr('login.required'));
    return;
  }
  setLoginError('');
  const btn = $('loginBtn');
  btn.disabled = true;
  try {
    const res = await fetch('/api/login', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    });
    if (res.ok) {
      $('password').value = '';
      await init();
      return;
    }
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (res.status === 429) setLoginError(retryAfterText(body, res));
    else if (res.status === 401 || body.error === 'invalid_credentials') setLoginError(tr('login.invalid_credentials'));
    else setLoginError(tr('login.failed'));
  } catch (_) {
    setLoginError(tr('login.network'));
  } finally {
    btn.disabled = false;
  }
}

async function logout() {
  abortConditionalPasskey();
  disconnectSSE();
  try {
    await fetch('/api/logout', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
    });
  } catch (_) { /* 画面は必ずログインへ戻す */ }
  state.current = null;
  state.channels = [];
  state.groups = [];
  state.username = '';
  $('password').value = '';
  $('loginUsername').value = '';
  $('password').type = 'password';
  updatePasswordToggle();
  showLogin();
}

// ---- パスキー(WebAuthn)クライアント ----
const passkeyState = {
  rpId: '',
  userHandle: '',
  passkeys: [],
};

let conditionalAbort = null;
let conditionalSeq = 0;

function passkeySupported() {
  return typeof window.PublicKeyCredential !== 'undefined' &&
    !!(navigator.credentials && navigator.credentials.create && navigator.credentials.get);
}

function b64urlToBuffer(value) {
  const s = String(value || '');
  const pad = '='.repeat((4 - (s.length % 4)) % 4);
  const b64 = (s + pad).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out.buffer;
}

function bufferToB64url(buf) {
  const bytes = new Uint8Array(buf);
  let raw = '';
  for (let i = 0; i < bytes.length; i++) raw += String.fromCharCode(bytes[i]);
  return btoa(raw).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

// parseCreationOptions / parseRequestOptions はブラウザ標準の変換を使い、
// 無い環境だけ自前の base64url 変換へフォールバックする。サーバーが返した
// publicKey(RP ID を含む)をそのまま使い、ホスト名から RP ID を推測しない。
function parseCreationOptions(publicKey) {
  if (typeof PublicKeyCredential.parseCreationOptionsFromJSON === 'function') {
    return PublicKeyCredential.parseCreationOptionsFromJSON(publicKey);
  }
  const out = { ...publicKey };
  out.challenge = b64urlToBuffer(publicKey.challenge);
  if (publicKey.user) out.user = { ...publicKey.user, id: b64urlToBuffer(publicKey.user.id) };
  if (Array.isArray(publicKey.excludeCredentials)) {
    out.excludeCredentials = publicKey.excludeCredentials.map((c) => ({ ...c, id: b64urlToBuffer(c.id) }));
  }
  return out;
}

function parseRequestOptions(publicKey) {
  if (typeof PublicKeyCredential.parseRequestOptionsFromJSON === 'function') {
    return PublicKeyCredential.parseRequestOptionsFromJSON(publicKey);
  }
  const out = { ...publicKey };
  out.challenge = b64urlToBuffer(publicKey.challenge);
  if (Array.isArray(publicKey.allowCredentials)) {
    out.allowCredentials = publicKey.allowCredentials.map((c) => ({ ...c, id: b64urlToBuffer(c.id) }));
  }
  return out;
}

function credentialToJSON(cred) {
  if (typeof cred.toJSON === 'function') return cred.toJSON();
  const response = cred.response || {};
  const out = {
    id: cred.id,
    rawId: bufferToB64url(cred.rawId),
    type: cred.type || 'public-key',
    clientExtensionResults: typeof cred.getClientExtensionResults === 'function'
      ? cred.getClientExtensionResults() : {},
    response: {},
  };
  if (cred.authenticatorAttachment) out.authenticatorAttachment = cred.authenticatorAttachment;
  if (response.attestationObject) {
    out.response.clientDataJSON = bufferToB64url(response.clientDataJSON);
    out.response.attestationObject = bufferToB64url(response.attestationObject);
    if (typeof response.getTransports === 'function') out.response.transports = response.getTransports();
  } else {
    out.response.clientDataJSON = bufferToB64url(response.clientDataJSON);
    out.response.authenticatorData = bufferToB64url(response.authenticatorData);
    out.response.signature = bufferToB64url(response.signature);
    if (response.userHandle) out.response.userHandle = bufferToB64url(response.userHandle);
  }
  return out;
}

function passkeyErrorKey(err) {
  const name = err && err.name;
  if (name === 'InvalidStateError') return 'passkey.err_invalid_state';
  if (name === 'NotAllowedError' || name === 'AbortError') return 'passkey.err_cancelled';
  if (name === 'SecurityError') return 'passkey.err_security';
  return 'passkey.err_generic';
}

// Signal API は対応ブラウザでのみ呼び、失敗しても画面操作を止めない。
function signalUnknownCredential(rpId, credentialId) {
  try {
    const pk = window.PublicKeyCredential;
    if (!pk || typeof pk.signalUnknownCredential !== 'function' || !rpId || !credentialId) return;
    const p = pk.signalUnknownCredential({ rpId, credentialId });
    if (p && typeof p.catch === 'function') p.catch(() => {});
  } catch (_) { /* 非対応・失敗は無視 */ }
}

function signalAllAcceptedCredentials(rpId, userId, allAcceptedCredentialIds) {
  try {
    const pk = window.PublicKeyCredential;
    if (!pk || typeof pk.signalAllAcceptedCredentials !== 'function' || !rpId || !userId) return;
    const p = pk.signalAllAcceptedCredentials({
      rpId, userId, allAcceptedCredentialIds: Array.isArray(allAcceptedCredentialIds) ? allAcceptedCredentialIds : [],
    });
    if (p && typeof p.catch === 'function') p.catch(() => {});
  } catch (_) { /* 非対応・失敗は無視 */ }
}

function updatePasskeyUi() {
  const canUse = state.passkeyAvailable && passkeySupported();
  const btn = $('passkeyLoginBtn');
  const divider = $('loginDivider');
  if (btn) btn.classList.toggle('hidden', !canUse);
  if (divider) divider.classList.toggle('hidden', !canUse);
}

function updateAccountUi() {
  const name = state.username || '';
  const sec = $('securityUsername');
  if (sec) sec.textContent = name;
}

function abortConditionalPasskey() {
  conditionalSeq++;
  if (conditionalAbort) {
    try { conditionalAbort.abort(); } catch (_) {}
    conditionalAbort = null;
  }
}

// retryConditionalPasskey はログイン画面を表示したときに conditional mediation
// (autofill)を開始する。ブラウザ非対応・キャンセル時は静かに何もしない。
async function retryConditionalPasskey() {
  if (!state.passkeyAvailable || !passkeySupported()) return;
  if (typeof PublicKeyCredential.isConditionalMediationAvailable !== 'function') return;
  let available = false;
  try { available = await PublicKeyCredential.isConditionalMediationAvailable(); } catch (_) { return; }
  if (!available) return;
  if ($('loginScreen').classList.contains('hidden')) return;
  const seq = ++conditionalSeq;
  const ctrl = typeof AbortController !== 'undefined' ? new AbortController() : null;
  conditionalAbort = ctrl;
  let res;
  try {
    res = await fetch('/api/passkeys/login/options', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' }, body: '{}',
    });
  } catch (_) { return; }
  if (seq !== conditionalSeq || !res.ok) return;
  let data;
  try { data = await res.json(); } catch (_) { return; }
  if (!data || !data.publicKey) return;
  let opts;
  try { opts = parseRequestOptions(data.publicKey); } catch (_) { return; }
  if (seq !== conditionalSeq) return;
  let cred;
  try {
    const req = { publicKey: opts, mediation: 'conditional' };
    if (ctrl) req.signal = ctrl.signal;
    cred = await navigator.credentials.get(req);
  } catch (_) { return; } // キャンセル・中断は静かに戻す
  if (!cred || seq !== conditionalSeq) return;
  conditionalAbort = null;
  await finishPasskeyLogin(cred, false);
}

async function finishPasskeyLogin(cred, showErrors) {
  let credJSON;
  try { credJSON = credentialToJSON(cred); } catch (_) {
    if (showErrors) setLoginError(tr('passkey.err_generic'));
    return;
  }
  let res;
  try {
    res = await fetch('/api/passkeys/login/verify', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(credJSON),
    });
  } catch (_) {
    if (showErrors) setLoginError(tr('login.network'));
    return;
  }
  if (res.ok) {
    $('password').value = '';
    await init();
    return;
  }
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 404 && body.error === 'unknown_credential') {
    signalUnknownCredential(body.rp_id, body.credential_id);
    if (showErrors) setLoginError(tr('passkey.err_unknown'));
    return;
  }
  if (res.status === 429) {
    if (showErrors) setLoginError(retryAfterText(body, res));
    return;
  }
  if (showErrors) setLoginError(tr('passkey.err_login'));
}

async function loginWithPasskey() {
  abortConditionalPasskey();
  setLoginError('');
  if (!state.passkeyAvailable) { setLoginError(tr('passkey.err_unavailable')); return; }
  if (!passkeySupported()) { setLoginError(tr('passkey.err_generic')); return; }
  const btn = $('passkeyLoginBtn');
  btn.disabled = true;
  try {
    let res;
    try {
      res = await fetch('/api/passkeys/login/options', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' }, body: '{}',
      });
    } catch (_) { setLoginError(tr('login.network')); return; }
    if (!res.ok) {
      setLoginError(res.status === 503 ? tr('passkey.err_unavailable') : tr('passkey.err_login'));
      return;
    }
    let data;
    try { data = await res.json(); } catch (_) { setLoginError(tr('passkey.err_login')); return; }
    if (!data || !data.publicKey) { setLoginError(tr('passkey.err_login')); return; }
    let cred;
    try {
      const opts = parseRequestOptions(data.publicKey);
      cred = await navigator.credentials.get({ publicKey: opts });
    } catch (err) {
      const name = err && err.name;
      if (name === 'SecurityError') setLoginError(tr('passkey.err_security'));
      else if (name === 'NotAllowedError' || name === 'AbortError') setLoginError(tr('passkey.err_cancelled'));
      else setLoginError(tr(passkeyErrorKey(err)));
      return;
    }
    if (!cred) { setLoginError(tr('passkey.err_generic')); return; }
    await finishPasskeyLogin(cred, true);
  } finally {
    btn.disabled = false;
  }
}

// ---- 設定モーダル(パスキー管理・タブ切替) ----
function showSecurityError(msg) {
  const el = $('securityError');
  if (el) el.textContent = msg || '';
}

const settingsTabNames = ['security', 'bots', 'devices', 'notifications', 'connection'];

function switchSettingsTab(name, focusTab) {
  if (!settingsTabNames.includes(name)) name = 'security';
  document.querySelectorAll('[data-settings-tab]').forEach((btn) => {
    const selected = btn.getAttribute('data-settings-tab') === name;
    btn.setAttribute('aria-selected', selected ? 'true' : 'false');
    btn.tabIndex = selected ? 0 : -1;
    if (selected && focusTab) btn.focus();
  });
  for (const n of settingsTabNames) {
    const panel = $('settingsPanel-' + n);
    if (panel) panel.classList.toggle('hidden', n !== name);
  }
  if (name === 'notifications') refreshNotifStatus();
}

function wireSettingsTabs() {
  const tabs = Array.from(document.querySelectorAll('[data-settings-tab]'));
  tabs.forEach((btn, i) => {
    btn.onclick = () => switchSettingsTab(btn.getAttribute('data-settings-tab'));
    btn.addEventListener('keydown', (e) => {
      let next = -1;
      if (e.key === 'ArrowRight') next = (i + 1) % tabs.length;
      else if (e.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length;
      else if (e.key === 'Home') next = 0;
      else if (e.key === 'End') next = tabs.length - 1;
      if (next < 0) return;
      e.preventDefault();
      switchSettingsTab(tabs[next].getAttribute('data-settings-tab'), true);
    });
  });
}

async function openAppSettings(tab) {
  showSecurityError('');
  const be = $('botError');
  if (be) be.textContent = '';
  $('newPasskeyPassword').value = '';
  hideBotTokenOnce();
  updateAccountUi();
  openModal('appSettingsModal');
  switchSettingsTab(tab || 'security');
  await Promise.all([loadPasskeys(), loadDevices(), loadBots(), loadConnectionInfo()]);
  if (tab === 'notifications') refreshNotifStatus();
}

// ---- 連携済み端末(アプリ認証のデバイストークン) ----
const deviceState = { tokens: [] };

async function loadDevices() {
  let res;
  try { res = await api('/api/device-tokens'); } catch (_) { return; }
  if (!res.ok) return;
  let data;
  try { data = await res.json(); } catch (_) { return; }
  deviceState.tokens = Array.isArray(data) ? data : [];
  renderDeviceList();
}

function renderDeviceList() {
  const list = $('deviceList');
  list.innerHTML = '';
  if (!deviceState.tokens.length) {
    const li = document.createElement('li');
    li.className = 'passkey-empty';
    li.textContent = tr('security.devices_empty');
    list.appendChild(li);
    return;
  }
  for (const d of deviceState.tokens) list.appendChild(deviceItem(d));
}

function deviceItem(d) {
  const li = document.createElement('li');
  li.className = 'passkey-item';

  const row = document.createElement('div');
  row.className = 'passkey-row';
  const name = document.createElement('strong');
  name.className = 'grow';
  name.textContent = d.device_name || tr('security.device_unnamed');
  const revokeBtn = document.createElement('button');
  revokeBtn.type = 'button';
  revokeBtn.className = 'danger';
  revokeBtn.textContent = tr('security.device_revoke');
  revokeBtn.onclick = () => revokeDevice(d);
  row.append(name, revokeBtn);

  const meta = document.createElement('div');
  meta.className = 'passkey-meta';
  const issued = document.createElement('span');
  issued.textContent = `${tr('security.device_issued_label')}: ${fmtTime(d.created_at)}`;
  const last = document.createElement('span');
  last.textContent = `${tr('security.device_last_used_label')}: ${d.last_used_at ? fmtTime(d.last_used_at) : tr('security.never')}`;
  meta.append(issued, last);

  li.append(row, meta);
  return li;
}

async function revokeDevice(d) {
  if (!confirm(tr('security.device_revoke_confirm'))) return;
  let res;
  try {
    res = await api('/api/device-tokens/' + encodeURIComponent(d.id), { method: 'DELETE' });
  } catch (_) { toast(tr('login.network')); return; }
  if (!res.ok) { toast(tr('security.device_revoke_failed')); return; }
  await loadDevices();
  toast(tr('security.device_revoked'));
}

async function loadPasskeys() {
  const list = $('passkeyList');
  const unavailable = $('passkeyUnavailable');
  const unsupported = $('passkeyBrowserUnsupported');
  unavailable.classList.add('hidden');
  unsupported.classList.toggle('hidden', passkeySupported());
  let res;
  try {
    res = await api('/api/passkeys');
  } catch (_) { return; }
  if (res.status === 503) {
    state.passkeyAvailable = false;
    unavailable.classList.remove('hidden');
    list.innerHTML = '';
    passkeyState.passkeys = [];
    $('addPasskeyBtn').disabled = true;
    return;
  }
  if (!res.ok) {
    showSecurityError(tr('security.delete_failed'));
    $('addPasskeyBtn').disabled = true;
    return;
  }
  let data;
  try { data = await res.json(); } catch (_) { showSecurityError(tr('security.delete_failed')); return; }
  passkeyState.rpId = data.rpId || '';
  passkeyState.userHandle = data.userHandle || '';
  passkeyState.passkeys = Array.isArray(data.passkeys) ? data.passkeys : [];
  state.passkeyAvailable = true;
  unavailable.classList.add('hidden');
  $('addPasskeyBtn').disabled = !passkeySupported();
  renderPasskeyList();
}

function renderPasskeyList() {
  const list = $('passkeyList');
  list.innerHTML = '';
  if (!passkeyState.passkeys.length) {
    const li = document.createElement('li');
    li.className = 'passkey-empty';
    li.textContent = tr('security.empty');
    list.appendChild(li);
    return;
  }
  for (const p of passkeyState.passkeys) list.appendChild(passkeyItem(p));
}

function passkeyItem(p) {
  const li = document.createElement('li');
  li.className = 'passkey-item';

  const row = document.createElement('div');
  row.className = 'passkey-row';
  const nameInput = document.createElement('input');
  nameInput.type = 'text';
  nameInput.maxLength = 100;
  nameInput.value = p.name || '';
  nameInput.setAttribute('aria-label', tr('security.passkey_name_aria'));
  const renameBtn = document.createElement('button');
  renameBtn.type = 'button';
  renameBtn.className = 'secondary';
  renameBtn.textContent = tr('security.rename');
  const deleteBtn = document.createElement('button');
  deleteBtn.type = 'button';
  deleteBtn.className = 'danger';
  deleteBtn.textContent = tr('security.delete');
  row.append(nameInput, renameBtn, deleteBtn);

  const meta = document.createElement('div');
  meta.className = 'passkey-meta';
  const created = document.createElement('span');
  created.textContent = `${tr('security.created_label')}: ${fmtTime(p.created_at)}`;
  const last = document.createElement('span');
  last.textContent = `${tr('security.last_used_label')}: ${p.last_used_at ? fmtTime(p.last_used_at) : tr('security.never')}`;
  meta.append(created, last);

  const delPanel = document.createElement('div');
  delPanel.className = 'passkey-delete hidden';
  const pwId = 'del-pw-' + String(p.id || '').replace(/[^a-zA-Z0-9_-]/g, '');
  const label = document.createElement('label');
  label.className = 'field-label';
  label.setAttribute('for', pwId);
  label.textContent = tr('security.delete_password_label');
  const pw = document.createElement('input');
  pw.type = 'password';
  pw.id = pwId;
  pw.autocomplete = 'current-password';
  const err = document.createElement('p');
  err.className = 'error-text';
  const actions = document.createElement('div');
  actions.className = 'row wrap mt-8';
  const confirmBtn = document.createElement('button');
  confirmBtn.type = 'button';
  confirmBtn.className = 'danger';
  confirmBtn.textContent = tr('security.delete_confirm');
  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'ghost';
  cancelBtn.textContent = tr('security.cancel');
  actions.append(confirmBtn, cancelBtn);
  delPanel.append(label, pw, err, actions);

  renameBtn.onclick = () => renamePasskey(p.id, nameInput.value);
  deleteBtn.onclick = () => {
    delPanel.classList.remove('hidden');
    pw.focus();
  };
  cancelBtn.onclick = () => {
    delPanel.classList.add('hidden');
    pw.value = '';
    err.textContent = '';
  };
  confirmBtn.onclick = () => deletePasskey(p.id, pw.value, err, confirmBtn);

  li.append(row, meta, delPanel);
  return li;
}

async function renamePasskey(id, rawName) {
  const name = String(rawName || '').trim();
  if (!name) { showSecurityError(tr('security.name_required')); return; }
  showSecurityError('');
  let res;
  try {
    res = await api('/api/passkeys/' + encodeURIComponent(id), {
      method: 'PATCH', body: JSON.stringify({ name }),
    });
  } catch (_) { return; }
  if (!res.ok) {
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (body.error === 'name_required') showSecurityError(tr('security.name_required'));
    else if (body.error === 'name_too_long') showSecurityError(tr('security.name_too_long'));
    else showSecurityError(tr('security.rename_failed'));
    return;
  }
  await loadPasskeys();
  toast(tr('security.renamed'));
}

async function deletePasskey(id, password, errEl, btn) {
  errEl.textContent = '';
  if (!password) { errEl.textContent = tr('security.password_required'); return; }
  btn.disabled = true;
  let res;
  try {
    res = await api('/api/passkeys/' + encodeURIComponent(id), {
      method: 'DELETE', body: JSON.stringify({ password }),
    });
  } catch (_) { btn.disabled = false; return; }
  if (!res.ok) {
    btn.disabled = false;
    if (res.status === 403) errEl.textContent = tr('security.invalid_password');
    else if (res.status === 503) { await loadPasskeys(); }
    else if (res.status === 404) { errEl.textContent = tr('security.delete_failed'); await loadPasskeys(); }
    else errEl.textContent = tr('security.delete_failed');
    return;
  }
  await loadPasskeys();
  if (state.passkeyAvailable) {
    signalAllAcceptedCredentials(
      passkeyState.rpId,
      passkeyState.userHandle,
      passkeyState.passkeys.map((p) => p.credential_id).filter(Boolean),
    );
  }
  toast(tr('security.deleted'));
}

async function addPasskey() {
  showSecurityError('');
  const password = $('newPasskeyPassword').value;
  const name = $('newPasskeyName').value.trim();
  if (!password) { showSecurityError(tr('security.password_required')); return; }
  if (!passkeySupported()) { showSecurityError(tr('security.browser_unsupported')); return; }
  const btn = $('addPasskeyBtn');
  btn.disabled = true;
  try {
    const res = await api('/api/passkeys/register/options', {
      method: 'POST', body: JSON.stringify({ password, name }),
    });
    if (res.status === 503) {
      $('passkeyUnavailable').classList.remove('hidden');
      return;
    }
    if (res.status === 403) { showSecurityError(tr('security.invalid_password')); return; }
    if (!res.ok) { showSecurityError(tr('security.register_failed')); return; }
    let data;
    try { data = await res.json(); } catch (_) { showSecurityError(tr('security.register_failed')); return; }
    if (!data || !data.publicKey) { showSecurityError(tr('security.register_failed')); return; }
    // RP ID はサーバーが返した options の rp.id を使う(ホスト名から推測しない)。
    const rpId = data.publicKey.rp && data.publicKey.rp.id ? data.publicKey.rp.id : '';
    let cred;
    try {
      const opts = parseCreationOptions(data.publicKey);
      cred = await navigator.credentials.create({ publicKey: opts });
    } catch (err) {
      showSecurityError(tr(passkeyErrorKey(err)));
      return;
    }
    if (!cred) { showSecurityError(tr('passkey.err_generic')); return; }
    let credJSON;
    try { credJSON = credentialToJSON(cred); } catch (_) { showSecurityError(tr('passkey.err_generic')); return; }
    const credId = credJSON.id || (cred.rawId ? bufferToB64url(cred.rawId) : '');
    let verify;
    try {
      verify = await api('/api/passkeys/register/verify', {
        method: 'POST', body: JSON.stringify(credJSON),
      });
    } catch (_) { showSecurityError(tr('login.network')); return; }
    if (!verify.ok) {
      if (verify.status === 400) {
        // サーバー検証に失敗した credential だけを端末側へ不明として通知する。
        signalUnknownCredential(rpId, credId);
        showSecurityError(tr('passkey.register_failed'));
      } else if (verify.status === 409) {
        showSecurityError(tr('passkey.register_exists'));
      } else if (verify.status === 503) {
        $('passkeyUnavailable').classList.remove('hidden');
        showSecurityError(tr('security.unavailable'));
      } else {
        showSecurityError(tr('security.register_failed'));
      }
      return;
    }
    $('newPasskeyName').value = '';
    $('newPasskeyPassword').value = '';
    await loadPasskeys();
    toast(tr('security.added'));
  } catch (_) {
    showSecurityError(tr('login.network'));
  } finally {
    if (state.passkeyAvailable && passkeySupported()) btn.disabled = false;
  }
}

// ---- Bot 管理(Bot 一覧・トークン・接続情報) ----
let botsState = [];
let connectionInfo = {};

function showBotError(msg) {
  const el = $('botError');
  if (el) el.textContent = msg || '';
}

function hideBotTokenOnce() {
  const box = $('botTokenOnce');
  if (box) box.classList.add('hidden');
  const val = $('botTokenValue');
  if (val) val.textContent = '';
  const label = $('botTokenOnceLabel');
  if (label) label.textContent = tr('security.bot_token_once');
}

function showBotToken(token, name) {
  const box = $('botTokenOnce');
  const val = $('botTokenValue');
  const label = $('botTokenOnceLabel');
  if (!box || !val) return;
  if (label) label.textContent = name ? tr('bots.token_once_for', { name }) : tr('security.bot_token_once');
  val.textContent = token || '';
  box.classList.remove('hidden');
  const copyBtn = $('botTokenCopyBtn');
  if (copyBtn) copyBtn.onclick = () => copyText(token || '');
}

async function loadConnectionInfo() {
  try {
    const res = await api('/api/bot');
    if (!res.ok) return;
    connectionInfo = await res.json();
    $('botBaseUrl').textContent = connectionInfo.base_url || '';
    $('botGatewayUrl').textContent = connectionInfo.gateway_url || '';
    $('botGuildId').textContent = connectionInfo.guild_id || '';
  } catch (_) { /* api() 側で処理 */ }
}

function renderBotIdList() {
  const list = $('botIdList');
  if (!list) return;
  list.innerHTML = '';
  if (!botsState.length) {
    const li = document.createElement('li');
    li.className = 'passkey-empty';
    li.textContent = tr('bots.empty');
    list.appendChild(li);
    return;
  }
  for (const b of botsState) {
    const li = document.createElement('li');
    li.className = 'passkey-item';
    const name = document.createElement('strong');
    name.textContent = b.name || '';
    const id = document.createElement('div');
    id.className = 'bot-id';
    id.textContent = b.id || '';
    li.append(name, id);
    list.appendChild(li);
  }
}

function renderBotList() {
  const list = $('botList');
  if (!list) return;
  list.innerHTML = '';
  if (!botsState.length) {
    const li = document.createElement('li');
    li.className = 'passkey-empty';
    li.textContent = tr('bots.empty');
    list.appendChild(li);
    renderBotIdList();
    return;
  }
  for (const b of botsState) list.appendChild(botItem(b));
  renderBotIdList();
}

function botItem(b) {
  const li = document.createElement('li');
  li.className = 'passkey-item';

  const row = document.createElement('div');
  row.className = 'passkey-row';
  const nameInput = document.createElement('input');
  nameInput.type = 'text';
  nameInput.maxLength = 100;
  nameInput.value = b.name || '';
  nameInput.setAttribute('aria-label', tr('bots.name_aria'));
  const renameBtn = document.createElement('button');
  renameBtn.type = 'button';
  renameBtn.className = 'secondary';
  renameBtn.textContent = tr('bots.save_name');
  renameBtn.onclick = () => renameBot(b.id, nameInput.value);
  row.append(nameInput, renameBtn);

  const meta = document.createElement('div');
  meta.className = 'passkey-meta';
  const idSpan = document.createElement('span');
  idSpan.className = 'bot-id';
  idSpan.textContent = `${tr('bots.id_label')}: ${b.id}`;
  const status = document.createElement('span');
  status.className = 'bot-status';
  if (b.has_token) {
    const at = b.token_issued_at ? fmtTime(b.token_issued_at) : '';
    status.textContent = tr('bots.token_issued') + (at ? ` (${tr('bots.token_issued_at')}: ${at})` : '');
  } else {
    status.textContent = tr('bots.token_none');
  }
  meta.append(idSpan, status);
  if (b.is_default) {
    const badge = document.createElement('span');
    badge.className = 'muted';
    badge.textContent = tr('bots.default_badge');
    meta.append(badge);
  }

  const actions = document.createElement('div');
  actions.className = 'row wrap bot-actions';
  const reissueBtn = document.createElement('button');
  reissueBtn.type = 'button';
  reissueBtn.className = 'secondary';
  reissueBtn.textContent = tr(b.has_token ? 'bots.reissue' : 'bots.issue');
  reissueBtn.onclick = () => reissueBotToken(b);
  const deleteBtn = document.createElement('button');
  deleteBtn.type = 'button';
  deleteBtn.className = 'danger';
  deleteBtn.textContent = tr('bots.delete');
  deleteBtn.onclick = () => deleteBot(b);
  actions.append(reissueBtn, deleteBtn);

  li.append(row, meta, actions);
  return li;
}

async function loadBots() {
  let res;
  try { res = await api('/api/bots'); } catch (_) { return; }
  if (!res.ok) return;
  let data;
  try { data = await res.json(); } catch (_) { return; }
  botsState = Array.isArray(data) ? data : [];
  renderBotList();
}

async function createBot() {
  showBotError('');
  const input = $('newBotName');
  const name = input.value.trim();
  if (!name) { showBotError(tr('bots.name_required')); return; }
  const btn = $('createBotBtn');
  btn.disabled = true;
  let res;
  try {
    res = await api('/api/bots', { method: 'POST', body: JSON.stringify({ name }) });
  } catch (_) {
    btn.disabled = false;
    showBotError(tr('login.network'));
    return;
  }
  btn.disabled = false;
  if (!res.ok) {
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (body.error === 'name_required') showBotError(tr('bots.name_required'));
    else if (body.error === 'name_too_long') showBotError(tr('bots.name_too_long'));
    else showBotError(tr('bots.create_failed'));
    return;
  }
  let data;
  try { data = await res.json(); } catch (_) { showBotError(tr('bots.create_failed')); return; }
  input.value = '';
  showBotToken(data.token || '', data.name || name);
  await loadBots();
  toast(tr('bots.created'));
}

async function renameBot(id, rawName) {
  showBotError('');
  const name = String(rawName || '').trim();
  if (!name) { showBotError(tr('bots.name_required')); return; }
  let res;
  try {
    res = await api('/api/bots/' + encodeURIComponent(id), { method: 'PATCH', body: JSON.stringify({ name }) });
  } catch (_) { showBotError(tr('login.network')); return; }
  if (!res.ok) {
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (body.error === 'name_required') showBotError(tr('bots.name_required'));
    else if (body.error === 'name_too_long') showBotError(tr('bots.name_too_long'));
    else showBotError(tr('bots.rename_failed'));
    return;
  }
  await loadBots();
  await loadConnectionInfo();
  toast(tr('bots.renamed'));
}

async function reissueBotToken(b) {
  showBotError('');
  if (!confirm(tr('bots.confirm_reissue', { name: b.name || '' }))) return;
  let res;
  try {
    res = await api('/api/bots/' + encodeURIComponent(b.id) + '/token', { method: 'POST' });
  } catch (_) { showBotError(tr('login.network')); return; }
  if (!res.ok) { showBotError(tr('bots.token_failed')); return; }
  let data;
  try { data = await res.json(); } catch (_) { showBotError(tr('bots.token_failed')); return; }
  showBotToken(data.token || '', data.name || b.name || '');
  await loadBots();
  toast(tr('bots.token_issued_toast', { name: data.name || b.name || '' }));
}

async function deleteBot(b) {
  showBotError('');
  if (!confirm(tr('bots.confirm_delete', { name: b.name || '' }))) return;
  let res;
  try {
    res = await api('/api/bots/' + encodeURIComponent(b.id), { method: 'DELETE' });
  } catch (_) { showBotError(tr('login.network')); return; }
  if (!res.ok) { showBotError(tr('bots.delete_failed')); return; }
  hideBotTokenOnce();
  await loadBots();
  await loadConnectionInfo();
  toast(tr('bots.deleted'));
}

// ---- 通知(Web Push) ----
let swReg = null;

function urlBase64ToUint8Array(base64String) {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(base64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

// iOS / iPadOS の判定(iPadOS は Mac を騙るのでタッチ有無で補足)。
function isIOS() {
  const ua = navigator.userAgent || '';
  return /iPad|iPhone|iPod/.test(ua) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
}

// ホーム画面に追加した PWA として起動しているか。
function isStandalone() {
  return window.matchMedia('(display-mode: standalone)').matches ||
    window.navigator.standalone === true;
}

// Push が使える環境か(SW + PushManager + Notification が揃っているか)。
function pushSupported() {
  return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

// iOS でタブから開いている等、鳴らない状態のときに誘導バナーを出す。
function updateGuidance() {
  const el = $('pushGuide');
  if (!el) return;
  // 既に通知 ON なら案内不要。
  if (Notification && Notification.permission === 'granted' && pushSupported()) {
    el.classList.add('hidden');
    return;
  }
  let msg = '';
  if (isIOS() && !isStandalone()) {
    // iOS はホーム画面 PWA でしか Web Push が動かない。
    msg = tr('push.guide_ios_pwa');
  } else if (!pushSupported()) {
    if (isIOS()) {
      msg = tr('push.guide_ios_old');
    } else {
      msg = tr('push.guide_unsupported');
    }
  }
  if (msg) { el.innerHTML = msg; el.classList.remove('hidden'); }
  else el.classList.add('hidden');
}

// ブランドバーと通知設定シートのステータスバッジを揃えて更新する。
function setNotifStatus(textKey, cls) {
  for (const id of ['notifDot', 'notifDotSheet']) {
    const el = $(id);
    if (el) { el.textContent = tr(textKey); el.className = 'status ' + cls; }
  }
}

async function refreshNotifStatus() {
  updateGuidance();
  if (!pushSupported()) {
    setNotifStatus('notif.unsupported', 'off');
    // iOS タブ時は「有効化」を押させて誘導を出したいので disabled にはしない。
    $('enableBtn').disabled = !isIOS();
    return;
  }
  $('enableBtn').disabled = false;
  swReg = await navigator.serviceWorker.getRegistration();
  const sub = swReg ? await swReg.pushManager.getSubscription() : null;
  if (sub && Notification.permission === 'granted') {
    setNotifStatus('notif.on', 'ok');
    $('enableBtn').classList.add('hidden');
    $('disableBtn').classList.remove('hidden');
  } else {
    setNotifStatus('notif.off', 'off');
    $('enableBtn').classList.remove('hidden');
    $('disableBtn').classList.add('hidden');
  }
}

async function enableNotifications() {
  // iOS でタブ起動だと PushManager が無く、購読しても鳴らない。先に誘導する。
  if (isIOS() && !isStandalone()) {
    updateGuidance();
    toast(tr('toast.add_to_home'));
    return;
  }
  if (!pushSupported()) {
    toast(tr('toast.webpush_unsupported'));
    updateGuidance();
    return;
  }
  const perm = await Notification.requestPermission();
  if (perm !== 'granted') {
    toast(perm === 'denied' ? tr('toast.notif_blocked') : tr('toast.notif_denied'));
    return;
  }
  swReg = await navigator.serviceWorker.register('/sw.js');
  await navigator.serviceWorker.ready;
  try {
    const { key } = await (await api('/api/vapid-public-key')).json();
    const sub = await swReg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(key),
    });
    await api('/api/subscribe', { method: 'POST', body: JSON.stringify(sub.toJSON()) });
    toast(tr('toast.notif_enabled'));
  } catch (e) {
    toast(tr('toast.subscribe_failed', { msg: (e && e.message ? e.message : e) }));
  }
  await refreshNotifStatus();
}

async function disableNotifications() {
  if (!swReg) swReg = await navigator.serviceWorker.getRegistration();
  const sub = swReg ? await swReg.pushManager.getSubscription() : null;
  if (sub) {
    await api('/api/unsubscribe', { method: 'POST', body: JSON.stringify({ endpoint: sub.endpoint }) });
    await sub.unsubscribe();
  }
  toast(tr('toast.notif_disabled'));
  await refreshNotifStatus();
}

async function testPush() {
  const d = await (await api('/api/test', { method: 'POST' })).json();
  // デバイスごとの結果(apple/fcm + ステータス)を要約して見せる。
  let detail = '';
  if (Array.isArray(d.results) && d.results.length) {
    detail = '\n' + d.results.map((r) => {
      const where = (r.host || '').includes('apple') ? tr('push.dev_apple')
        : (r.host || '').includes('google') ? tr('push.dev_fcm')
        : (r.host || tr('push.dev_unknown'));
      const st = r.error ? `ERR ${r.error}` : (r.pruned ? tr('push.expired', { status: r.status }) : `OK ${r.status}`);
      return `・${where}: ${st}`;
    }).join('\n');
  }
  toast(tr('push.sent', { sent: d.sent, subs: d.subscriptions, detail }));
}

// ---- チャンネル ----
async function loadChannels(selectId, selectMessageId) {
  // チャンネルとグループをまとめて取得(描画はグループ単位)。
  const [chs, grs] = await Promise.all([
    (await api('/api/channels')).json(),
    (await api('/api/groups')).json(),
  ]);
  state.channels = chs;
  state.groups = grs;
  renderChannelList();
  // 選択チャンネルを決める: 指定 > 既存維持 > 先頭
  let target = selectId || state.current;
  if (!state.channels.find((c) => c.id === target)) {
    target = state.channels.length ? state.channels[0].id : null;
  }
  if (target) await selectChannel(target, selectMessageId);
  else renderEmptyMain();
}

// channelItem は1チャンネル分の DOM を作る。ミュート表示・未読バッジは
// チャンネル別設定(badge / notify)に従う。
function channelCounts(c) {
  const unread = Math.max(0, Number(c && c.unread_count) || 0);
  const awaiting = Math.max(0, Number(c && c.awaiting_count) || 0);
  return { unread, awaiting, total: unread + awaiting };
}
function channelCountsLabel(counts) {
  return tr('channel.counts', { unread: counts.unread, awaiting: counts.awaiting });
}

function channelItem(c) {
  const div = document.createElement('div');
  div.className = 'channel-item' + (c.id === state.current ? ' active' : '') + (c.notify ? '' : ' muted');
  div.draggable = true;
  div.dataset.id = c.id;
  div.tabIndex = 0;
  div.setAttribute('role', 'button');
  if (c.id === state.current) div.setAttribute('aria-current', 'true');
  const counts = channelCounts(c);
  // 未読バッジは未読 + 未対応の合計。未対応があれば色とツールチップで区別する。
  const badgeClass = counts.awaiting > 0 ? 'badge awaiting' : 'badge';
  const badgeLabel = escapeAttr(channelCountsLabel(counts));
  const badge = (c.badge && counts.total > 0)
    ? `<span class="${badgeClass}" title="${badgeLabel}" aria-label="${badgeLabel}">${counts.total > 99 ? '99+' : counts.total}</span>` : '';
  const mute = c.notify ? '' : `<span class="mute-ico" role="img" title="${escapeAttr(tr('channel.muted'))}" aria-label="${escapeAttr(tr('channel.muted'))}">${ICONS.muted}</span>`;
  div.innerHTML = `
    <span class="grip" title="${escapeAttr(tr('grip.title'))}" aria-hidden="true">${ICONS.grip}</span>
    <span class="hash">#</span>
    <span class="cname">${escapeHtml(c.name)}</span>${badge}${mute}`;
  const open = () => { selectChannel(c.id); $('app').classList.remove('drawer-open'); };
  div.addEventListener('click', (e) => {
    // 長押しでメニューを出した直後の合成 click はチャンネル切替に使わない。
    if (lpSuppressEl === div) {
      lpSuppressEl = null;
      e.preventDefault();
      e.stopPropagation();
      const menu = $('channelContextMenu');
      if (menu && !menu.classList.contains('hidden')) {
        const first = menu.querySelector('.ctx-item');
        if (first) first.focus({ preventScroll: true });
      }
      return;
    }
    open();
  });
  div.addEventListener('mousedown', (e) => {
    if (lpSuppressEl === div) e.preventDefault();
  });
  div.addEventListener('pointerdown', (e) => {
    lpSuppressEl = null; // 新しい操作を始めたら前回の長押し抑制は解除する
    startLongPress(div, e, openChannelMenu);
  });
  div.addEventListener('contextmenu', (e) => {
    // ブラウザ標準のメニューは出さず、カスタムメニューを開く。
    e.preventDefault();
    e.stopPropagation();
    cancelLongPress();
    // 長押し直後にブラウザが同じ要素へ contextmenu を送っても二重に開かない。
    if (lastLongPressEl === div && Date.now() - lastLongPressAt < 800) return;
    const r = div.getBoundingClientRect();
    let x = e.clientX;
    let y = e.clientY;
    if (!x && !y) { // キーボード(Shift+F10 / メニューキー)で開いた場合
      x = r.left + 8;
      y = r.bottom;
    }
    openChannelMenu(div, x, y);
  });
  div.onkeydown = (e) => {
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); }
    else if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
      e.preventDefault();
      const r = div.getBoundingClientRect();
      openChannelMenu(div, r.left + 8, r.bottom);
    }
  };
  wireChannelDrag(div);
  return div;
}

// ---- チャンネル右クリック / 長押しメニュー ----
// メニューが扱う ID は API レスポンスの channel.id を channelItem の data-id に
// 保持したものをそのまま使う(表示名から組み立てない)。
const LONG_PRESS_MS = 500;
const LONG_PRESS_SLOP = 10;
let lpTimer = null;
let lpEl = null;
let lpPointerId = null;
let lpX = 0;
let lpY = 0;
let lpSuppressEl = null;
let lpSuppressTimer = null;
let lastTouchPointerAt = 0;
let lastLongPressAt = 0;
let lastLongPressEl = null;
let ctxMenuTrigger = null;
let lpOpenMenu = null;

function cancelLongPress() {
  if (lpTimer !== null) { clearTimeout(lpTimer); lpTimer = null; }
  lpEl = null;
  lpPointerId = null;
  lpOpenMenu = null;
}

function startLongPress(el, e, openMenu) {
  if (e.pointerType === 'mouse') return; // マウスは contextmenu イベントで開く
  if (e.isPrimary === false) return;
  if (e.target && e.target.closest && e.target.closest('.grip')) return; // 並び替えハンドルは対象外
  lastTouchPointerAt = Date.now();
  cancelLongPress();
  lpEl = el;
  lpPointerId = e.pointerId;
  lpX = e.clientX;
  lpY = e.clientY;
  lpOpenMenu = openMenu;
  lpTimer = setTimeout(() => {
    lpTimer = null;
    const target = lpEl;
    const open = lpOpenMenu;
    if (!target || !open) return;
    lastLongPressAt = Date.now();
    lastLongPressEl = target;
    lpSuppressEl = target;
    if (lpSuppressTimer !== null) clearTimeout(lpSuppressTimer);
    lpSuppressTimer = setTimeout(() => {
      if (lpSuppressEl === target) lpSuppressEl = null;
    }, 800);
    open(target, lpX, lpY);
  }, LONG_PRESS_MS);
}

function moveLongPress(e) {
  if (lpTimer === null || e.pointerId !== lpPointerId) return;
  if (Math.hypot(e.clientX - lpX, e.clientY - lpY) > LONG_PRESS_SLOP) cancelLongPress();
}

function endLongPress(e) {
  if (e.pointerId !== lpPointerId) return;
  cancelLongPress();
}

// openChannelMenu はチャンネル要素の data-id(API 由来)を使ってメニューを開く。
function openChannelMenu(el, x, y) {
  const id = el && el.dataset ? el.dataset.id : '';
  if (!id) return;
  closeMessageMenu(false);
  const menu = $('channelContextMenu');
  if (!menu) return;
  const ch = state.channels.find((c) => c.id === id);
  const name = ch ? (ch.name || '') : '';
  menu.dataset.channelId = id;
  menu.dataset.channelName = name;
  $('ctxChannelId').textContent = id;
  ctxMenuTrigger = el;
  menu.classList.remove('hidden');
  positionContextMenu(menu, x, y);
  const first = menu.querySelector('.ctx-item');
  if (first) first.focus({ preventScroll: true });
}

// positionContextMenu は画面端ではみ出さないよう、実測サイズで位置を補正する。
function positionContextMenu(menu, x, y) {
  menu.style.left = '0px';
  menu.style.top = '0px';
  const rect = menu.getBoundingClientRect();
  const pad = 8;
  const vw = window.innerWidth || document.documentElement.clientWidth;
  const vh = window.innerHeight || document.documentElement.clientHeight;
  let left = x;
  let top = y;
  if (left + rect.width > vw - pad) left = vw - pad - rect.width;
  if (top + rect.height > vh - pad) top = vh - pad - rect.height;
  if (left < pad) left = pad;
  if (top < pad) top = pad;
  menu.style.left = Math.round(left) + 'px';
  menu.style.top = Math.round(top) + 'px';
}

function closeChannelMenu(restoreFocus) {
  const menu = $('channelContextMenu');
  if (!menu || menu.classList.contains('hidden')) return;
  menu.classList.add('hidden');
  menu.dataset.channelId = '';
  menu.dataset.channelName = '';
  const trigger = ctxMenuTrigger;
  ctxMenuTrigger = null;
  if (restoreFocus && trigger && document.contains(trigger)) {
    try { trigger.focus({ preventScroll: true }); } catch (_) {}
  }
}

function wireChannelContextMenu() {
  const menu = $('channelContextMenu');
  if (!menu) return;
  menu.querySelectorAll('.ctx-item').forEach((item) => {
    item.addEventListener('click', () => {
      const id = menu.dataset.channelId || '';
      const name = menu.dataset.channelName || '';
      const action = item.dataset.action;
      if (action === 'settings') {
        closeChannelMenu(false);
        openSettings(id);
      } else if (action === 'copy-id') {
        closeChannelMenu(true);
        if (id) copyText(id);
      } else if (action === 'copy-name') {
        closeChannelMenu(true);
        if (name) copyText(name);
      } else if (action === 'archive-read') {
        closeChannelMenu(false);
        if (id) archiveReadMessages(id, name);
      }
    });
  });
  menu.addEventListener('keydown', (e) => {
    const items = Array.from(menu.querySelectorAll('.ctx-item'));
    if (!items.length) return;
    const idx = items.indexOf(document.activeElement);
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      items[(idx + 1) % items.length].focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      items[idx <= 0 ? items.length - 1 : idx - 1].focus();
    } else if (e.key === 'Home') {
      e.preventDefault();
      items[0].focus();
    } else if (e.key === 'End') {
      e.preventDefault();
      items[items.length - 1].focus();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeChannelMenu(true);
    } else if (e.key === 'Tab') {
      e.preventDefault();
      closeChannelMenu(true);
    }
  });
  // メニュー外クリック / スクロール / リサイズで閉じる。
  document.addEventListener('pointerdown', (e) => {
    if (menu.classList.contains('hidden')) return;
    if (menu.contains(e.target)) return;
    closeChannelMenu(false);
  }, true);
  window.addEventListener('scroll', () => closeChannelMenu(false), true);
  window.addEventListener('resize', () => closeChannelMenu(false));
}

// ---- メッセージ右クリック / 長押しメニュー ----
let msgMenuTrigger = null;

function openMessageMenu(el, x, y) {
  const id = el && el.dataset ? el.dataset.id : '';
  if (!id || !findMessage(id)) return;
  closeChannelMenu(false);
  const menu = $('messageContextMenu');
  if (!menu) return;
  menu.dataset.messageId = String(id);
  msgMenuTrigger = el;
  menu.classList.remove('hidden');
  positionContextMenu(menu, x, y);
  const first = menu.querySelector('.ctx-item');
  if (first) first.focus({ preventScroll: true });
}

function closeMessageMenu(restoreFocus) {
  const menu = $('messageContextMenu');
  if (!menu || menu.classList.contains('hidden')) return;
  menu.classList.add('hidden');
  menu.dataset.messageId = '';
  const trigger = msgMenuTrigger;
  msgMenuTrigger = null;
  if (restoreFocus && trigger && document.contains(trigger)) {
    try { trigger.focus({ preventScroll: true }); } catch (_) {}
  }
}

function wireMessageContextMenu() {
  const menu = $('messageContextMenu');
  if (!menu) return;
  menu.querySelectorAll('.ctx-item').forEach((item) => {
    item.addEventListener('click', () => {
      const id = menu.dataset.messageId || '';
      const action = item.dataset.action;
      closeMessageMenu(false);
      if (!id) return;
      if (action === 'read') markMessageRead(id);
      else if (action === 'unread') markMessageUnread(id);
      else if (action === 'delete') deleteMessageWithConfirm(id);
    });
  });
  menu.addEventListener('keydown', (e) => {
    const items = Array.from(menu.querySelectorAll('.ctx-item'));
    if (!items.length) return;
    const idx = items.indexOf(document.activeElement);
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      items[(idx + 1) % items.length].focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      items[idx <= 0 ? items.length - 1 : idx - 1].focus();
    } else if (e.key === 'Home') {
      e.preventDefault();
      items[0].focus();
    } else if (e.key === 'End') {
      e.preventDefault();
      items[items.length - 1].focus();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeMessageMenu(true);
    } else if (e.key === 'Tab') {
      e.preventDefault();
      closeMessageMenu(true);
    }
  });
  // メニュー外クリック / スクロール / リサイズで閉じる。
  document.addEventListener('pointerdown', (e) => {
    if (menu.classList.contains('hidden')) return;
    if (menu.contains(e.target)) return;
    closeMessageMenu(false);
  }, true);
  window.addEventListener('scroll', () => closeMessageMenu(false), true);
  window.addEventListener('resize', () => closeMessageMenu(false));
}

function renderChannelList() {
  const el = $('channelList');
  el.innerHTML = '';
  // 未所属チャンネルを先頭に並べる。
  for (const c of state.channels) {
    if (!c.group_id) el.appendChild(channelItem(c));
  }
  // グループは position 順。各グループの見出し + 配下チャンネル。
  const groups = state.groups.slice().sort((a, b) => a.position - b.position);
  for (const g of groups) {
    const wrap = document.createElement('div');
    wrap.className = 'group';
    wrap.dataset.gid = g.id;

    // 折りたたみ時は配下チャンネルの未読 + 未対応を見出しに合算表示する(badge=ON のみ)。
    let groupTotal = 0;
    let groupAwaiting = false;
    for (const c of state.channels) {
      if (c.group_id === g.id && c.badge) {
        const counts = channelCounts(c);
        groupTotal += counts.total;
        if (counts.awaiting > 0) groupAwaiting = true;
      }
    }
    const gBadge = (g.collapsed && groupTotal > 0)
      ? `<span class="badge gbadge${groupAwaiting ? ' awaiting' : ''}">${groupTotal > 99 ? '99+' : groupTotal}</span>` : '';

    const head = document.createElement('div');
    head.className = 'group-head' + (g.collapsed ? ' collapsed' : '');
    head.dataset.gid = g.id;
    head.draggable = true;
    head.tabIndex = 0;
    head.setAttribute('role', 'button');
    head.setAttribute('aria-expanded', g.collapsed ? 'false' : 'true');
    head.innerHTML = `
      <span class="chevron" aria-hidden="true">${ICONS.chevron}</span>
      <span class="ghandle" title="${escapeAttr(tr('grip.title'))}" aria-hidden="true">${ICONS.grip}</span>
      <span class="gname">${escapeHtml(g.name)}</span>${gBadge}
      <button type="button" class="gmenu grename" title="${escapeAttr(tr('group.rename_prompt'))}" aria-label="${escapeAttr(tr('group.rename_prompt'))}">${ICONS.edit}</button>
      <button type="button" class="gmenu gdelete" title="${escapeAttr(tr('common.delete'))}" aria-label="${escapeAttr(tr('common.delete'))}">${ICONS.trash}</button>`;
    head.onclick = (e) => {
      if (e.target.closest('.gmenu') || e.target.closest('.ghandle')) return;
      toggleGroupCollapse(g);
    };
    head.onkeydown = (e) => {
      if (e.target.closest('.gmenu') || e.target.closest('.ghandle')) return;
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggleGroupCollapse(g); }
    };
    head.querySelector('.grename').onclick = (e) => { e.stopPropagation(); renameGroup(g); };
    head.querySelector('.gdelete').onclick = (e) => { e.stopPropagation(); deleteGroup(g); };

    const kids = document.createElement('div');
    kids.className = 'group-children' + (g.collapsed ? ' collapsed' : '');
    for (const c of state.channels) {
      if (c.group_id === g.id) kids.appendChild(channelItem(c));
    }
    wireGroupHead(head);
    wrap.appendChild(head);
    wrap.appendChild(kids);
    el.appendChild(wrap);
  }
}

// ---- チャンネル並び替え(ドラッグ&ドロップ) ----
// dragKind は 'channel' か 'group'。dragId は対象 id。
let dragKind = null;
let dragId = null;

function clearDropMarks() {
  document.querySelectorAll('.channel-item, .group-head').forEach((x) =>
    x.classList.remove('dragging', 'drop-before', 'drop-after', 'drop-into'));
}

function wireChannelDrag(el) {
  el.addEventListener('dragstart', (e) => {
    e.stopPropagation();
    if (Date.now() - lastTouchPointerAt < 1000) { e.preventDefault(); return; }
    dragKind = 'channel';
    dragId = el.dataset.id;
    el.classList.add('dragging');
    e.dataTransfer.effectAllowed = 'move';
    try { e.dataTransfer.setData('text/plain', dragId); } catch (_) {}
  });
  el.addEventListener('dragend', () => { dragKind = null; dragId = null; clearDropMarks(); });
  el.addEventListener('dragover', (e) => {
    if (dragKind !== 'channel') return;
    e.preventDefault();
    if (!dragId || el.dataset.id === dragId) return;
    const before = e.offsetY < el.offsetHeight / 2;
    el.classList.toggle('drop-before', before);
    el.classList.toggle('drop-after', !before);
  });
  el.addEventListener('dragleave', () => el.classList.remove('drop-before', 'drop-after'));
  el.addEventListener('drop', (e) => {
    if (dragKind !== 'channel') return;
    e.preventDefault();
    e.stopPropagation();
    const before = el.classList.contains('drop-before');
    el.classList.remove('drop-before', 'drop-after');
    if (dragId && el.dataset.id !== dragId) {
      const dst = state.channels.find((c) => c.id === el.dataset.id);
      reorderChannel(dragId, dst ? (dst.group_id || '') : '', el.dataset.id, before);
    }
  });
}

// グループ見出しのドラッグ: 自身はグループ並び替え、チャンネルが乗ったら
// そのグループへ取り込む(drop-into)。
function wireGroupHead(head) {
  head.addEventListener('dragstart', (e) => {
    dragKind = 'group';
    dragId = head.dataset.gid;
    head.classList.add('dragging');
    e.dataTransfer.effectAllowed = 'move';
    try { e.dataTransfer.setData('text/plain', dragId); } catch (_) {}
  });
  head.addEventListener('dragend', () => { dragKind = null; dragId = null; clearDropMarks(); });
  head.addEventListener('dragover', (e) => {
    e.preventDefault();
    if (dragKind === 'channel') head.classList.add('drop-into');
    else if (dragKind === 'group' && head.dataset.gid !== dragId) head.classList.add('drop-before');
  });
  head.addEventListener('dragleave', () => head.classList.remove('drop-into', 'drop-before'));
  head.addEventListener('drop', (e) => {
    e.preventDefault();
    e.stopPropagation();
    head.classList.remove('drop-into', 'drop-before');
    if (dragKind === 'channel' && dragId) {
      reorderChannel(dragId, head.dataset.gid, null, false); // グループ末尾へ取り込む
    } else if (dragKind === 'group' && dragId && head.dataset.gid !== dragId) {
      reorderGroup(dragId, head.dataset.gid);
    }
  });
}

// reorderChannel は src を dstGroupId 内の dst の前/後へ移動する(楽観的更新)。
// dstId が null ならそのグループの末尾へ。group_id も合わせて更新する。
async function reorderChannel(srcId, dstGroupId, dstId, before) {
  const arr = state.channels;
  const src = arr.find((c) => c.id === srcId);
  if (!src) return;
  src.group_id = dstGroupId || '';
  arr.splice(arr.indexOf(src), 1); // 元位置から抜く
  let to;
  if (dstId) {
    const dst = arr.find((c) => c.id === dstId);
    to = arr.indexOf(dst);
    if (to < 0) return;
    if (!before) to += 1;
  } else {
    // グループ見出しへのドロップ: そのグループの末尾(配列上の最後)へ。
    let last = -1;
    arr.forEach((c, i) => { if ((c.group_id || '') === (dstGroupId || '')) last = i; });
    to = last >= 0 ? last + 1 : arr.length;
  }
  arr.splice(to, 0, src);
  renderChannelList();
  await persistLayout();
}

// persistLayout は現在の配列順と所属グループをサーバーへ保存する。
async function persistLayout() {
  const layout = state.channels.map((c) => ({ id: c.id, group_id: c.group_id || '' }));
  try {
    await api('/api/channels/reorder', { method: 'POST', body: JSON.stringify({ layout }) });
  } catch (_) {
    toast(tr('toast.reorder_failed'));
    await loadChannels(state.current);
  }
}

// ---- グループ操作 ----
async function addGroup() {
  const name = prompt(tr('group.new_prompt'));
  if (name == null || !name.trim()) return;
  const res = await api('/api/groups', { method: 'POST', body: JSON.stringify({ name: name.trim() }) });
  if (!res.ok) { const e = await res.json(); toast(e.error || tr('toast.create_failed')); return; }
  await loadChannels(state.current);
  toast(tr('toast.group_created'));
}

async function renameGroup(g) {
  const name = prompt(tr('group.rename_prompt'), g.name);
  if (name == null || !name.trim() || name.trim() === g.name) return;
  await api('/api/groups/' + g.id, { method: 'PATCH', body: JSON.stringify({ name: name.trim() }) });
  await loadChannels(state.current);
}

async function deleteGroup(g) {
  if (!confirm(tr('confirm.delete_group', { name: g.name }))) return;
  await api('/api/groups/' + g.id, { method: 'DELETE' });
  await loadChannels(state.current);
  toast(tr('toast.group_deleted'));
}

async function toggleGroupCollapse(g) {
  g.collapsed = !g.collapsed; // 楽観的更新
  renderChannelList();
  await api('/api/groups/' + g.id, { method: 'PATCH', body: JSON.stringify({ collapsed: g.collapsed }) });
}

async function reorderGroup(srcId, dstId) {
  const ids = state.groups.slice().sort((a, b) => a.position - b.position).map((g) => g.id);
  const from = ids.indexOf(srcId);
  if (from < 0) return;
  ids.splice(from, 1);
  let to = ids.indexOf(dstId);
  if (to < 0) return;
  ids.splice(to, 0, srcId); // 見出しの前へ挿入
  ids.forEach((id, i) => { const g = state.groups.find((x) => x.id === id); if (g) g.position = i; });
  renderChannelList();
  try {
    await api('/api/groups/reorder', { method: 'POST', body: JSON.stringify({ order: ids }) });
  } catch (_) {
    toast(tr('toast.reorder_failed'));
    await loadChannels(state.current);
  }
}

function renderEmptyMain() {
  state.current = null;
  state.messages = [];
  state.selectedId = null;
  state.detailOpen = false;
  $('curChannelName').textContent = '—';
  $('curTopic').textContent = '';
  renderMessageList();
  renderMessageDetail();
  updateMobileView();
}

// 既読にしたチャンネルの通知を閉じる。Web Push の通知は Service Worker が
// channel の tag で閉じる。
function dismissChannelNotifications(channelId) {
  if (!('serviceWorker' in navigator)) return;
  navigator.serviceWorker.getRegistration().then((reg) => {
    if (!reg) return;
    const worker = reg.active || navigator.serviceWorker.controller;
    if (worker) {
      worker.postMessage({ type: 'dismiss', channel: channelId });
      return;
    }
    return reg.getNotifications({ tag: 'noticord-' + channelId }).then((ns) => {
      ns.forEach((n) => n.close());
    });
  }).catch(() => {});
}

async function selectChannel(id, messageId) {
  state.current = id;
  state.selectedId = null;
  state.detailOpen = false;
  state.messages = [];
  dismissChannelNotifications(id);
  api('/api/channels/' + encodeURIComponent(id) + '/dismiss', { method: 'POST' }).catch(() => {});
  const ch = state.channels.find((c) => c.id === id);
  renderChannelList();
  if (ch) {
    $('curChannelName').textContent = ch.name;
    $('curTopic').textContent = ch.topic || '';
  }
  // URL に反映(通知クリック動線と同形式)
  const u = new URL(location.href);
  u.searchParams.set('c', id);
  if (messageId) u.searchParams.set('m', messageId);
  else u.searchParams.delete('m');
  history.replaceState(null, '', u);
  renderMessageList();
  renderMessageDetail();
  updateMobileView();
  await loadMessages();
  if (messageId) {
    if (findMessage(messageId)) {
      selectMessage(messageId);
    } else {
      const fallback = new URL(location.href);
      fallback.searchParams.delete('m');
      history.replaceState(null, '', fallback);
    }
  }
}

async function createChannel() {
  const name = $('newChannelName').value;
  if (!name.trim()) { toast(tr('toast.name_required')); return; }
  const res = await api('/api/channels', { method: 'POST', body: JSON.stringify({
    name, topic: $('newChannelTopic').value,
  }) });
  if (!res.ok) { const e = await res.json(); toast(e.error || tr('toast.create_failed')); return; }
  const { channel: c, webhook } = await res.json();
  $('newChannelName').value = ''; $('newChannelTopic').value = '';
  closeModals();
  await loadChannels(c.id);
  // Webhook 専用コンセプト: 自動発行された URL をその場で提示して即コピーできるように。
  if (webhook && webhook.url) {
    $('createdTitle').textContent = tr('created.heading', { name: c.name });
    $('createdUrl').textContent = webhook.url;
    $('createdCopyBtn').onclick = () => copyText(webhook.url);
    openModal('createdModal');
  } else {
    toast(tr('toast.channel_created', { name: c.name }));
  }
}

// ---- メッセージ ----
function messageRank(m) {
  if (m.awaiting) return 0;
  if (m.unread) return 1;
  return 2;
}

function sortMessages() {
  state.messages.sort((a, b) => {
    const r = messageRank(a) - messageRank(b);
    if (r) return r;
    const ca = Number(a.created_at) || 0;
    const cb = Number(b.created_at) || 0;
    if (cb !== ca) return cb - ca;
    return (Number(b.id) || 0) - (Number(a.id) || 0);
  });
}

function findMessage(id) {
  return state.messages.find((m) => String(m.id) === String(id)) || null;
}

function messagePreviewText(m) {
  let text = String(m.content || '').replace(/\s+/g, ' ').trim();
  if (!text && m.embeds && m.embeds !== '[]') {
    try {
      const embeds = JSON.parse(m.embeds);
      if (Array.isArray(embeds)) {
        for (const e of embeds) {
          if (!e || typeof e !== 'object') continue;
          const parts = [];
          if (typeof e.title === 'string') parts.push(e.title);
          if (typeof e.description === 'string') parts.push(e.description);
          const combined = parts.join(' ').replace(/\s+/g, ' ').trim();
          if (combined) { text = combined; break; }
        }
      }
    } catch (_) {}
  }
  if (!text && Array.isArray(m.attachments)) {
    const names = m.attachments.map((a) => a && a.filename).filter(Boolean);
    if (names.length) text = names.join(', ');
  }
  return text;
}

function renderMessageList() {
  const el = $('messageList');
  if (!el) return;
  sortMessages();
  el.innerHTML = '';
  if (!state.current) {
    const key = state.channels.length ? 'timeline.select_channel' : 'timeline.no_channels';
    el.innerHTML = `<p class="center">${escapeHtml(tr(key))}</p>`;
    return;
  }
  if (!state.messages.length) {
    el.innerHTML = `<p class="center">${escapeHtml(tr('mailbox.empty'))}</p>`;
    return;
  }
  for (const m of state.messages) {
    const row = document.createElement('div');
    const selected = String(m.id) === String(state.selectedId);
    row.className = 'mail-row' + (m.awaiting ? ' awaiting' : '') + (m.unread ? ' unread' : '') + (selected ? ' selected' : '');
    row.dataset.id = String(m.id);
    row.tabIndex = 0;
    row.setAttribute('role', 'button');
    row.setAttribute('aria-pressed', selected ? 'true' : 'false');
    const name = m.username || 'noticord';
    const unreadLabel = escapeAttr(tr('mailbox.unread'));
    const status = m.awaiting
      ? `<span class="mail-badge awaiting">${escapeHtml(tr('mailbox.awaiting'))}</span>`
      : (m.unread ? `<span class="unread-dot" role="img" aria-label="${unreadLabel}" title="${unreadLabel}"></span>` : '');
    const preview = escapeHtml(messagePreviewText(m));
    row.innerHTML = `
      <span class="mail-status">${status}</span>
      <span class="mail-body">
        <span class="mail-top">
          <span class="mail-author">${escapeHtml(name)}</span>
          <span class="mail-time">${escapeHtml(fmtTime(m.created_at))}</span>
        </span>
        <span class="mail-preview">${preview}</span>
      </span>`;
    row.addEventListener('click', (e) => {
      // 長押しでメニューを出した直後の合成 click は選択に使わない。
      if (lpSuppressEl === row) {
        lpSuppressEl = null;
        e.preventDefault();
        e.stopPropagation();
        const menu = $('messageContextMenu');
        if (menu && !menu.classList.contains('hidden')) {
          const first = menu.querySelector('.ctx-item');
          if (first) first.focus({ preventScroll: true });
        }
        return;
      }
      selectMessage(m.id);
    });
    row.addEventListener('mousedown', (e) => {
      if (lpSuppressEl === row) e.preventDefault();
    });
    row.addEventListener('pointerdown', (e) => {
      lpSuppressEl = null;
      startLongPress(row, e, openMessageMenu);
    });
    row.addEventListener('contextmenu', (e) => {
      e.preventDefault();
      e.stopPropagation();
      cancelLongPress();
      if (lastLongPressEl === row && Date.now() - lastLongPressAt < 800) return;
      const r = row.getBoundingClientRect();
      let x = e.clientX;
      let y = e.clientY;
      if (!x && !y) {
        x = r.left + 8;
        y = r.top + Math.min(24, r.height / 2);
      }
      openMessageMenu(row, x, y);
    });
    row.onkeydown = (e) => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); selectMessage(m.id); }
      else if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
        e.preventDefault();
        const r = row.getBoundingClientRect();
        openMessageMenu(row, r.left + 8, r.top + Math.min(24, r.height / 2));
      }
    };
    el.appendChild(row);
  }
  updateDetailNav();
}

function selectedIndex() {
  if (state.selectedId == null) return -1;
  return state.messages.findIndex((m) => String(m.id) === String(state.selectedId));
}

function updateDetailNav() {
  const prev = $('prevMsgBtn');
  const next = $('nextMsgBtn');
  const pos = $('detailPosition');
  if (!prev || !next) return;
  const idx = selectedIndex();
  const total = state.messages.length;
  prev.disabled = idx <= 0;
  next.disabled = idx < 0 || idx >= total - 1;
  if (pos) pos.textContent = idx >= 0 ? `${idx + 1} / ${total}` : '';
}

function renderMessageDetail(preserveScroll) {
  const el = $('messageDetail');
  if (!el) return;
  const scroll = preserveScroll ? el.scrollTop : 0;
  const m = state.selectedId != null ? findMessage(state.selectedId) : null;
  if (!m) {
    el.innerHTML = `<p class="center">${escapeHtml(tr(state.current ? 'mailbox.select_message' : 'timeline.select_channel'))}</p>`;
  } else {
    el.innerHTML = '';
    const row = renderMessage(m);
    row.classList.add('detail-message');
    el.appendChild(row);
    el.scrollTop = scroll;
  }
  updateDetailNav();
}

function updateMobileView() {
  const mb = $('mailbox');
  if (mb) mb.classList.toggle('detail-open', !!state.detailOpen);
  const back = $('detailBackBtn');
  if (back) back.setAttribute('aria-hidden', state.detailOpen ? 'false' : 'true');
}

function selectMessage(id) {
  const m = findMessage(id);
  if (!m) return;
  state.selectedId = m.id;
  if (m.unread) {
    m.unread = false;
    if (!m.read_at) m.read_at = Math.floor(Date.now() / 1000) || 1;
    const ch = state.channels.find((c) => c.id === state.current);
    if (ch) {
      ch.unread_count = Math.max(0, (Number(ch.unread_count) || 0) - 1);
      renderChannelList();
    }
    dismissChannelNotifications(state.current);
    api('/api/messages/' + encodeURIComponent(m.id) + '/read', { method: 'POST' }).catch(() => {});
  }
  state.detailOpen = true;
  sortMessages();
  renderMessageList();
  renderMessageDetail(false);
  updateMobileView();
}

function refreshMessageViews() {
  sortMessages();
  renderMessageList();
  if (state.selectedId != null) renderMessageDetail(true);
  else updateDetailNav();
  updateMobileView();
}

// markMessageRead / markMessageUnread は一覧メニューからの即時操作。
function markMessageRead(id) {
  const m = findMessage(id);
  if (!m) return;
  const ch = state.channels.find((c) => c.id === state.current);
  if (m.unread) {
    m.unread = false;
    if (!m.read_at) m.read_at = Math.floor(Date.now() / 1000) || 1;
    if (ch) {
      ch.unread_count = Math.max(0, (Number(ch.unread_count) || 0) - 1);
      renderChannelList();
    }
  }
  api('/api/messages/' + encodeURIComponent(m.id) + '/read', { method: 'POST' }).catch(() => {});
  refreshMessageViews();
}

function markMessageUnread(id) {
  const m = findMessage(id);
  if (!m) return;
  const ch = state.channels.find((c) => c.id === state.current);
  if (!m.unread) {
    m.unread = true;
    m.read_at = 0;
    if (ch) {
      ch.unread_count = (Number(ch.unread_count) || 0) + 1;
      renderChannelList();
    }
  }
  api('/api/messages/' + encodeURIComponent(m.id) + '/unread', { method: 'POST' }).catch(() => {});
  refreshMessageViews();
}

async function deleteMessageWithConfirm(id) {
  if (!confirm(tr('confirm.delete_message'))) return;
  let res;
  try {
    res = await api('/api/messages/' + encodeURIComponent(id), { method: 'DELETE' });
  } catch (_) {
    toast(tr('toast.delete_failed'));
    return;
  }
  if (!res.ok) { toast(tr('toast.delete_failed')); return; }
  if (state.current) onLiveDelete(state.current, id);
  toast(tr('toast.message_deleted'));
}

async function archiveReadMessages(id, name) {
  if (!confirm(tr('confirm.archive_read', { name: name || '' }))) return;
  let res;
  try {
    res = await api('/api/channels/' + encodeURIComponent(id) + '/archive', { method: 'POST' });
  } catch (_) {
    toast(tr('toast.archive_failed'));
    return;
  }
  if (!res.ok) { toast(tr('toast.archive_failed')); return; }
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (id === state.current) await loadMessages();
  await refreshChannelCounts();
  toast(tr('toast.archived', { count: Number(body.deleted) || 0 }));
}

function selectNeighbor(delta) {
  sortMessages();
  const idx = selectedIndex();
  if (idx < 0) return;
  const next = state.messages[idx + delta];
  if (next) selectMessage(next.id);
}

function backToList() {
  state.detailOpen = false;
  updateMobileView();
}

async function refreshChannelCounts() {
  try {
    const chs = await (await api('/api/channels')).json();
    if (!Array.isArray(chs)) return;
    const byId = new Map(chs.map((c) => [c.id, c]));
    for (const c of state.channels) {
      const fresh = byId.get(c.id);
      if (fresh) {
        c.unread_count = fresh.unread_count;
        c.awaiting_count = fresh.awaiting_count;
      }
    }
    renderChannelList();
  } catch (_) {}
}

async function loadMessages() {
  const cid = state.current;
  if (!cid) {
    state.messages = [];
    state.selectedId = null;
    state.detailOpen = false;
    renderMessageList();
    renderMessageDetail();
    updateMobileView();
    return;
  }
  const msgs = await (await api(`/api/channels/${cid}/messages?limit=500`)).json();
  if (state.current !== cid) return;
  state.messages = Array.isArray(msgs) ? msgs : [];
  if (state.selectedId != null && !findMessage(state.selectedId)) {
    state.selectedId = null;
    state.detailOpen = false;
  }
  sortMessages();
  renderMessageList();
  renderMessageDetail(true);
  updateMobileView();
}

// onLiveMessage は SSE で届いた新着メッセージを一覧とカウントへ反映する。
function onLiveMessage(cid, m) {
  if (!m || m.id == null) return;
  const ch = state.channels.find((c) => c.id === cid);
  if (ch) {
    if (m.unread) ch.unread_count = (Number(ch.unread_count) || 0) + 1;
    if (m.awaiting) ch.awaiting_count = (Number(ch.awaiting_count) || 0) + 1;
    renderChannelList();
  }
  if (cid !== state.current) return;
  const idx = state.messages.findIndex((x) => String(x.id) === String(m.id));
  if (idx >= 0) state.messages[idx] = m;
  else state.messages.push(m);
  sortMessages();
  renderMessageList();
  if (state.selectedId != null && String(state.selectedId) === String(m.id)) {
    renderMessageDetail(true);
  } else {
    updateDetailNav();
  }
}

function adjustCountsForChange(ch, oldM, newM) {
  if (!ch) return;
  if (oldM) {
    if (oldM.awaiting && !newM.awaiting && ch.awaiting_count > 0) ch.awaiting_count -= 1;
    if (!oldM.awaiting && newM.awaiting) ch.awaiting_count = (Number(ch.awaiting_count) || 0) + 1;
    if (oldM.unread && !newM.unread && ch.unread_count > 0) ch.unread_count -= 1;
    if (!oldM.unread && newM.unread) ch.unread_count = (Number(ch.unread_count) || 0) + 1;
  }
}

// onLiveUpdate は編集(Discord の PATCH 相当)を一覧・本文へ反映する。
function onLiveUpdate(cid, m) {
  if (!m || m.id == null) return;
  const ch = state.channels.find((c) => c.id === cid);
  if (cid !== state.current) {
    refreshChannelCounts();
    return;
  }
  const idx = state.messages.findIndex((x) => String(x.id) === String(m.id));
  if (idx >= 0) {
    adjustCountsForChange(ch, state.messages[idx], m);
    state.messages[idx] = m;
  } else {
    return;
  }
  renderChannelList();
  sortMessages();
  renderMessageList();
  if (state.selectedId != null && String(state.selectedId) === String(m.id)) {
    renderMessageDetail(true);
  } else {
    updateDetailNav();
  }
}

// onLiveDelete は削除を一覧から取り除き、選択中なら隣へ移る(無ければ解除)。
function onLiveDelete(cid, id, chooseNeighbor = true) {
  if (id == null) return;
  const sid = String(id);
  if (cid !== state.current) {
    refreshChannelCounts();
    return;
  }
  const idx = state.messages.findIndex((m) => String(m.id) === sid);
  if (idx < 0) return;
  const old = state.messages[idx];
  state.messages.splice(idx, 1);
  const ch = state.channels.find((c) => c.id === cid);
  if (ch) {
    if (old.unread) ch.unread_count = Math.max(0, (Number(ch.unread_count) || 0) - 1);
    if (old.awaiting) ch.awaiting_count = Math.max(0, (Number(ch.awaiting_count) || 0) - 1);
    renderChannelList();
  }
  if (state.selectedId != null && String(state.selectedId) === sid) {
    if (chooseNeighbor && state.messages.length) {
      const neighbor = state.messages[Math.min(idx, state.messages.length - 1)];
      state.selectedId = null;
      selectMessage(neighbor.id);
      return;
    }
    state.selectedId = null;
    state.detailOpen = false;
  }
  sortMessages();
  renderMessageList();
  renderMessageDetail(true);
  updateMobileView();
}

// onLiveRead は既読/未読イベントを一覧・本文・サイドバーへ反映する。
function onLiveRead(cid, data) {
  const ch = state.channels.find((c) => c.id === cid);
  if (!ch) return;
  const now = Math.floor(Date.now() / 1000) || 1;
  if (data && data.all) {
    ch.unread_count = 0;
    if (cid === state.current) {
      for (const m of state.messages) {
        if (m.unread) {
          m.unread = false;
          if (!m.read_at) m.read_at = now;
        }
      }
      sortMessages();
      renderMessageList();
      renderMessageDetail(true);
    }
    renderChannelList();
    return;
  }
  const id = data && data.id != null ? String(data.id) : '';
  if (!id) return;
  const toUnread = !!(data && data.unread === true);
  if (cid === state.current) {
    const m = findMessage(id);
    if (m) {
      if (toUnread) {
        if (!m.unread) {
          m.unread = true;
          m.read_at = 0;
          ch.unread_count = (Number(ch.unread_count) || 0) + 1;
        }
      } else if (m.unread) {
        m.unread = false;
        if (!m.read_at) m.read_at = now;
        ch.unread_count = Math.max(0, (Number(ch.unread_count) || 0) - 1);
      }
      sortMessages();
      renderMessageList();
      if (state.selectedId != null && String(state.selectedId) === id) {
        renderMessageDetail(true);
      } else {
        updateDetailNav();
      }
      renderChannelList();
      return;
    }
  }
  if (toUnread) {
    ch.unread_count = (Number(ch.unread_count) || 0) + 1;
  } else {
    ch.unread_count = Math.max(0, (Number(ch.unread_count) || 0) - 1);
  }
  renderChannelList();
}

// onLiveBulkDelete はアーカイブ(既読の一括削除)を一覧へ反映する。
function onLiveBulkDelete(cid) {
  if (cid === state.current) loadMessages();
  refreshChannelCounts();
}

function renderMessage(m) {
  const row = document.createElement('div');
  row.className = 'message-row';

  const name = m.username || 'noticord';
  const initial = escapeHtml(name.slice(0, 1).toUpperCase());
  const avatarSrc = mediaUrl(m.avatar);
  const avatar = avatarSrc
    ? `<img src="${escapeAttr(avatarSrc)}" alt="">`
    : initial;

  let embeds = [];
  if (m.embeds && m.embeds !== '[]') {
    try { embeds = JSON.parse(m.embeds) || []; } catch (_) {}
  }
  const attachments = Array.isArray(m.attachments) ? m.attachments : [];
  const text = m.content ? `<div class="text">${markdown(m.content)}</div>` : '';
  const embedHtml = embeds.map((e) => renderEmbed(e, attachments)).join('');
  const attachmentsHtml = renderAttachments(attachments);
  const componentsHtml = renderComponents(m);

  row.innerHTML = `
    <div class="avatar">${avatar}</div>
    <div class="body">
      <div class="meta">
        <span class="author">${escapeHtml(name)}</span>
        <span class="time">${fmtTime(m.created_at)}</span>
        <button type="button" class="ghost del" data-del="${m.id}" title="${escapeAttr(tr('msg.delete'))}" aria-label="${escapeAttr(tr('msg.delete'))}">${ICONS.trash}</button>
      </div>
      ${text}${embedHtml}${attachmentsHtml}${componentsHtml}
    </div>`;
  // プロキシできない・取得に失敗した avatar は、空の丸ではなくイニシャルに戻す。
  row.querySelectorAll('.avatar img').forEach((img) => {
    img.addEventListener('error', () => {
      img.replaceWith(document.createTextNode(name.slice(0, 1).toUpperCase()));
    }, { once: true });
  });
  row.querySelectorAll('.attachment-image').forEach((img) => {
    img.addEventListener('error', () => {
      const failed = img.closest('.attachment')?.querySelector('.attachment-failed');
      if (failed) failed.classList.remove('hidden');
    }, { once: true });
  });
  row.querySelector('[data-del]').onclick = async () => {
    try {
      await api('/api/messages/' + m.id, { method: 'DELETE' });
    } catch (_) {}
    if (state.current) onLiveDelete(state.current, m.id);
  };
  row.querySelectorAll('.component-btn[data-custom-id]').forEach((btn) => {
    btn.onclick = async () => {
      const customId = btn.getAttribute('data-custom-id');
      if (!customId || btn.disabled) return;
      btn.disabled = true;
      try {
        await sendComponentInteraction(m.id, customId);
      } finally {
        if (btn.isConnected) btn.disabled = false;
      }
    };
  });
  row.querySelectorAll('.component-select[data-custom-id]').forEach((sel) => {
    const customId = sel.getAttribute('data-custom-id');
    if (!customId) return;
    const wrap = sel.closest('.component-select-wrap');
    const submitBtn = wrap ? wrap.querySelector('.component-select-submit') : null;
    const selectedValues = () => Array.from(sel.selectedOptions || [])
      .map((o) => o.value)
      .filter((v) => v !== '');
    if (sel.multiple) {
      const minValues = Math.max(1, parseInt(sel.dataset.minValues || '1', 10) || 1);
      const maxValues = parseInt(sel.dataset.maxValues || '1', 10) || 1;
      const updateSubmit = () => {
        if (!submitBtn) return;
        const count = selectedValues().length;
        submitBtn.disabled = sel.disabled || count < minValues || count > maxValues;
      };
      sel.addEventListener('change', updateSubmit);
      updateSubmit();
      if (submitBtn) {
        submitBtn.addEventListener('click', async () => {
          if (submitBtn.disabled || sel.disabled) return;
          const values = selectedValues();
          if (!values.length) return;
          sel.disabled = true;
          submitBtn.disabled = true;
          const ok = await sendComponentInteraction(m.id, customId, values);
          // 成功時はメッセージが更新されるまで無効のままにして二重送信を防ぐ。
          if (!ok && sel.isConnected) {
            sel.disabled = false;
            updateSubmit();
          }
        });
      }
    } else {
      sel.addEventListener('change', async () => {
        const values = sel.value === '' ? [] : [sel.value];
        if (!values.length || sel.disabled) return;
        sel.disabled = true;
        const ok = await sendComponentInteraction(m.id, customId, values);
        if (!ok && sel.isConnected) sel.disabled = false;
      });
    }
  });
  return row;
}

async function sendComponentInteraction(messageId, customId, values) {
  try {
    const payload = { custom_id: customId };
    if (Array.isArray(values) && values.length) payload.values = values;
    const res = await api('/api/messages/' + messageId + '/interact', {
      method: 'POST', body: JSON.stringify(payload),
    });
    if (!res.ok) {
      let body = {};
      try { body = await res.json(); } catch (_) {}
      if (res.status === 503 && body.error === 'bot_not_connected') toast(tr('msg.bot_disconnected'));
      else toast(tr('msg.interact_failed'));
      return false;
    }
    return true;
  } catch (_) {
    toast(tr('msg.interact_failed'));
    return false;
  }
}

function parseComponents(raw) {
  if (!raw) return [];
  let arr = raw;
  if (typeof raw === 'string') {
    try { arr = JSON.parse(raw); } catch (_) { return []; }
  }
  return Array.isArray(arr) ? arr : [];
}

function renderComponents(m) {
  const rows = parseComponents(m.components);
  if (!rows.length) return '';
  let html = '';
  for (const row of rows) {
    if (!row || row.type !== 1 || !Array.isArray(row.components)) continue;
    const btns = row.components.map((c) => {
      if (!c || typeof c !== 'object') return '';
      if (c.type === 3) {
        const cid = typeof c.custom_id === 'string' ? c.custom_id : '';
        if (!cid) return '';
        const options = Array.isArray(c.options) ? c.options.filter((o) =>
          o && typeof o === 'object' && typeof o.value === 'string' && o.value !== '') : [];
        if (!options.length) return '';
        const placeholderRaw = typeof c.placeholder === 'string' && c.placeholder
          ? c.placeholder : tr('component.select_placeholder');
        const placeholder = escapeHtml(placeholderRaw);
        const minValues = Number.isInteger(c.min_values) ? c.min_values : 1;
        const maxValues = Number.isInteger(c.max_values) ? c.max_values : 1;
        const multiple = maxValues > 1;
        const disabled = c.disabled ? ' disabled' : '';
        const optsHtml = options.map((o) => {
          const value = o.value;
          const labelRaw = typeof o.label === 'string' && o.label ? o.label : value;
          const descRaw = typeof o.description === 'string' && o.description ? o.description : '';
          const text = escapeHtml(labelRaw) + (descRaw ? ` — ${escapeHtml(descRaw)}` : '');
          return `<option value="${escapeAttr(value)}">${text}</option>`;
        }).join('');
        const placeholderOpt = multiple ? '' : `<option value="" disabled selected>${placeholder}</option>`;
        const label = multiple ? `<div class="component-select-placeholder">${placeholder}</div>` : '';
        const submit = multiple
          ? `<button type="button" class="component-btn primary component-select-submit"${disabled}>${escapeHtml(tr('component.select_submit'))}</button>`
          : '';
        return `<div class="component-select-wrap" data-select-wrap="${escapeAttr(cid)}">${label}`
          + `<select class="component-select" data-custom-id="${escapeAttr(cid)}" `
          + `data-min-values="${minValues}" data-max-values="${maxValues}" `
          + `aria-label="${escapeAttr(placeholderRaw)}"${multiple ? ' multiple' : ''}${disabled}>`
          + `${placeholderOpt}${optsHtml}</select>${submit}</div>`;
      }
      if (c.type !== 2) return '';
      const label = escapeHtml(c.label || 'Button');
      const disabled = c.disabled ? ' disabled' : '';
      if (c.style === 5) {
        if (!safeUrl(c.url)) return '';
        return `<a class="component-btn link" href="${escapeAttr(c.url)}" target="_blank" rel="noopener">${label}</a>`;
      }
      const cls = { 1: 'primary', 2: 'secondary', 3: 'success', 4: 'danger' }[c.style] || 'secondary';
      const cid = typeof c.custom_id === 'string' ? c.custom_id : '';
      if (!cid) return '';
      return `<button type="button" class="component-btn ${cls}" data-custom-id="${escapeAttr(cid)}"${disabled}>${label}</button>`;
    }).join('');
    if (btns) html += `<div class="component-row">${btns}</div>`;
  }
  return html ? `<div class="components">${html}</div>` : '';
}

function renderAttachments(attachments) {
  if (!Array.isArray(attachments)) return '';
  const out = attachments.map((a) => {
    if (!a || typeof a !== 'object') return '';
    const name = typeof a.filename === 'string' && a.filename ? a.filename : 'image';
    const description = typeof a.description === 'string' && a.description ? ` — ${a.description}` : '';
    const caption = `${escapeHtml(name)}${escapeHtml(description)}${a.size != null ? ` (${escapeHtml(formatBytes(a.size))})` : ''}`;
    const url = attachmentUrl(a);
    if (!url) return `<div class="attachment-fallback">${caption}</div>`;
    return `<figure class="attachment"><a href="${escapeAttr(url)}" target="_blank" rel="noopener"><img class="attachment-image" loading="lazy" src="${escapeAttr(url)}" alt="${escapeAttr(name)}"></a><figcaption>${caption}<span class="attachment-failed hidden"> (image failed to load)</span></figcaption></figure>`;
  }).join('');
  return out ? `<div class="attachments">${out}</div>` : '';
}

// embed を Discord 風カードにレンダリング
function renderEmbed(e, attachments = []) {
  if (!e || typeof e !== 'object') return '';
  const color = typeof e.color === 'number' && e.color > 0
    ? '#' + e.color.toString(16).padStart(6, '0') : '#C4BBA9';
  let inner = '';

  if (e.author && e.author.name) {
    const iconSrc = mediaUrl(e.author.icon_url);
    const icon = iconSrc
      ? `<img class="embed-author-icon" src="${escapeAttr(iconSrc)}" alt="">` : '';
    const name = escapeHtml(e.author.name);
    inner += `<div class="embed-author">${icon}${
      safeUrl(e.author.url) ? `<a href="${escapeAttr(e.author.url)}" target="_blank" rel="noopener">${name}</a>` : name
    }</div>`;
  }
  if (e.title) {
    const t = markdownInline(e.title);
    inner += `<div class="embed-title">${
      safeUrl(e.url) ? `<a href="${escapeAttr(e.url)}" target="_blank" rel="noopener">${t}</a>` : t
    }</div>`;
  }
  if (e.description) inner += `<div class="embed-desc">${markdown(e.description)}</div>`;

  if (Array.isArray(e.fields) && e.fields.length) {
    const fields = e.fields.map((f) => `
      <div class="embed-field${f.inline ? ' inline' : ''}">
        <div class="embed-field-name">${markdownInline(f.name || '')}</div>
        <div class="embed-field-value">${markdown(f.value || '')}</div>
      </div>`).join('');
    inner += `<div class="embed-fields">${fields}</div>`;
  }
  const image = e.image && imageUrl(e.image.url, attachments);
  if (image) {
    inner += `<a href="${escapeAttr(image)}" target="_blank" rel="noopener"><img class="embed-image" loading="lazy" src="${escapeAttr(image)}" alt=""></a>`;
  }
  let thumb = '';
  const thumbnail = e.thumbnail && imageUrl(e.thumbnail.url, attachments);
  if (thumbnail) {
    thumb = `<img class="embed-thumb" loading="lazy" src="${escapeAttr(thumbnail)}" alt="">`;
  }
  if ((e.footer && e.footer.text) || e.timestamp) {
    const iconSrc = e.footer && mediaUrl(e.footer.icon_url);
    const icon = iconSrc
      ? `<img class="embed-footer-icon" src="${escapeAttr(iconSrc)}" alt="">` : '';
    const txt = e.footer && e.footer.text ? escapeHtml(e.footer.text) : '';
    const ts = e.timestamp ? `<span class="embed-ts">${escapeHtml(fmtIso(e.timestamp))}</span>` : '';
    const sep = txt && ts ? ' • ' : '';
    inner += `<div class="embed-footer">${icon}<span>${txt}${sep}</span>${ts}</div>`;
  }
  const body = thumb
    ? `<div class="embed-grid"><div class="embed-main">${inner}</div>${thumb}</div>` : inner;
  return `<div class="embed" style="--embed-color:${color}">${body}</div>`;
}

// ---- チャンネル設定モーダル ----
async function openSettings(channelId) {
  const id = channelId || state.current;
  if (!id) { toast(tr('settings.no_channel')); return; }
  if (id !== state.current) {
    // メニューから開いたチャンネルを選択し、保存/削除/Webhook がその設定を触るようにする。
    await selectChannel(id);
    $('app').classList.remove('drawer-open');
  }
  const ch = state.channels.find((c) => c.id === id);
  if (!ch) return;
  $('setTitle').textContent = tr('settings.heading', { name: ch.name });
  $('setName').value = ch.name;
  $('setTopic').value = ch.topic || '';
  // 所属グループの選択肢を組み立てる(先頭は「グループなし」)。
  const sel = $('setGroup');
  const groups = state.groups.slice().sort((a, b) => a.position - b.position);
  sel.innerHTML = `<option value="">${escapeHtml(tr('group.none'))}</option>` +
    groups.map((g) => `<option value="${escapeAttr(g.id)}">${escapeHtml(g.name)}</option>`).join('');
  sel.value = ch.group_id || '';
  // チャンネル別通知設定。
  $('setNotify').checked = ch.notify;
  $('setSound').checked = ch.sound;
  $('setBadge').checked = ch.badge;
  await loadWebhooks();
  openModal('settingsModal');
}

async function saveChannel() {
  const res = await api('/api/channels/' + state.current, { method: 'PATCH', body: JSON.stringify({
    name: $('setName').value, topic: $('setTopic').value,
    group_id: $('setGroup').value,
    notify: $('setNotify').checked, sound: $('setSound').checked, badge: $('setBadge').checked,
  }) });
  if (!res.ok) { toast(tr('toast.save_failed')); return; }
  closeModals();
  await loadChannels(state.current);
  toast(tr('toast.saved'));
}

async function deleteChannel() {
  const ch = state.channels.find((c) => c.id === state.current);
  if (!confirm(tr('confirm.delete_channel', { name: ch ? ch.name : '' }))) return;
  const res = await api('/api/channels/' + state.current, { method: 'DELETE' });
  if (!res.ok) { const e = await res.json(); toast(e.error || tr('toast.delete_failed')); return; }
  closeModals();
  state.current = null;
  await loadChannels();
  toast(tr('toast.channel_deleted'));
}

async function loadWebhooks() {
  const list = await (await api(`/api/channels/${state.current}/webhooks`)).json();
  const el = $('webhookList');
  el.innerHTML = '';
  if (!list.length) { el.innerHTML = `<p class="muted">${escapeHtml(tr('webhook.none'))}</p>`; return; }
  for (const t of list) {
    const used = t.last_used_at ? tr('webhook.last_used', { time: fmtTime(t.last_used_at) }) : tr('webhook.unused');
    const div = document.createElement('div');
    div.className = 'wh';
    div.innerHTML = `
      <div class="row"><strong class="grow">${escapeHtml(t.name || tr('webhook.noname'))}</strong>
        <button class="danger" data-del="${t.id}">${escapeHtml(tr('common.delete'))}</button></div>
      <div class="url">${escapeHtml(t.url)}</div>
      <div class="row"><button class="secondary" data-copy>${escapeHtml(tr('common.copy'))}</button>
        <span class="muted">${escapeHtml(used)}</span></div>`;
    div.querySelector('[data-copy]').onclick = () => copyText(t.url);
    div.querySelector('[data-del]').onclick = async () => {
      if (!confirm(tr('confirm.delete_webhook'))) return;
      await api('/api/tokens/' + t.id, { method: 'DELETE' });
      await loadWebhooks();
    };
    el.appendChild(div);
  }
}

async function createWebhook() {
  await api(`/api/channels/${state.current}/webhooks`, { method: 'POST', body: JSON.stringify({
    name: $('newWebhookName').value.trim(),
  }) });
  $('newWebhookName').value = '';
  await loadWebhooks();
  toast(tr('toast.webhook_created'));
}

async function clearMessages() {
  if (!confirm(tr('confirm.clear_history'))) return;
  await api(`/api/channels/${state.current}/messages/clear`, { method: 'POST' });
  closeModals();
  await loadMessages();
}

// ---- モーダル ----
let modalReturnFocus = null;

function visibleModalBg() {
  return Array.from(document.querySelectorAll('.modal-bg'))
    .find((bg) => !bg.classList.contains('hidden')) || null;
}

function modalFocusable(root) {
  return Array.from(root.querySelectorAll(
    'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
  )).filter((el) => el.getClientRects().length > 0);
}

function openModal(id) {
  const el = $(id);
  if (!el) return;
  if (!visibleModalBg()) modalReturnFocus = document.activeElement;
  el.classList.remove('hidden');
  const target = el.querySelector('[data-autofocus]') || modalFocusable(el)[0];
  if (target) setTimeout(() => { if (!el.classList.contains('hidden')) target.focus(); }, 0);
}

function closeModals() {
  const open = Array.from(document.querySelectorAll('.modal-bg'))
    .filter((bg) => !bg.classList.contains('hidden'));
  if (!open.length) return;
  for (const bg of open) bg.classList.add('hidden');
  hideBotTokenOnce();
  const back = modalReturnFocus;
  modalReturnFocus = null;
  if (back && document.contains(back) && typeof back.focus === 'function') {
    try { back.focus(); } catch (_) {}
  }
}

function trapModalFocus(e) {
  if (e.key !== 'Tab') return;
  const bg = visibleModalBg();
  if (!bg) return;
  const root = bg.querySelector('.modal, .sheet') || bg;
  const items = modalFocusable(root);
  if (!items.length) { e.preventDefault(); return; }
  const first = items[0];
  const last = items[items.length - 1];
  const active = document.activeElement;
  if (!root.contains(active)) {
    e.preventDefault();
    (e.shiftKey ? last : first).focus();
  } else if (e.shiftKey && active === first) {
    e.preventDefault();
    last.focus();
  } else if (!e.shiftKey && active === last) {
    e.preventDefault();
    first.focus();
  }
}

// ---- SSE(開いている画面へのリアルタイム配信) ----
// 全チャンネルのイベントを1本で受け、現在のチャンネルは即描画、他は未読バッジを増やす。
function connectSSE() {
  if (!('EventSource' in window)) return; // 非対応環境は従来通り(タップ/リロードで更新)
  if (state.es) { state.es.close(); state.es = null; }

  const es = new EventSource('/api/events', { withCredentials: true });
  state.es = es;

  es.addEventListener('ready', () => sseLog('open'));

  es.addEventListener('message', (e) => {
    let ev;
    try { ev = JSON.parse(e.data); } catch (_) { return; }
    if (!ev || !ev.channel_id) return;
    const m = ev.data;
    sseLog('message', ev.type, ev.channel_id);
    if (ev.type === 'read') {
      onLiveRead(ev.channel_id, m || {});
      return;
    }
    if (ev.type === 'modal') {
      openInteractionModal(m);
      return;
    }
    if (!m) return;
    if (ev.type === 'update') {
      onLiveUpdate(ev.channel_id, m);
      return;
    }
    if (ev.type === 'delete') {
      if (m && m.bulk) onLiveBulkDelete(ev.channel_id);
      else onLiveDelete(ev.channel_id, m && m.id);
      return;
    }
    if (ev.type !== 'message') return;
    onLiveMessage(ev.channel_id, m);
    if (ev.channel_id === state.current && !document.hidden) {
      dismissChannelNotifications(ev.channel_id);
      api('/api/channels/' + encodeURIComponent(ev.channel_id) + '/dismiss', { method: 'POST' }).catch(() => {});
    }
    // 新着フィードバック(音 + バイブ)。チャンネル別の通知音設定に従う。
    const ch = state.channels.find((c) => c.id === ev.channel_id);
    if (!ch || ch.sound) notifyFeedback();
  });

  // 認証切れ等で切断されたら EventSource が自動再接続する。
  // ただし 401 は再接続が無限ループになり得るので、その時はログイン画面へ。
  es.onerror = () => {
    sseLog('error', es.readyState);
    if (es.readyState === EventSource.CLOSED) {
      // サーバーが接続を閉じた(認証切れの可能性)。状態を確認して必要なら再ログイン。
      fetch('/api/me', { credentials: 'same-origin' })
        .then((r) => r.json())
        .then((me) => { if (me.auth_required && !me.authed) showLogin(); })
        .catch(() => {});
    }
    // それ以外(transient)はブラウザが自動再接続するので何もしない。
  };
}

function disconnectSSE() {
  if (state.es) { state.es.close(); state.es = null; sseLog('closed'); }
}

// sseLog はデバッグ用。?debug=1 か localStorage.debug=1 のとき console に出す。
function sseLog(...args) {
  if (state.debug) console.log('[sse]', ...args);
}

// ---- 通知音・バイブ(画面を開いているときの新着フィードバック) ----
// 設計方針: 「気づける最小限・集中の邪魔にならない」。控えめな合成チャイムを
// Web Audio API でブラウザ内生成(音源ファイル不要=軽量)。OS 通知とは独立。
let audioCtx = null;

// ブラウザの自動再生ポリシー対策: 最初のユーザー操作で AudioContext を起こす。
function unlockAudio() {
  try {
    if (!audioCtx) {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (AC) audioCtx = new AC();
    }
    if (audioCtx && audioCtx.state === 'suspended') audioCtx.resume();
  } catch (_) { /* 非対応環境は黙ってスキップ */ }
}

// playChime は2音(高→低)の控えめなベル風チャイムを鳴らす。
function playChime() {
  if (!audioCtx) return;
  try {
    const now = audioCtx.currentTime;
    // ソ→ミ(E5→…) 程度の優しい2音。音量は控えめ(0.12)。
    [[880, 0], [660, 0.12]].forEach(([freq, delay]) => {
      const osc = audioCtx.createOscillator();
      const gain = audioCtx.createGain();
      osc.type = 'sine';
      osc.frequency.value = freq;
      const t = now + delay;
      gain.gain.setValueAtTime(0.0001, t);
      gain.gain.exponentialRampToValueAtTime(0.12, t + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.25);
      osc.connect(gain).connect(audioCtx.destination);
      osc.start(t);
      osc.stop(t + 0.3);
    });
  } catch (_) { /* 鳴らせなくても致命的でない */ }
}

// notifyFeedback は新着時のフィードバック(音 + バイブ)をまとめて出す。
function notifyFeedback() {
  if (!state.sound) return;
  playChime();
  // Android Chrome 等は短いバイブ。iOS Safari は Vibration API 非対応のため無反応。
  if (navigator.vibrate) {
    try { navigator.vibrate(80); } catch (_) {}
  }
}

function applySoundUI() {
  const sw = $('soundToggle');
  if (sw) sw.checked = state.sound;
}

function toggleSound() {
  state.sound = !state.sound;
  try { localStorage.setItem('sound', state.sound ? '1' : '0'); } catch (_) {}
  applySoundUI();
  if (state.sound) { unlockAudio(); playChime(); } // ON にした瞬間に確認音
}

// nextRedirectPath はログイン後に戻る同一オリジンのパス(?next=)を返す。
// オープンリダイレクトを避けるため、"/" で始まる相対パスだけを許可する。
function nextRedirectPath() {
  let next;
  try { next = new URL(location.href).searchParams.get('next'); } catch (_) { return ''; }
  if (!next || next[0] !== '/' || next.startsWith('//') || next.indexOf('\\') >= 0) return '';
  return next;
}

// ---- 一覧/本文の高さ調整(幅 >= 760px) ----
const SPLIT_STORAGE_KEY = 'mailboxSplitPercent';
const SPLIT_MIN = 15;
const SPLIT_MAX = 85;
const SPLIT_DEFAULT = 50;
let splitPercent = SPLIT_DEFAULT;
try {
  const saved = parseFloat(localStorage.getItem(SPLIT_STORAGE_KEY));
  if (Number.isFinite(saved)) splitPercent = Math.min(SPLIT_MAX, Math.max(SPLIT_MIN, saved));
} catch (_) {}

function applyMailboxSplit(pct, persist) {
  splitPercent = Math.min(SPLIT_MAX, Math.max(SPLIT_MIN, Number(pct)));
  const mb = $('mailbox');
  const sep = $('mailboxSplitter');
  if (mb) mb.style.setProperty('--split', splitPercent + '%');
  if (sep) sep.setAttribute('aria-valuenow', String(Math.round(splitPercent)));
  if (persist) {
    try { localStorage.setItem(SPLIT_STORAGE_KEY, String(Math.round(splitPercent))); } catch (_) {}
  }
}

function wireMailboxSplitter() {
  const sep = $('mailboxSplitter');
  const mb = $('mailbox');
  if (!sep || !mb) return;
  applyMailboxSplit(splitPercent, false);
  let dragging = false;
  let pointerId = null;
  const updateFromY = (clientY) => {
    const rect = mb.getBoundingClientRect();
    if (rect.height <= 0) return;
    applyMailboxSplit(((clientY - rect.top) / rect.height) * 100, false);
  };
  sep.addEventListener('pointerdown', (e) => {
    if (e.button !== undefined && e.button !== 0) return;
    dragging = true;
    pointerId = e.pointerId;
    sep.classList.add('dragging');
    try { sep.setPointerCapture(e.pointerId); } catch (_) {}
    e.preventDefault();
  });
  sep.addEventListener('pointermove', (e) => {
    if (!dragging || e.pointerId !== pointerId) return;
    updateFromY(e.clientY);
  });
  const endDrag = (e) => {
    if (!dragging || (e && e.pointerId !== pointerId)) return;
    dragging = false;
    pointerId = null;
    sep.classList.remove('dragging');
    if (e) {
      try { if (sep.hasPointerCapture && sep.hasPointerCapture(e.pointerId)) sep.releasePointerCapture(e.pointerId); } catch (_) {}
    }
    applyMailboxSplit(splitPercent, true);
  };
  sep.addEventListener('pointerup', endDrag);
  sep.addEventListener('pointercancel', endDrag);
  sep.addEventListener('dblclick', (e) => {
    e.preventDefault();
    applyMailboxSplit(SPLIT_DEFAULT, true);
  });
  sep.addEventListener('keydown', (e) => {
    const step = e.shiftKey ? 10 : 5;
    if (e.key === 'ArrowUp') { e.preventDefault(); applyMailboxSplit(splitPercent - step, true); }
    else if (e.key === 'ArrowDown') { e.preventDefault(); applyMailboxSplit(splitPercent + step, true); }
    else if (e.key === 'Home') { e.preventDefault(); applyMailboxSplit(SPLIT_MIN, true); }
    else if (e.key === 'End') { e.preventDefault(); applyMailboxSplit(SPLIT_MAX, true); }
  });
}

// ---- 初期化 ----
async function init() {
  const me = await (await fetch('/api/me', { credentials: 'same-origin' })).json();
  applyI18n(me.lang);   // 静的 DOM を訳す。ログイン画面表示より前に確定させる。
  updatePasswordToggle();
  applySoundUI();       // wire() 時点では言語未確定なので、ここで訳語の title に直す。
  state.authRequired = me.auth_required;
  state.username = me.username || '';
  state.passkeyAvailable = !!me.passkey_available;
  updateAccountUi();
  updatePasskeyUi();
  if (me.auth_required && !me.authed) { showLogin(); return; }
  showApp();
  if (me.auth_required) $('logoutBtn').classList.remove('hidden');

  // ログインを挟んだアプリ認証などの戻り先(?next=)へ移動する。
  const next = nextRedirectPath();
  if (next) { location.replace(next); return; }

  await refreshNotifStatus();
  // URL の ?c=&m= を初期選択に
  const params = new URL(location.href).searchParams;
  await loadChannels(params.get('c') || null, params.get('m') || null);
  connectSSE(); // 開いている画面へのリアルタイム配信を開始
  if (!state.relTimer) state.relTimer = setInterval(tickRelativeTimestamps, 30000); // <t:..:R> を更新し続ける
}

function wire() {
  $('detailBackBtn').onclick = backToList;
  $('prevMsgBtn').onclick = () => selectNeighbor(-1);
  $('nextMsgBtn').onclick = () => selectNeighbor(1);
  $('loginForm').addEventListener('submit', login);
  $('togglePasswordBtn').onclick = togglePasswordVisibility;
  $('passkeyLoginBtn').onclick = loginWithPasskey;
  $('logoutBtn').onclick = logout;
  $('appSettingsBtn').onclick = () => openAppSettings('security');
  wireSettingsTabs();
  $('addPasskeyBtn').onclick = addPasskey;
  $('createBotBtn').onclick = createBot;
  $('newBotName').addEventListener('keydown', (e) => { if (e.key === 'Enter') createBot(); });

  $('enableBtn').onclick = enableNotifications;
  $('disableBtn').onclick = disableNotifications;
  $('testBtn').onclick = testPush;
  $('soundToggle').onchange = toggleSound;
  applySoundUI();

  // 自動再生ポリシー対策: 最初のユーザー操作で AudioContext を起こす(一度だけ)。
  const unlockOnce = () => { unlockAudio(); document.removeEventListener('pointerdown', unlockOnce); document.removeEventListener('keydown', unlockOnce); };
  document.addEventListener('pointerdown', unlockOnce);
  document.addEventListener('keydown', unlockOnce);

  $('addChannelBtn').onclick = () => openModal('addChannelModal');
  $('addGroupBtn').onclick = addGroup;
  $('createChannelBtn').onclick = createChannel;
  $('newChannelName').addEventListener('keydown', (e) => { if (e.key === 'Enter') createChannel(); });

  $('saveChannelBtn').onclick = saveChannel;
  $('deleteChannelBtn').onclick = deleteChannel;
  $('createWebhookBtn').onclick = createWebhook;
  $('newWebhookName').addEventListener('keydown', (e) => { if (e.key === 'Enter') createWebhook(); });
  $('clearMessagesBtn').onclick = clearMessages;

  $('menuBtn').onclick = () => $('app').classList.toggle('drawer-open');
  document.addEventListener('pointermove', moveLongPress);
  document.addEventListener('pointerup', endLongPress);
  document.addEventListener('pointercancel', endLongPress);
  wireChannelContextMenu();
  wireMessageContextMenu();
  wireMailboxSplitter();
  // 背面スクリム(右側の余白)タップ: チャンネルは切り替えず閉じるだけ
  $('drawerScrim').onclick = () => $('app').classList.remove('drawer-open');

  document.querySelectorAll('[data-close-modal]').forEach((b) => { b.onclick = closeModals; });
  $('interactionModalSubmit').addEventListener('click', submitInteractionModal);
  document.querySelectorAll('.modal-bg').forEach((bg) => {
    bg.addEventListener('click', (e) => { if (e.target === bg) closeModals(); });
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      closeChannelMenu(false);
      closeMessageMenu(false);
      closeModals();
      $('app').classList.remove('drawer-open');
      return;
    }
    trapModalFocus(e);
  });

  // 通知クリックで開いたとき: チャンネル切替 + 履歴更新
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.addEventListener('message', (e) => {
      const data = e.data || {};
      if (data.type === 'navigate' && data.channel) {
        loadChannels(data.channel, data.message || null);
      } else if (data === 'refresh' || data.type === 'refresh') {
        loadMessages();
      }
    });
  }
}

wire();
init();

// ---- モーダル（Bot からの質問フォーム） ----
// SSE の modal イベントで届いた定義からフォームを組み立てて表示する。
// 送信時は値だけをサーバーへ送り、components の組み立てはサーバーに任せる。
let modalInteractionId = null;

function openInteractionModal(data) {
  const modal = data && data.modal;
  if (!modal) return;
  modalInteractionId = data.interaction_id || null;
  $('interactionModalTitle').textContent = modal.title || '';
  const box = $('interactionModalFields');
  box.innerHTML = '';
  (modal.components || []).forEach((row) => {
    (row.components || []).forEach((c) => {
      const field = document.createElement('div');
      field.className = 'field';
      const label = document.createElement('label');
      label.textContent = c.label || c.custom_id || '';
      field.appendChild(label);
      let input;
      if (c.type === 3) {
        input = document.createElement('select');
        (c.options || []).forEach((o) => {
          const opt = document.createElement('option');
          opt.value = o.value;
          opt.textContent = o.label;
          input.appendChild(opt);
        });
        if (c.value) input.value = c.value;
      } else if (c.style === 2) {
        input = document.createElement('textarea');
        input.rows = 4;
      } else {
        input = document.createElement('input');
      }
      input.classList.add('modal-input');
      input.dataset.customId = c.custom_id || '';
      if (c.placeholder) input.placeholder = c.placeholder;
      if (c.value && c.type !== 3) input.value = c.value;
      if (c.required) input.required = true;
      if (c.max_length) input.maxLength = c.max_length;
      if (c.min_length) input.minLength = c.min_length;
      field.appendChild(input);
      box.appendChild(field);
    });
  });
  const err = $('interactionModalError');
  err.textContent = '';
  err.classList.add('hidden');
  openModal('interactionModal');
}

function showInteractionModalError(message) {
  const err = $('interactionModalError');
  err.textContent = message;
  err.classList.remove('hidden');
}

async function submitInteractionModal() {
  const id = modalInteractionId;
  if (!id) return;
  const values = {};
  let missing = false;
  $('interactionModalFields').querySelectorAll('.modal-input').forEach((input) => {
    const v = input.value || '';
    if (input.required && !v) missing = true;
    values[input.dataset.customId] = v;
  });
  if (missing) {
    showInteractionModalError(tr('msg.modal_required'));
    return;
  }
  const btn = $('interactionModalSubmit');
  btn.disabled = true;
  try {
    const res = await api('/api/interactions/' + encodeURIComponent(id) + '/submit', {
      method: 'POST', body: JSON.stringify({ values }),
    });
    if (res.ok) {
      modalInteractionId = null;
      closeModals();
      return;
    }
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (res.status === 410 || body.error === 'interaction_expired') {
      modalInteractionId = null;
      closeModals();
      toast(tr('msg.modal_expired'));
    } else if (res.status === 409 || body.error === 'interaction_not_modal') {
      modalInteractionId = null;
      closeModals();
      toast(tr('msg.modal_already'));
    } else if (body.error === 'missing_required') {
      showInteractionModalError(tr('msg.modal_required'));
    } else if (body.error === 'value_too_long' || body.error === 'value_too_short') {
      showInteractionModalError(tr('msg.modal_failed'));
    } else {
      showInteractionModalError(tr('msg.modal_failed'));
    }
  } catch (_) {
    showInteractionModalError(tr('msg.modal_failed'));
  } finally {
    btn.disabled = false;
  }
}
