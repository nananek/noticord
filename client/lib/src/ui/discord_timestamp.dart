/// Discord のタイムスタンプ記法 `<t:unix>` と `<t:unix:style>` を、
/// 日本語の日時表記へ置き換えます。Web フロントエンドの
/// `fmtDiscordTs`（web/static/app.js）と同じスタイル対応です。
///
/// スタイル: t=時刻（短）、T=時刻（秒まで）、d=日付（短）、D=日付（長）、
/// f=日時（既定）、F=日時（曜日付き）、R=相対表記。
String renderDiscordTimestamps(String text, {DateTime? now}) {
  return text.replaceAllMapped(RegExp(r'<t:(\d{1,15})(?::([tTdDfFR]))?>'), (
    match,
  ) {
    final unix = int.tryParse(match.group(1)!);
    if (unix == null) return match.group(0)!;
    return formatDiscordTimestamp(unix, match.group(2), now: now);
  });
}

String formatDiscordTimestamp(int unixSeconds, String? style, {DateTime? now}) {
  final date = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  String two(int value) => value.toString().padLeft(2, '0');
  final time = '${two(date.hour)}:${two(date.minute)}';
  final dateShort = '${date.year}/${two(date.month)}/${two(date.day)}';
  final dateLong = '${date.year}年${date.month}月${date.day}日';
  switch (style) {
    case 't':
      return time;
    case 'T':
      return '$time:${two(date.second)}';
    case 'd':
      return dateShort;
    case 'D':
      return dateLong;
    case 'F':
      const weekdays = ['月', '火', '水', '木', '金', '土', '日'];
      return '$dateLong（${weekdays[date.weekday - 1]}） $time';
    case 'R':
      return _relative(date, now ?? DateTime.now());
    case 'f':
    default:
      return '$dateLong $time';
  }
}

String _relative(DateTime date, DateTime now) {
  final diffSec = date.difference(now).inSeconds;
  final future = diffSec >= 0;
  final absSec = diffSec.abs();
  const day = 86400;
  const week = 604800;
  const month = 2592000;
  const year = 31536000;
  String phrase(int value, String unit, String special) {
    if (value == 1 && special.isNotEmpty) {
      return special;
    }
    return future ? '$value$unit後' : '$value$unit前';
  }

  if (absSec >= year) {
    return phrase(absSec ~/ year, '年', future ? '来年' : '昨年');
  }
  if (absSec >= month) {
    return phrase(absSec ~/ month, 'か月', future ? '来月' : '先月');
  }
  if (absSec >= week) {
    return phrase(absSec ~/ week, '週間', future ? '来週' : '先週');
  }
  if (absSec >= day) {
    return phrase(absSec ~/ day, '日', future ? '明日' : '昨日');
  }
  if (absSec >= 3600) {
    return phrase(absSec ~/ 3600, '時間', '');
  }
  if (absSec >= 60) {
    return phrase(absSec ~/ 60, '分', '');
  }
  return phrase(absSec, '秒', '');
}
