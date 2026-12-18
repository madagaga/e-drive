import 'package:edrive/features/pairing/pairing_link.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

void main() {
  group('QR parsing', () {
    test('reads the instance and the code', () {
      final link = PairingLink.tryParseQr(validQr)!;
      expect(link.baseUrl, Uri.parse('http://nas.local:8080'));
      expect(link.code, validCode);
      expect(link.host, 'nas.local:8080');
    });

    test(
      'decodes a URL-encoded https instance with a path and drops the trailing slash',
      () {
        final link = PairingLink.tryParseQr(
          'edrive://pair?u=${Uri.encodeComponent('https://example.org/drive/')}&c=$validCode',
        )!;
        expect(link.baseUrl.toString(), 'https://example.org/drive');
        expect(link.host, 'example.org');
      },
    );

    test('tolerates surrounding whitespace and a lower-case code', () {
      final link = PairingLink.tryParseQr(
        '  edrive://pair?u=https%3A%2F%2Fa.example&c=${validCode.toLowerCase()}\n',
      )!;
      expect(link.code, validCode);
    });

    for (final bad in <String, String>{
      'empty': '',
      'plain text': 'hello world',
      'a web URL':
          'https://example.org/?u=https%3A%2F%2Fa.example&c=$validCode',
      'wrong scheme': 'edrive-x://pair?u=https%3A%2F%2Fa.example&c=$validCode',
      'wrong host': 'edrive://other?u=https%3A%2F%2Fa.example&c=$validCode',
      'no instance': 'edrive://pair?c=$validCode',
      'no code': 'edrive://pair?u=https%3A%2F%2Fa.example',
      'empty code': 'edrive://pair?u=https%3A%2F%2Fa.example&c=',
      'short code': 'edrive://pair?u=https%3A%2F%2Fa.example&c=ABC',
      'code with symbols':
          'edrive://pair?u=https%3A%2F%2Fa.example&c=${validCode.substring(1)}!',
      'code with 0 1 8 9':
          'edrive://pair?u=https%3A%2F%2Fa.example&c=${validCode.substring(2)}0189',
      'file instance':
          'edrive://pair?u=file%3A%2F%2F%2Fetc%2Fpasswd&c=$validCode',
      'javascript instance':
          'edrive://pair?u=javascript%3Aalert(1)&c=$validCode',
      'instance without scheme':
          'edrive://pair?u=nas.local%3A8080&c=$validCode',
      'instance with credentials':
          'edrive://pair?u=https%3A%2F%2Fuser%3Apw%40a.example&c=$validCode',
      'instance without host': 'edrive://pair?u=https%3A%2F%2F&c=$validCode',
    }.entries) {
      test(
        'rejects ${bad.key}',
        () => expect(PairingLink.tryParseQr(bad.value), isNull),
      );
    }

    test('toString never prints the code', () {
      expect(
        PairingLink.tryParseQr(validQr).toString(),
        isNot(contains(validCode)),
      );
    });
  });

  group('manual entry', () {
    test('a LAN address defaults to http', () {
      expect(
        PairingLink.tryParseManual(
          '192.168.1.20:8080',
          validCode,
        )!.baseUrl.toString(),
        'http://192.168.1.20:8080',
      );
      expect(
        PairingLink.tryParseManual('nas.local', validCode)!.baseUrl.toString(),
        'http://nas.local',
      );
      expect(
        PairingLink.tryParseManual('nas:8080', validCode)!.baseUrl.toString(),
        'http://nas:8080',
      );
    });

    test('a public name defaults to https', () {
      expect(
        PairingLink.tryParseManual(
          'drive.example.org',
          validCode,
        )!.baseUrl.toString(),
        'https://drive.example.org',
      );
    });

    test('an explicit scheme is kept', () {
      expect(
        PairingLink.tryParseManual(
          'http://drive.example.org/',
          validCode,
        )!.baseUrl.toString(),
        'http://drive.example.org',
      );
    });

    test('the code may be typed in groups', () {
      final grouped =
          '${validCode.substring(0, 4)} ${validCode.substring(4, 8)}-${validCode.substring(8)}'
              .toLowerCase();
      expect(PairingLink.tryParseManual('nas.local', grouped)!.code, validCode);
    });

    test('rejects an empty address or a bad code', () {
      expect(PairingLink.tryParseManual('', validCode), isNull);
      expect(PairingLink.tryParseManual('   ', validCode), isNull);
      expect(PairingLink.tryParseManual('nas.local', 'nope'), isNull);
      expect(PairingLink.tryParseManual('ftp://nas.local', validCode), isNull);
    });
  });
}
