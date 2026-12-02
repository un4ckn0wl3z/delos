// Several Delos servers in one app — yours, a friend's: Home shows them all (with a nickname
// and whether they're reachable), one is browsed at a time, and switching takes one tap. Each
// keeps its own sign-in, quality and languages (Settings.forServer); the rest is the app's.
import 'dart:async';

import 'package:flutter/material.dart';

import 'api.dart';
import 'screens/home_screen.dart';
import 'screens/login_screen.dart';
import 'settings.dart';

/// Opens [id]'s Home (or its sign-in if it has none), replacing everything. [before] runs
/// first (stop the music of the server being left, say).
Future<void> switchServer(BuildContext context, Settings settings, String id, {Future<void> Function()? before}) async {
  final nav = Navigator.of(context);
  await before?.call();
  settings.activeServerId = id;
  final s = settings.forServer(id);
  nav.pushAndRemoveUntil(
    MaterialPageRoute(builder: (_) => s.loggedIn ? HomeScreen(api: Api(s)) : LoginScreen(settings: settings, serverId: id)),
    (_) => false,
  );
}

/// Opens the sign-in for a new server.
void addServer(BuildContext context, Settings settings) =>
    Navigator.of(context).push(MaterialPageRoute(builder: (_) => LoginScreen(settings: settings, adding: true)));

/// Is the server there (and are we signed in)? Remembered for a minute.
class ServerStatus {
  static final _at = <String, (DateTime, bool)>{};
  static final changed = ValueNotifier<int>(0);

  static bool? of(String id) => _at[id]?.$2;

  static Future<void> check(Settings s) async {
    final id = s.serverId ?? s.activeServerId;
    final last = _at[id];
    if (last != null && DateTime.now().difference(last.$1) < const Duration(minutes: 1)) return;
    _at[id] = (DateTime.now(), last?.$2 ?? false);
    var ok = false;
    if (s.loggedIn) {
      try {
        await Api(s).me().timeout(const Duration(seconds: 6));
        ok = true;
      } catch (_) {}
    }
    _at[id] = (DateTime.now(), ok);
    changed.value++;
  }
}

Widget _dot(bool? ok) => Container(
      width: 8,
      height: 8,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: ok == null ? const Color(0xFF5D6676) : (ok ? const Color(0xFF3DDC84) : const Color(0xFFE5484D)),
      ),
    );

/// Home's strip of servers: every one you're connected to, the one shown highlighted.
class ServerStrip extends StatefulWidget {
  const ServerStrip({super.key, required this.api, this.before});
  final Api api;
  final Future<void> Function()? before;
  @override
  State<ServerStrip> createState() => _ServerStripState();
}

class _ServerStripState extends State<ServerStrip> {
  Settings get s => widget.api.settings;

  @override
  void initState() {
    super.initState();
    for (final e in s.servers) {
      ServerStatus.check(s.forServer(e.id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final cur = s.serverId ?? s.activeServerId;
    return ValueListenableBuilder<int>(
      valueListenable: ServerStatus.changed,
      builder: (context, _, __) => SizedBox(
        height: 58,
        child: ListView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 6),
          children: [
            for (final e in s.servers)
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: _ServerChip(
                  nick: s.forServer(e.id).serverNick,
                  host: Uri.tryParse(s.forServer(e.id).server)?.host ?? '',
                  ok: e.id == cur ? true : ServerStatus.of(e.id),
                  selected: e.id == cur,
                  onTap: e.id == cur ? null : () => switchServer(context, s, e.id, before: widget.before),
                ),
              ),
            ActionChip(
              avatar: const Icon(Icons.add, size: 18),
              label: const Text('Add server'),
              onPressed: () => addServer(context, s),
            ),
          ],
        ),
      ),
    );
  }
}

class _ServerChip extends StatelessWidget {
  const _ServerChip({required this.nick, required this.host, required this.ok, required this.selected, this.onTap});
  final String nick, host;
  final bool? ok;
  final bool selected;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: selected ? scheme.primaryContainer : const Color(0x14FFFFFF),
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
          child: Row(mainAxisSize: MainAxisSize.min, children: [
            _dot(ok),
            const SizedBox(width: 8),
            Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(nick, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13.5)),
              if (host.isNotEmpty && host != nick) Text(host, style: const TextStyle(fontSize: 11, color: Color(0xFF8B95A5))),
            ]),
          ]),
        ),
      ),
    );
  }
}

/// The side menu's "which server" card: the one you're on; tap for the others.
class ServerSwitcher extends StatelessWidget {
  const ServerSwitcher({super.key, required this.api, this.before});
  final Api api;
  final Future<void> Function()? before;

  @override
  Widget build(BuildContext context) {
    final s = api.settings;
    return Padding(
      padding: const EdgeInsets.fromLTRB(14, 0, 14, 8),
      child: Material(
        color: const Color(0x0AFFFFFF),
        borderRadius: BorderRadius.circular(10),
        child: InkWell(
          borderRadius: BorderRadius.circular(10),
          onTap: () => _pick(context),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
            child: Row(children: [
              const Icon(Icons.dns_outlined, size: 18, color: Color(0xFF8B95A5)),
              const SizedBox(width: 8),
              Expanded(child: Text(s.serverNick, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600))),
              const Icon(Icons.unfold_more, size: 18, color: Color(0xFF8B95A5)),
            ]),
          ),
        ),
      ),
    );
  }

  void _pick(BuildContext context) {
    final s = api.settings;
    final cur = s.serverId ?? s.activeServerId;
    for (final e in s.servers) {
      ServerStatus.check(s.forServer(e.id));
    }
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => ValueListenableBuilder<int>(
        valueListenable: ServerStatus.changed,
        builder: (ctx, _, __) => ListView(shrinkWrap: true, children: [
          const Padding(padding: EdgeInsets.fromLTRB(20, 0, 20, 8), child: Text('Servers', style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700))),
          for (final e in s.servers)
            ListTile(
              leading: _dot(e.id == cur ? true : ServerStatus.of(e.id)),
              title: Text(s.forServer(e.id).serverNick),
              subtitle: Text('${s.forServer(e.id).username} · ${s.forServer(e.id).server}'),
              trailing: e.id == cur ? const Icon(Icons.check) : null,
              onTap: () {
                Navigator.pop(ctx);
                if (e.id != cur) switchServer(context, s, e.id, before: before);
              },
            ),
          ListTile(
            leading: const Icon(Icons.add),
            title: const Text('Add server'),
            onTap: () {
              Navigator.pop(ctx);
              addServer(context, s);
            },
          ),
          ListTile(
            leading: const Icon(Icons.edit_outlined),
            title: const Text('Manage servers'),
            onTap: () {
              Navigator.pop(ctx);
              Navigator.of(context).push(MaterialPageRoute(builder: (_) => ServersScreen(settings: s, before: before)));
            },
          ),
        ]),
      ),
    );
  }
}

/// Rename, remove and add servers.
class ServersScreen extends StatefulWidget {
  const ServersScreen({super.key, required this.settings, this.before});
  final Settings settings;
  final Future<void> Function()? before;
  @override
  State<ServersScreen> createState() => _ServersScreenState();
}

class _ServersScreenState extends State<ServersScreen> {
  Settings get s => widget.settings;

  Future<void> _rename(ServerEntry e) async {
    final c = TextEditingController(text: s.forServer(e.id).serverNick);
    final v = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Name this server'),
        content: TextField(controller: c, autofocus: true, decoration: const InputDecoration(hintText: 'e.g. Mine, Ann\'s')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, c.text), child: const Text('Save')),
        ],
      ),
    );
    if (v == null) return;
    await s.renameServer(e.id, v);
    setState(() {});
  }

  Future<void> _remove(ServerEntry e) async {
    final nick = s.forServer(e.id).serverNick;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Remove $nick?'),
        content: const Text('Signs out of it on this device and forgets its settings here. Nothing changes on the server, '
            'and files you downloaded from it stay.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Remove')),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    final wasActive = s.activeServerId == e.id;
    await s.removeServer(e.id);
    if (!mounted) return;
    if (wasActive) {
      final next = s.servers.firstOrNull;
      if (next != null) {
        await switchServer(context, s, next.id, before: widget.before);
      } else {
        await widget.before?.call();
        if (!mounted) return;
        Navigator.of(context).pushAndRemoveUntil(MaterialPageRoute(builder: (_) => LoginScreen(settings: s)), (_) => false);
      }
      return;
    }
    setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final list = s.servers;
    return Scaffold(
      appBar: AppBar(title: const Text('Servers')),
      floatingActionButton: FloatingActionButton.extended(onPressed: () => addServer(context, s), icon: const Icon(Icons.add), label: const Text('Add server')),
      body: ListView(children: [
        const Padding(
          padding: EdgeInsets.fromLTRB(16, 12, 16, 8),
          child: Text('Sign in to as many Delos servers as you like — yours, a friend\'s. Home shows them all; '
              'each keeps its own account, quality and languages.', style: TextStyle(fontSize: 12.5, color: Color(0xFF8B95A5))),
        ),
        for (final e in list)
          ListTile(
            leading: const Icon(Icons.dns_outlined),
            title: Text(s.forServer(e.id).serverNick),
            subtitle: Text('${s.forServer(e.id).username} · ${s.forServer(e.id).server}${e.id == s.activeServerId ? ' · showing now' : ''}'),
            trailing: Wrap(children: [
              IconButton(tooltip: 'Rename', icon: const Icon(Icons.edit_outlined), onPressed: () => _rename(e)),
              IconButton(tooltip: 'Remove', icon: const Icon(Icons.delete_outline), onPressed: () => _remove(e)),
            ]),
            onTap: e.id == s.activeServerId ? null : () => switchServer(context, s, e.id, before: widget.before),
          ),
      ]),
    );
  }
}

// keeps `unawaited` available for callers that fire a check and move on
void checkAll(Settings s) {
  for (final e in s.servers) {
    unawaited(ServerStatus.check(s.forServer(e.id)));
  }
}
