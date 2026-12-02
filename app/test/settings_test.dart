import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:streammkv/settings.dart';

void main() {
  test('one server becomes server #1; servers keep their own account, quality, languages', () async {
    SharedPreferences.setMockInitialValues({
      'server': 'http://a.example/',
      'username': 'me',
      'token': 't1',
      'quality': 'transcode',
      'subLang': 'tha',
      'subScale': 1.5,
    });
    final root = await Settings.load();
    expect(root.servers.length, 1);
    final id1 = root.activeServerId;
    expect(id1, isNotEmpty);
    final a = root.forServer(id1);
    expect([a.server, a.username, a.token, a.quality, a.subLang], ['http://a.example/', 'me', 't1', 'transcode', 'tha']);
    expect(a.loggedIn, true);
    expect(root.loggedIn, true); // the active one
    final p = await SharedPreferences.getInstance();
    expect(p.containsKey('server'), false); // moved, not copied

    // a friend's server: its own everything per server, the app's settings shared
    final id2 = root.newServerId();
    final b = root.forServer(id2)
      ..server = 'b.example:8090'
      ..username = 'guest'
      ..token = 't2';
    await root.addServer(id2, "Ann's");
    expect(b.server, 'http://b.example:8090/');
    expect(b.quality, 'direct');
    expect(b.subLang, '');
    expect(a.quality, 'transcode');
    expect(b.subScale, 1.5);
    b.subScale = 1.2;
    expect(a.subScale, 1.2);
    expect(b.serverNick, "Ann's");
    expect(a.serverNick, 'a.example');
    expect(root.serverAt('http://b.example:8090')?.serverId, id2);

    await root.renameServer(id1, 'Mine');
    expect(a.serverNick, 'Mine');

    await a.logout();
    expect(a.loggedIn, false);
    expect(b.loggedIn, true);

    await root.removeServer(id1);
    expect(root.servers.map((e) => e.id).toList(), [id2]);
    expect(root.activeServerId, id2);
    expect(p.getKeys().where((k) => k.startsWith('srv.$id1.')), isEmpty);
  });

  test('a fresh install has no servers', () async {
    SharedPreferences.setMockInitialValues({});
    final root = await Settings.load();
    expect(root.servers, isEmpty);
    expect(root.loggedIn, false);
  });
}
