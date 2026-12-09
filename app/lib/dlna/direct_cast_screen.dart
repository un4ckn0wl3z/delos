import 'package:flutter/material.dart';

import 'direct_cast.dart';
import 'video_conv.dart';

/// Settings → "Play on TV from this phone" (Android).
class DirectCastScreen extends StatefulWidget {
  const DirectCastScreen({super.key});
  @override
  State<DirectCastScreen> createState() => _DirectCastScreenState();
}

class _DirectCastScreenState extends State<DirectCastScreen> {
  final c = DirectCast.instance;
  bool _searching = false;

  @override
  void initState() {
    super.initState();
    c.addListener(_changed);
  }

  @override
  void dispose() {
    c.removeListener(_changed);
    super.dispose();
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Widget _head(BuildContext context, String t) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
        child: Text(t, style: TextStyle(color: Theme.of(context).colorScheme.primary, fontWeight: FontWeight.w600)),
      );

  @override
  Widget build(BuildContext context) {
    final s = c.settings;
    final muted = TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant);
    return Scaffold(
      appBar: AppBar(title: const Text('Play on TV from this phone')),
      body: s == null
          ? Center(child: Padding(padding: const EdgeInsets.all(24), child: Text('Sign in first.', style: muted)))
          : ListView(children: [
              SwitchListTile(
                secondary: const Icon(Icons.cast),
                title: const Text('TVs on this phone\'s Wi-Fi'),
                subtitle: const Text('They show up in "Play on…" and on the Remote. The TV fetches the film from the server itself '
                    '— no PC needed, nothing passes through the phone; the phone is the remote while Delos is open. '
                    'Close the app and the TV keeps playing; open it again and the remote carries on.'),
                value: s.directCast,
                onChanged: (v) => c.setOn(v),
              ),
              if (s.directCast)
                ListTile(
                  leading: const Icon(Icons.tv),
                  title: Text(c.tvs.isEmpty ? 'No TV found yet' : c.tvs.map((r) => r.name).join(', ')),
                  subtitle: Text(c.tvs.isEmpty
                      ? 'Turn the TV on (some only answer with the screen on), on the same Wi-Fi as this phone.'
                      : '${c.tvs.length} TV${c.tvs.length > 1 ? 's' : ''} on this Wi-Fi'),
                  trailing: _searching
                      ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                      : IconButton(
                          tooltip: 'Search again',
                          icon: const Icon(Icons.refresh),
                          onPressed: () async {
                            setState(() => _searching = true);
                            await c.search();
                            if (mounted) setState(() => _searching = false);
                          },
                        ),
                ),
              if (c.error != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(72, 0, 16, 8),
                  child: Text(c.error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
                ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
                child: Text('When a PC at home also sees the TV, "Play on…" asks which way: through the PC (it converts what the TV '
                    'can\'t play, even the picture) or straight from the server.', style: muted),
              ),
              _head(context, 'Sound the TV can\'t play'),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
                child: Wrap(spacing: 8, children: [
                  for (final (k, label) in const [('dts', 'DTS'), ('truehd', 'TrueHD / Atmos'), ('eac3', 'E-AC3'), ('flac', 'FLAC'), ('opus', 'Opus')])
                    FilterChip(
                      label: Text(label),
                      selected: s.dlnaBadAudio.contains(k),
                      onSelected: (on) => setState(() {
                        s.dlnaBadAudio = on ? [...s.dlnaBadAudio, k] : s.dlnaBadAudio.where((x) => x != k).toList();
                      }),
                    ),
                ]),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                child: Text('Sent as the server\'s light stream: sound → Dolby Digital, picture copied (if the server allows it). '
                    'Seeking starts the stream again from there.', style: muted),
              ),
              _head(context, 'Picture the TV can\'t play'),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
                child: Wrap(spacing: 8, runSpacing: 4, children: [
                  for (final (k, label) in VideoConv.kinds)
                    FilterChip(
                      label: Text(label),
                      selected: s.dlnaBadVideo.contains(k),
                      onSelected: (on) => setState(() {
                        s.dlnaBadVideo = on ? [...s.dlnaBadVideo, k] : s.dlnaBadVideo.where((x) => x != k).toList();
                      }),
                    ),
                ]),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
                child: Text('Those files can\'t go straight from the server (it never re-encodes): "Play on…" says so — '
                    'play them through a PC at home instead.', style: muted),
              ),
            ]),
    );
  }
}
