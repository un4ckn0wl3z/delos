import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:streammkv/api.dart';
import 'package:streammkv/settings.dart';

/// Api.ensureSession — called before every song: a recent good check counts, and a server
/// that doesn't answer fails fast (it used to hold the next song for 45 s).
void main() {
  late Settings s;
  setUp(() async {
    SharedPreferences.setMockInitialValues({'server': 'http://a.example/', 'username': 'me', 'password': 'pw', 'token': 't1'});
    s = await Settings.load();
  });

  /// An [Api] whose requests go to [handler]; [calls] counts GET /api/me.
  Future<(Api, List<String>)> api(Future<http.Response> Function(http.Request) handler) async {
    final calls = <String>[];
    final client = MockClient((r) {
      calls.add('${r.method} ${r.url.path}');
      return handler(r);
    });
    return (http.runWithClient(() => Api(s), () => client), calls);
  }

  test('a session checked moments ago is not checked again', () async {
    final (a, calls) = await api((r) async => http.Response(jsonEncode({'user': 'me'}), 200));
    await a.ensureSession();
    await a.ensureSession();
    await a.ensureSession();
    expect(calls, ['GET /api/me']);
  });

  test('another token, or resetSessionCheck, checks again', () async {
    final (a, calls) = await api((r) async => http.Response(jsonEncode({'user': 'me'}), 200));
    await a.ensureSession();
    s.token = 't2';
    await a.ensureSession();
    a.resetSessionCheck();
    await a.ensureSession();
    expect(calls, ['GET /api/me', 'GET /api/me', 'GET /api/me']);
  });

  test('a 401 signs in again and the new token counts as checked', () async {
    final (a, calls) = await api((r) async {
      if (r.url.path == '/api/login') return http.Response(jsonEncode({'token': 'fresh'}), 200);
      return r.headers['Authorization'] == 'Bearer fresh' ? http.Response('{}', 200) : http.Response('{"error":"no"}', 401);
    });
    await a.ensureSession();
    expect(s.token, 'fresh');
    await a.ensureSession();
    expect(calls, ['GET /api/me', 'POST /api/login', 'GET /api/me']);
  });

  test('a server that never answers fails in about 12 s (not 45) with a network error', () async {
    final (a, _) = await api((r) => Completer<http.Response>().future);
    final sw = Stopwatch()..start();
    await expectLater(a.ensureSession(), throwsA(isA<ApiException>().having((e) => e.status, 'status', 0)));
    expect(sw.elapsed.inSeconds, inInclusiveRange(11, 20));
  }, timeout: const Timeout(Duration(seconds: 40)));

  test('a failed check is not remembered as good', () async {
    var fail = true;
    final (a, calls) = await api((r) async => fail ? http.Response('{"error":"down"}', 502) : http.Response('{}', 200));
    await expectLater(a.ensureSession(), throwsA(isA<ApiException>()));
    fail = false;
    await a.ensureSession();
    await a.ensureSession();
    expect(calls.length, 2);
  });
}
