import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';

import '../decor.dart';
import '../api.dart';
import '../crash.dart';
import '../discord.dart';
import '../dlna/direct_cast.dart';
import '../dlna/direct_cast_screen.dart';
import '../dlna/dlna_host.dart';
import '../dlna/dlna_screen.dart';
import '../enhance.dart';
import '../img_cache.dart';
import '../servers.dart';
import '../settings.dart';
import '../social.dart';
import '../tray.dart';
import '../update.dart';
import '../widgets.dart';

/// Pops `true` when the user chose to sign out.
class SettingsScreen extends StatefulWidget {
  const SettingsScreen({super.key, required this.api, this.social});
  final Api api;
  final Social? social;

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  Settings get s => widget.api.settings;
  late Future<(int, int)> _picUsage = PicCache.usage();
  late final _audio = TextEditingController(text: s.audioLang);
  late final _sub = TextEditingController(text: s.subLang);
  String _server = '…';
  int _avatar = 0;
  bool _avBusy = false;
  bool _admin = false;
  List<Map> _roles = const [];

  @override
  void initState() {
    super.initState();
    widget.api.me().then((m) {
      if (mounted) {
        setState(() {
          _server = '${m['version'] ?? 'older than 1.2'}${m['admin'] == true ? ' · you are admin' : ''}';
          _avatar = (m['avatar'] as num? ?? 0).toInt();
          _admin = m['admin'] == true;
          _roles = List<Map>.from(m['roles'] as List? ?? const []);
        });
      }
    }).catchError((_) {
      if (mounted) setState(() => _server = 'unreachable');
    });
  }

  @override
  void dispose() {
    s.audioLang = _audio.text.trim();
    s.subLang = _sub.text.trim();
    super.dispose();
  }

  Future<void> _pickAvatar() async {
    final messenger = ScaffoldMessenger.of(context);
    final r = await FilePicker.platform.pickFiles(type: FileType.custom, allowedExtensions: ['jpg', 'jpeg', 'png', 'gif'], withData: true);
    final f = r?.files.firstOrNull;
    if (f == null || f.bytes == null) return;
    if (f.size > 10 * 1024 * 1024) {
      messenger.showSnackBar(const SnackBar(content: Text('Pictures can be up to 10 MB')));
      return;
    }
    setState(() => _avBusy = true);
    try {
      final v = await widget.api.uploadAvatar(f.bytes!, f.name);
      _avatar = v;
      widget.social?.setMyAvatar(v);
      messenger.showSnackBar(const SnackBar(content: Text('Profile picture updated')));
    } on ApiException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _avBusy = false);
    }
  }

  Future<void> _removeAvatar() async {
    setState(() => _avBusy = true);
    try {
      await widget.api.deleteAvatar();
      _avatar = 0;
      widget.social?.setMyAvatar(0);
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _avBusy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Settings')),
      body: ListView(
        padding: const EdgeInsets.symmetric(vertical: 8),
        children: [
          _Group('This server — ${s.serverNick}', 'Your account, quality and languages here; other servers keep their own.'),
          const _Section('Account'),
          ListTile(
            leading: CircleAvatar(
              radius: 24,
              backgroundColor: const Color(0xFF253043),
              foregroundImage: _avatar > 0 ? NetworkImage(widget.api.avatarUrl(s.username, _avatar), headers: widget.api.authHeaders) : null,
              child: _avBusy
                  ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                  : Text(s.username.isNotEmpty ? s.username[0].toUpperCase() : '?', style: const TextStyle(fontWeight: FontWeight.bold)),
            ),
            title: Wrap(spacing: 6, runSpacing: 4, crossAxisAlignment: WrapCrossAlignment.center, children: [
              Text(s.username),
              if (_admin) const RolePill('Admin', kind: RolePillKind.admin),
              for (final r in _roles) RolePill('${r['name']}', kind: r['id'] == 'guest' ? RolePillKind.guest : RolePillKind.role),
            ]),
            subtitle: Text(_roles.any((r) => r['id'] == 'guest')
                ? 'Guest: no role yet — the admin decides which libraries you see. Profile picture — shown in People and Chat'
                : 'Profile picture — shown in People and Chat'),
            trailing: Wrap(spacing: 4, children: [
              TextButton(onPressed: _avBusy ? null : _pickAvatar, child: const Text('Change')),
              if (_avatar > 0) TextButton(onPressed: _avBusy ? null : _removeAvatar, child: const Text('Remove')),
            ]),
          ),
          ListTile(title: const Text('Address'), subtitle: Text(s.server)),
          ListTile(
            leading: const Icon(Icons.dns_outlined),
            title: const Text('Servers'),
            subtitle: const Text('Add another Delos server (a friend\'s, say), rename or remove one'),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => ServersScreen(settings: s))).then((_) => setState(() {})),
          ),
          ListTile(title: const Text('Server version'), subtitle: Text(_server)),
          ListTile(
            leading: const Icon(Icons.logout),
            title: const Text('Sign out'),
            onTap: () => Navigator.of(context).pop(true),
          ),
          const _Section('Quality'),
          ListTile(
            title: const Text('Default quality'),
            subtitle: Text(s.quality == 'direct'
                ? 'Direct — original file, all audio/subtitle formats, needs fast connection'
                : 'Transcode — server converts to H.264 ≤ ${s.maxh}p, saves data'),
            trailing: DropdownButton<String>(
              value: s.quality,
              onChanged: (v) => setState(() => s.quality = v!),
              items: const [
                DropdownMenuItem(value: 'direct', child: Text('Direct')),
                DropdownMenuItem(value: 'transcode', child: Text('Transcode')),
              ],
            ),
          ),
          ListTile(
            title: const Text('Transcode max height'),
            trailing: DropdownButton<int>(
              value: s.maxh,
              onChanged: (v) => setState(() => s.maxh = v!),
              items: const [1080, 720, 480, 360]
                  .map((h) => DropdownMenuItem(value: h, child: Text('${h}p')))
                  .toList(),
            ),
          ),
          const _Section('Preferred languages'),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: TextField(
              controller: _audio,
              decoration: const InputDecoration(
                  labelText: 'Audio', hintText: 'jpn,eng', border: OutlineInputBorder()),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
            child: TextField(
              controller: _sub,
              decoration: const InputDecoration(
                  labelText: 'Subtitles', hintText: 'tha,eng', border: OutlineInputBorder()),
            ),
          ),
          const Padding(
            padding: EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: Text('Comma-separated ISO codes, first match wins. Your choice per movie is remembered '
                'and synced with the browser.', style: TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
          ),
          const _Group('This app — every server', 'The same whichever server you use.'),
          const _Section('Playback'),
          SwitchListTile(
            title: const Text('Stereo audio (downmix 5.1 / 7.1)'),
            subtitle: const Text('Fixes stuttering surround tracks on many phones and tablets. Turn off for an AV receiver.'),
            value: s.stereoDownmix,
            onChanged: (v) => setState(() => s.stereoDownmix = v),
          ),
          ListTile(
            title: const Text('Enhance picture (experimental)'),
            subtitle: Text(enhanceHint(enhanceModes().contains(s.enhance) ? s.enhance : 'off')),
            trailing: DropdownButton<String>(
              value: enhanceModes().contains(s.enhance) ? s.enhance : 'off',
              underline: const SizedBox.shrink(),
              items: [for (final m in enhanceModes()) DropdownMenuItem(value: m, child: Text(enhanceLabel(m)))],
              onChanged: (v) => setState(() => s.enhance = v ?? 'off'),
            ),
          ),
          SwitchListTile(
            title: const Text('Seasonal decorations'),
            subtitle: const Text('When the server has them on: snow, fireworks, ghosts… over the library on those days (never in the player).'),
            value: !s.decorOff,
            onChanged: (v) => setState(() {
              s.decorOff = !v;
              final t = Decor.theme.value; // let the layer look again
              Decor.theme.value = null;
              Decor.theme.value = t;
            }),
          ),
          SwitchListTile(
            title: const Text('Splash screen when Delos opens'),
            subtitle: const Text('When the server has one: a film from the library or an intro, for a moment while the app loads.'),
            value: !s.splashOff,
            onChanged: (v) => setState(() => s.splashOff = !v),
          ),
          SwitchListTile(
            title: const Text('Skip intros by itself'),
            subtitle: const Text('In series where the admin found the intros: jump over them, instead of showing a ⏭ Skip intro button.'),
            value: s.autoSkipIntro,
            onChanged: (v) => setState(() => s.autoSkipIntro = v),
          ),
          SwitchListTile(
            title: const Text('Smooth motion (experimental)'),
            subtitle: const Text("Blends frames to the screen's refresh rate: smoother pans, no judder. Not frame generation."),
            value: s.smoothMotion,
            onChanged: (v) => setState(() => s.smoothMotion = v),
          ),
          ListTile(
            title: const Text('Picture look'),
            subtitle: Text(picHint(picModes.contains(s.picture) ? s.picture : 'standard')),
            trailing: DropdownButton<String>(
              value: picModes.contains(s.picture) ? s.picture : 'standard',
              underline: const SizedBox.shrink(),
              items: [for (final m in picModes) DropdownMenuItem(value: m, child: Text(picLabel(m)))],
              onChanged: (v) => setState(() => s.picture = v ?? 'standard'),
            ),
          ),
          if (s.picture == 'custom')
            PictureSliders(
              value: s.pictureCustom,
              onChanged: (v) => setState(() => s.pictureCustom = v),
            ),
          ListTile(
            title: const Text('Streaming buffer'),
            subtitle: Text(s.bufferMode == 'auto'
                ? 'Auto — about 2 minutes of the file, kept in memory (more for 4K, less for small files)'
                : '${s.bufferMode} MB read ahead, kept in memory. Bigger rides out a slow connection; uses more RAM.'),
            trailing: DropdownButton<String>(
              value: s.bufferMode,
              underline: const SizedBox.shrink(),
              items: const [
                DropdownMenuItem(value: 'auto', child: Text('Auto')),
                DropdownMenuItem(value: '64', child: Text('64 MB')),
                DropdownMenuItem(value: '256', child: Text('256 MB')),
                DropdownMenuItem(value: '512', child: Text('512 MB')),
                DropdownMenuItem(value: '1024', child: Text('1 GB')),
              ],
              onChanged: (v) => setState(() => s.bufferMode = v ?? 'auto'),
            ),
          ),
          ListTile(
            title: const Text('Subtitle size'),
            subtitle: Slider(
              value: s.subScale,
              min: 0.6,
              max: 2.0,
              divisions: 14,
              label: '${(s.subScale * 100).round()}%',
              onChanged: (v) => setState(() => s.subScale = v),
            ),
          ),
          if (DlnaHost.supported) ...[
            const _Section('TV'),
            ListTile(
              leading: const Icon(Icons.connected_tv),
              title: const Text('Share to TV (DLNA)'),
              subtitle: Text(DlnaHost.instance.running ? 'On — "${DlnaHost.instance.name}"' : 'Off — let a TV play your offline files'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const DlnaScreen())).then((_) => setState(() {})),
            ),
          ],
          if (DirectCast.supported) ...[
            const _Section('TV'),
            ListTile(
              leading: const Icon(Icons.cast),
              title: const Text('Play on TV from this phone'),
              subtitle: Text(s.directCast
                  ? 'On — TVs on this Wi-Fi play straight from the server, no PC needed'
                  : 'Off — TVs only through a PC at home'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const DirectCastScreen())).then((_) => setState(() {})),
            ),
          ],
          if (AppTray.supported) ...[
            const _Section('Desktop'),
            SwitchListTile(
              secondary: const Icon(Icons.move_to_inbox_outlined),
              title: const Text('Keep running in the tray when closed'),
              subtitle: const Text('Closing the window hides Delos next to the clock: music plays on. '
                  'Click the icon to come back; right-click for play / pause, next and quit.'),
              value: s.closeToTray,
              onChanged: (v) async {
                await AppTray.instance.setOn(v);
                setState(() {});
              },
            ),
          ],
          if (DiscordPresence.platformOk) ...[
            const _Section('Discord'),
            ListenableBuilder(
              listenable: DiscordPresence.instance,
              builder: (context, _) {
                final d = DiscordPresence.instance;
                if (d.offByAdmin) {
                  return const ListTile(
                    leading: Icon(Icons.discord),
                    title: Text('Show on my Discord profile'),
                    subtitle: Text('Turned off on this server by the admin'),
                    enabled: false,
                  );
                }
                final state = switch (d.status) {
                  'connected' => d.user.isNotEmpty ? 'On — showing on ${d.user}\'s profile' : 'On — connected to Discord',
                  'connecting' => 'Connecting to Discord…',
                  'notRunning' => 'On — waiting for Discord (open Discord on this computer)',
                  _ => 'Off',
                };
                return Column(mainAxisSize: MainAxisSize.min, children: [
                  SwitchListTile(
                    secondary: const Icon(Icons.discord),
                    title: const Text('Show on my Discord profile'),
                    subtitle: Text('"Watching …" / "Listening to …" with the poster, while you play here. $state'),
                    value: d.enabled,
                    onChanged: (v) => d.setEnabled(v),
                  ),
                  SwitchListTile(
                    secondary: const Icon(Icons.devices_other),
                    title: const Text('…and on my other devices'),
                    subtitle: const Text('When nothing plays here: what you play on your phone, on a TV, or on another computer'),
                    value: s.discordOthers,
                    onChanged: d.enabled
                        ? (v) => setState(() {
                              s.discordOthers = v;
                              d.othersChanged();
                            })
                        : null,
                  ),
                ]);
              },
            ),
          ],
          const _Section('Pictures'),
          FutureBuilder<(int, int)>(
            future: _picUsage,
            builder: (context, u) => ListTile(
              leading: const Icon(Icons.image_outlined),
              title: const Text('Kept on this device'),
              subtitle: Text('Posters, covers and photos, per server, so they show at once — even after a restart. '
                  '${u.data == null ? '' : 'Now: ${u.data!.$1} pictures, ${(u.data!.$2 / 1048576).toStringAsFixed(1)} MB.'}'),
            ),
          ),
          ListTile(
            title: const Text('At most, per server'),
            trailing: DropdownButton<int>(
              value: const [1000, 3000, 6000, 10000, 20000].contains(s.picMax) ? s.picMax : 6000,
              onChanged: (v) => setState(() {
                s.picMax = v!;
                PicCache.setLimits(s.picMax, s.picDays);
              }),
              items: const [1000, 3000, 6000, 10000, 20000]
                  .map((n) => DropdownMenuItem(value: n, child: Text('$n pictures')))
                  .toList(),
            ),
          ),
          ListTile(
            title: const Text('Drop one not shown for'),
            trailing: DropdownButton<int>(
              value: const [30, 90, 180, 365, 730].contains(s.picDays) ? s.picDays : 365,
              onChanged: (v) => setState(() {
                s.picDays = v!;
                PicCache.setLimits(s.picMax, s.picDays);
              }),
              items: const [30, 90, 180, 365, 730]
                  .map((d) => DropdownMenuItem(value: d, child: Text(d < 365 ? '$d days' : d == 365 ? '1 year' : '2 years')))
                  .toList(),
            ),
          ),
          ListTile(
            leading: const Icon(Icons.delete_outline),
            title: const Text('Clear kept pictures'),
            subtitle: const Text('They are fetched again from the server as they show'),
            onTap: () async {
              await PicCache.clear();
              PaintingBinding.instance.imageCache.clear();
              setState(() => _picUsage = PicCache.usage());
              if (context.mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pictures cleared')));
            },
          ),
          const _Section('About'),
          ListTile(title: const Text('App version'), subtitle: Text(appVersion)),
          ListTile(
            leading: const Icon(Icons.system_update),
            title: const Text('Check for app updates'),
            onTap: () => checkForUpdate(context, s, manual: true),
          ),
          SwitchListTile(
            secondary: const Icon(Icons.bug_report_outlined),
            title: const Text('Send crash reports'),
            subtitle: const Text('When the app crashes or hits an error, send the details to your server so its admin '
                'can fix it: the error, the app\'s last log lines, the app version and the phone model.'),
            value: CrashReporter.instance.enabled,
            onChanged: (v) => setState(() => CrashReporter.instance.enabled = v),
          ),
        ],
      ),
    );
  }
}

class _Group extends StatelessWidget {
  const _Group(this.title, this.note);
  final String title, note;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 22, 16, 2),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(title, style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w700)),
          Text(note, style: const TextStyle(fontSize: 12, color: Color(0xFF7D8696))),
        ]),
      );
}

class _Section extends StatelessWidget {
  const _Section(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
        child: Text(text, style: TextStyle(color: Theme.of(context).colorScheme.primary, fontWeight: FontWeight.w600)),
      );
}
