import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/features/pairing/pairing_flow.dart';
import 'package:edrive/features/pairing/qr_scanner.dart';
import 'package:flutter/widgets.dart';

/// A valid pairing code (26 base32 characters, 128 bits).
const validCode = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'; // 26 chars of A-Z
const validQr = 'edrive://pair?u=http%3A%2F%2Fnas.local%3A8080&c=$validCode';

/// [PairingBackend] that answers from queues, so a test scripts the whole conversation.
class FakeBackend implements PairingBackend {
  FakeBackend({this.version = '1.2.3'});

  final String version;

  /// The https address the instance redirected to, if any.
  Uri? secureBaseUrl;

  /// The address of each claim and poll.
  final List<Uri> urls = [];
  Object? infoError;

  /// When set, info waits for it (to look at the connecting state).
  Completer<void>? infoGate;
  Object? claimError;

  /// Each entry is a [PollResult], an [ApiFailure] (thrown), or a `Future<PollResult>`.
  final List<Object> pollScript = [];

  final List<String> calls = [];
  final List<Duration> sleeps = [];
  String? claimedCode;
  String? claimedName;
  String? claimedPlatform;

  @override
  Future<InstanceInfo> info(Uri baseUrl) async {
    calls.add('info');
    await infoGate?.future;
    if (infoError != null) throw infoError!;
    return InstanceInfo(version: version, secureBaseUrl: secureBaseUrl);
  }

  @override
  Future<String> claim(
    Uri baseUrl, {
    required String code,
    required String deviceName,
    required String platform,
  }) async {
    calls.add('claim');
    urls.add(baseUrl);
    claimedCode = code;
    claimedName = deviceName;
    claimedPlatform = platform;
    if (claimError != null) throw claimError!;
    return 'poll-token';
  }

  @override
  Future<PollResult> poll(Uri baseUrl, String pollToken) async {
    calls.add('poll');
    urls.add(baseUrl);
    if (pollScript.isEmpty) {
      throw StateError('poll called more often than scripted');
    }
    final next = pollScript.removeAt(0);
    if (next is PollResult) return next;
    if (next is Future<PollResult>) return next;
    throw next;
  }

  int get pollCount => calls.where((c) => c == 'poll').length;
}

const claimedPoll = PollResult(PollState.claimed);

/// Flow with a fake clock: every sleep advances it, nothing really waits.
PairingFlow fastFlow(
  FakeBackend backend, {
  Duration? timeout,
  int? maxNetworkErrors,
}) {
  var clock = DateTime(2026, 1, 1);
  return PairingFlow(
    backend,
    timeout: timeout ?? const Duration(minutes: 6),
    maxConsecutiveNetworkErrors: maxNetworkErrors ?? 5,
    sleep: (d) async {
      backend.sleeps.add(d);
      clock = clock.add(d);
    },
    now: () => clock,
  );
}

/// [QrScanner] without a camera: the test feeds it codes.
class FakeScanner extends QrScanner {
  ValueChanged<String>? _onCode;
  bool torch = false;
  bool available = true;
  int toggles = 0;

  void emit(String raw) => _onCode?.call(raw);

  @override
  Widget build(BuildContext context, ValueChanged<String> onCode) {
    _onCode = onCode;
    return const SizedBox.expand(key: Key('fake-camera'));
  }

  @override
  bool get torchAvailable => available;

  @override
  bool get torchOn => torch;

  @override
  Future<void> toggleTorch() async {
    toggles++;
    torch = !torch;
    notifyListeners();
  }
}

/// Dio adapter that answers from a table keyed by `METHOD /path`, and records the requests.
class FakeAdapter implements HttpClientAdapter {
  FakeAdapter(this.routes);

  /// Value: `(status, jsonBody)`, or a function building it, or an exception to throw.
  final Map<String, Object> routes;
  final List<RequestOptions> requests = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add(options);
    final route = routes['${options.method} ${options.path}'];
    if (route == null) return _json(404, {'error': 'not_found'});
    if (route is Exception) throw route;
    final answer = route is Function
        ? (route as (int, Object?) Function(RequestOptions))(options)
        : route as (int, Object?);
    return _json(answer.$1, answer.$2);
  }

  ResponseBody _json(int status, Object? body) => ResponseBody.fromString(
    body == null ? '' : jsonEncode(body),
    status,
    headers: {
      Headers.contentTypeHeader: [Headers.jsonContentType],
    },
  );

  @override
  void close({bool force = false}) {}
}

/// Convenience: an [ApiClient] on a [FakeAdapter].
ApiClient clientOn(
  FakeAdapter adapter, {
  String? token,
  void Function()? onUnauthorized,
}) => ApiClient(
  baseUrl: Uri.parse('http://nas.local:8080'),
  token: token,
  onUnauthorized: onUnauthorized,
  adapter: adapter,
);
