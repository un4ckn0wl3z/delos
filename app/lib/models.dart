double _d(dynamic v) => v is num ? v.toDouble() : double.tryParse('$v') ?? 0;
int _i(dynamic v) => v is num ? v.toInt() : int.tryParse('$v') ?? 0;
String _s(dynamic v) => v == null ? '' : '$v';

class MediaFile {
  MediaFile({
    required this.path,
    required this.name,
    required this.dir,
    required this.size,
    required this.pos,
    required this.duration,
  });
  final String path, name, dir;
  /// For "now watching" (People, Discord): the movie / show title, "2024" or "S1E2 · …", a poster URL.
  String title = '', sub = '', poster = '';
  final int size;
  double pos, duration;

  factory MediaFile.fromJson(Map j) => MediaFile(
        path: _s(j['path']),
        name: _s(j['name']),
        dir: _s(j['dir']),
        size: _i(j['size']),
        pos: _d(j['pos']),
        duration: _d(j['duration']),
      );

  double get progress => duration > 0 ? (pos / duration).clamp(0.0, 1.0).toDouble() : 0.0;
}

class AudioInfo {
  AudioInfo(this.index, this.codec, this.channels, this.layout, this.language, this.title, this.isDefault);
  final int index, channels;
  final String codec, layout, language, title;
  final bool isDefault;
  factory AudioInfo.fromJson(Map j) => AudioInfo(_i(j['index']), _s(j['codec']), _i(j['channels']),
      _s(j['layout']), _s(j['language']), _s(j['title']), j['default'] == true);

  String get label {
    final p = <String>[(language.isEmpty ? 'und' : language).toUpperCase()];
    if (title.isNotEmpty) p.add(title);
    return p.join(' · ');
  }

  String get detail => [codec.toUpperCase(), layout.isNotEmpty ? layout : (channels > 0 ? '${channels}ch' : '')]
      .where((e) => e.isNotEmpty)
      .join(' ');
}

class SubInfo {
  SubInfo(this.index, this.codec, this.language, this.title, this.isDefault, this.forced, this.text, [this.width = 0, this.height = 0, this.extra = '']);
  final int index;
  final String codec, language, title;
  final bool isDefault, forced, text;

  /// Picture subtitles' canvas (0 = not known).
  final int width, height;

  /// Not in the video file (the server's subfiles.go): 'file' = a .srt next to it,
  /// 'translated' = translated by Delos, 'ocr' = picture subtitles read as text by Delos.
  /// Played as WebVTT from /api/subtitle.
  final String extra;
  factory SubInfo.fromJson(Map j) => SubInfo(_i(j['index']), _s(j['codec']), _s(j['language']), _s(j['title']),
      j['default'] == true, j['forced'] == true, j['text'] == true, _i(j['width']), _i(j['height']), _s(j['extra']));

  String get label {
    final p = <String>[(language.isEmpty ? 'und' : language).toUpperCase()];
    if (title.isNotEmpty) p.add(title);
    return p.join(' · ');
  }

  String get detail => [
        if (extra == 'translated') 'translated' else if (extra == 'ocr') 'read from picture subtitles' else if (extra == 'file') '.srt file' else codec,
        if (forced) 'forced',
        if (!text) 'image'
      ].join(' · ');
}

class VideoInfo {
  VideoInfo(this.codec, this.width, this.height, this.pixFmt, [this.profile = '']);
  final String codec, pixFmt, profile;
  final int width, height;
  factory VideoInfo.fromJson(Map j) => VideoInfo(_s(j['codec']), _i(j['width']), _i(j['height']), _s(j['pixFmt']), _s(j['profile']));
}

class ProbeInfo {
  ProbeInfo(this.duration, this.video, this.audio, this.subs);
  final double duration;
  final VideoInfo? video;
  final List<AudioInfo> audio;
  final List<SubInfo> subs;

  factory ProbeInfo.fromJson(Map j) => ProbeInfo(
        _d(j['duration']),
        j['video'] is Map ? VideoInfo.fromJson(j['video'] as Map) : null,
        ((j['audio'] as List?) ?? const []).map((e) => AudioInfo.fromJson(e as Map)).toList(),
        ((j['subs'] as List?) ?? const []).map((e) => SubInfo.fromJson(e as Map)).toList(),
      );
}
