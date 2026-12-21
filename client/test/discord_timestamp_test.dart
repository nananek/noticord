import 'package:flutter_test/flutter_test.dart';
import 'package:noticord_client/src/ui/discord_timestamp.dart';

void main() {
  // 2026-12-21 13:00:00 UTC = 22:00:00 JST. The VM and CI run in UTC or
  // JST depending on the host, so expectations are built from the local
  // DateTime of the same instant instead of fixed strings.
  final instant = DateTime.fromMillisecondsSinceEpoch(1797920400 * 1000);
  String two(int v) => v.toString().padLeft(2, '0');
  final fExpected =
      '${instant.year}年${instant.month}月${instant.day}日 ${two(instant.hour)}:${two(instant.minute)}';

  test('default style renders full date time', () {
    expect(renderDiscordTimestamps('<t:1797920400>'), fExpected);
    expect(renderDiscordTimestamps('<t:1797920400:f>'), fExpected);
  });

  test('time and date styles', () {
    expect(
      renderDiscordTimestamps('<t:1797920400:t>'),
      '${two(instant.hour)}:${two(instant.minute)}',
    );
    expect(
      renderDiscordTimestamps('<t:1797920400:T>'),
      '${two(instant.hour)}:${two(instant.minute)}:${two(instant.second)}',
    );
    expect(
      renderDiscordTimestamps('<t:1797920400:d>'),
      '${instant.year}/${two(instant.month)}/${two(instant.day)}',
    );
  });

  test('relative style', () {
    final now = DateTime.fromMillisecondsSinceEpoch(1797920400 * 1000);
    expect(renderDiscordTimestamps('<t:1797920700:R>', now: now), '5分後');
    expect(renderDiscordTimestamps('<t:1797916800:R>', now: now), '1時間前');
    expect(renderDiscordTimestamps('<t:1798006800:R>', now: now), '明日');
  });

  test('embedded in text and invalid values stay untouched', () {
    expect(
      renderDiscordTimestamps('期限: <t:1797920400:R> まで'),
      startsWith('期限: '),
    );
    expect(renderDiscordTimestamps('<t:abc>'), '<t:abc>');
    expect(renderDiscordTimestamps('通常の文'), '通常の文');
  });
}
