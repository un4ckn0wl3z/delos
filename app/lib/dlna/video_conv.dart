// Video a TV can't play, converted on this computer for DLNA — on the graphics card when there
// is one (NVIDIA NVENC, Intel Quick Sync, AMD AMF, Apple VideoToolbox), else on the CPU.
//
// Pure Dart (dart:io only), like dlna_server.dart: the arguments are plain lists, tested on their own.

import 'dart:io';

/// The picture of one file, as probed, and what to do with it.
class VideoSpec {
  const VideoSpec({
    this.codec = '',
    this.profile = '',
    this.pixFmt = '',
    this.width = 0,
    this.height = 0,
    this.reencode = false,
    this.burn = -1,
    this.subWidth = 0,
    this.subHeight = 0,
  });

  final String codec, profile, pixFmt;
  final int width, height;

  /// The TV can't play this video codec: encode it again.
  final bool reencode;

  /// Picture subtitle track (0:s:N) to draw into the picture, -1 = none.
  final int burn;

  /// That track's canvas (PGS: often 1920×1080 over a cropped 1920×800 film), 0 = the video's size.
  final int subWidth, subHeight;

  /// Anything to do at all (else the video is copied as it is).
  bool get active => reencode || burn >= 0;

  /// 10-bit (or more) source: HDR films, anime encodes.
  bool get tenBit =>
      RegExp(r'(p010|p016|1[02]le|1[02]be)').hasMatch(pixFmt) || RegExp(r'(10|12)\b|main ?10|high ?10', caseSensitive: false).hasMatch(profile);

  /// What changes when the conversion changes (TV copies made another way are made again).
  String get how => !active ? '' : 'v${reencode ? 1 : 0}b$burn';
}

/// How this computer encodes: [encoder] (nvenc | qsv | amf | videotoolbox | cpu), [codec] (hevc | h264), [quality].
class VideoOut {
  const VideoOut({this.encoder = 'cpu', this.codec = 'hevc', this.quality = 'balanced'});
  final String encoder, codec, quality;
}

class VideoConv {
  /// Graphics cards first; the CPU always works (slowly).
  static const encoders = ['nvenc', 'qsv', 'amf', 'videotoolbox', 'cpu'];

  static const encoderNames = {
    'nvenc': 'NVIDIA (NVENC)',
    'qsv': 'Intel (Quick Sync)',
    'amf': 'AMD (AMF)',
    'videotoolbox': 'Apple (VideoToolbox)',
    'cpu': 'CPU (x264)',
  };

  /// Kinds of video a TV may not play: (setting id, label). Defaults in [defaultBad].
  static const kinds = [
    ('h264_10bit', 'H.264 10-bit'),
    ('hevc', 'HEVC / H.265'),
    ('av1', 'AV1'),
    ('vp9', 'VP9'),
    ('vc1', 'VC-1'),
    ('mpeg2', 'MPEG-2'),
    ('mpeg4', 'Xvid / DivX'),
    ('wmv', 'WMV'),
    ('old', 'Other old (FLV, RealVideo…)'),
  ];

  /// What almost no TV plays: anime's 10-bit H.264, the old AVI / WMV / Flash codecs.
  static const defaultBad = ['h264_10bit', 'mpeg4', 'wmv', 'old'];

  /// Picture-based subtitles (only these get burned in; text ones go to the TV as they are).
  static const imageSubs = {'hdmv_pgs_subtitle', 'pgssub', 'dvd_subtitle', 'dvdsub', 'dvb_subtitle', 'dvbsub', 'xsub'};

  /// The setting id a video codec falls under ('' = none of them).
  static String kindOf(String codec, String profile, String pixFmt) {
    final c = codec.toLowerCase();
    switch (c) {
      case 'h264':
        return VideoSpec(codec: c, profile: profile, pixFmt: pixFmt).tenBit ? 'h264_10bit' : '';
      case 'hevc':
      case 'av1':
      case 'vp9':
      case 'vc1':
        return c;
      case 'mpeg2video':
      case 'mpeg1video':
        return 'mpeg2';
      case 'mpeg4':
      case 'msmpeg4v1':
      case 'msmpeg4v2':
      case 'msmpeg4v3':
        return 'mpeg4';
      case 'wmv1':
      case 'wmv2':
      case 'wmv3':
        return 'wmv';
      case 'flv1':
      case 'h263':
      case 'rv10':
      case 'rv20':
      case 'rv30':
      case 'rv40':
      case 'theora':
      case 'vp6':
      case 'vp6f':
      case 'vp8':
      case 'cinepak':
      case 'svq3':
        return 'old';
    }
    return '';
  }

  /// The TV can't play this video (its kind is ticked in [bad]).
  static bool isBad(String codec, String profile, String pixFmt, Iterable<String> bad) {
    final k = kindOf(codec, profile, pixFmt);
    return k.isNotEmpty && bad.contains(k);
  }

  /// The subtitle track to burn in: a forced picture track, else the default one; -1 = none.
  /// [subs]: per track (codec, default, forced).
  static int pickBurn(List<(String, bool, bool)> subs) {
    var i = subs.indexWhere((s) => imageSubs.contains(s.$1.toLowerCase()) && s.$3);
    if (i < 0) i = subs.indexWhere((s) => imageSubs.contains(s.$1.toLowerCase()) && s.$2);
    return i;
  }

  /// The ffmpeg encoder name for [o].
  static String encoderName(VideoOut o) {
    final h = o.codec == 'h264' ? 'h264' : 'hevc';
    switch (o.encoder) {
      case 'nvenc':
      case 'qsv':
      case 'amf':
      case 'videotoolbox':
        return '${h}_${o.encoder}';
    }
    return 'libx264'; // x265 is far too slow to convert while watching
  }

  /// Which encoders work on this computer (a short test encode each; drivers and cards vary).
  static Future<List<String>> detect(String ffmpeg) async {
    final out = <String>[];
    for (final e in encoders) {
      if (e == 'cpu') continue;
      if (e == 'videotoolbox' && !Platform.isMacOS) continue;
      if (e != 'videotoolbox' && Platform.isMacOS) continue;
      try {
        final r = await Process.run(ffmpeg, [
          '-hide_banner', '-loglevel', 'error', '-nostdin',
          '-f', 'lavfi', '-i', 'testsrc2=s=640x360:r=25:d=0.4',
          '-pix_fmt', e == 'qsv' || e == 'videotoolbox' ? 'nv12' : 'yuv420p',
          '-c:v', encoderName(VideoOut(encoder: e)),
          '-f', 'null', '-',
        ]).timeout(const Duration(seconds: 20));
        if (r.exitCode == 0) out.add(e);
      } catch (_) {}
    }
    out.add('cpu');
    return out;
  }

  /// Before `-i`: decode on the graphics card too (ffmpeg falls back to the CPU for codecs the card
  /// can't decode, e.g. 10-bit H.264). Frames come back to memory, so the filters below always work.
  static List<String> inputArgs(VideoSpec? v, VideoOut o) {
    if (v == null || !v.active) return const [];
    switch (o.encoder) {
      case 'nvenc':
        return const ['-hwaccel', 'cuda'];
      case 'videotoolbox':
        return const ['-hwaccel', 'videotoolbox'];
      case 'qsv':
      case 'amf':
        return const ['-hwaccel', 'auto'];
    }
    return const [];
  }

  /// The pixel format handed to the encoder: 10-bit stays 10-bit in HEVC (HDR keeps its colours).
  static String pixFmtFor(VideoSpec v, VideoOut o) {
    if (o.codec != 'h264' && v.tenBit && o.encoder != 'cpu') return 'p010le';
    return o.encoder == 'qsv' || o.encoder == 'videotoolbox' ? 'nv12' : 'yuv420p';
  }

  /// The video part of the output: maps (with the burn-in filter) and the encoder.
  /// Without anything to do: the video copied, as before.
  static List<String> outputArgs(VideoSpec? v, VideoOut o) {
    if (v == null || !v.active) return const ['-map', '0:v:0', '-c:v', 'copy'];
    final fmt = pixFmtFor(v, o);
    final maps = v.burn >= 0
        ? ['-filter_complex', '${burnFilter(v)},format=$fmt[v]', '-map', '[v]']
        : ['-map', '0:v:0', '-vf', 'format=$fmt'];
    return [...maps, ...codecArgs(v, o, fmt)];
  }

  static List<String> codecArgs(VideoSpec v, VideoOut o, String fmt) {
    final q = switch (o.quality) { 'high' => 0, 'fast' => 2, _ => 1 };
    final hevc = o.codec != 'h264' && o.encoder != 'cpu';
    final ten = fmt == 'p010le';
    final big = v.height > 1200 || v.width > 2100; // 4K: more bits
    final cap = ['-maxrate', big ? '60M' : '25M', '-bufsize', big ? '120M' : '50M'];
    final name = encoderName(o);
    switch (o.encoder) {
      case 'nvenc':
        return [
          '-c:v', name, '-preset', const ['p6', 'p5', 'p3'][q], '-tune', 'hq',
          '-rc', 'vbr', '-cq', const ['19', '23', '27'][q], '-b:v', '0', ...cap,
          '-spatial-aq', '1', '-g', '96',
          '-profile:v', hevc ? (ten ? 'main10' : 'main') : 'high',
        ];
      case 'qsv':
        return [
          '-c:v', name, '-preset', const ['slow', 'medium', 'veryfast'][q],
          '-global_quality', const ['19', '23', '27'][q], ...cap, '-g', '96',
          if (hevc) ...['-profile:v', ten ? 'main10' : 'main'],
        ];
      case 'amf':
        final qp = const [19, 23, 27][q];
        return [
          '-c:v', name, '-quality', const ['quality', 'balanced', 'speed'][q],
          '-rc', 'cqp', '-qp_i', '$qp', '-qp_p', '${qp + 2}', if (!hevc) ...['-qp_b', '${qp + 4}'], '-g', '96',
          if (hevc && ten) ...['-profile:v', 'main10'],
        ];
      case 'videotoolbox':
        return [
          '-c:v', name, '-q:v', const ['65', '58', '50'][q], ...cap, '-g', '96',
          if (hevc) ...['-profile:v', ten ? 'main10' : 'main'], if (hevc) ...['-tag:v', 'hvc1'],
        ];
    }
    return [
      '-c:v', 'libx264', '-preset', const ['faster', 'veryfast', 'superfast'][q],
      '-crf', const ['18', '21', '24'][q], ...cap, '-g', '96', '-profile:v', 'high',
    ];
  }

  /// Draws subtitle track [VideoSpec.burn] into the picture (no output label: append to it).
  /// The track's canvas is fitted to the video's width, keeping its shape: a 16:9 PGS canvas over a
  /// cropped 2.40:1 film is centred on it (the picture padded when the canvas is taller), so the
  /// lines land where they would on a Blu-ray player. (Same rules as the server's burn-in.)
  static String burnFilter(VideoSpec v) {
    final idx = v.burn;
    final vw = v.width, vh = v.height;
    if (vw <= 0 || vh <= 0) return '[0:v:0][0:s:$idx]overlay=eof_action=pass';
    final cw = v.subWidth > 0 ? v.subWidth : vw, ch = v.subHeight > 0 ? v.subHeight : vh;
    int even(double x) {
      var n = (x + 0.5).floor();
      if (n < 2) n = 2;
      return n & ~1;
    }

    final h0 = ch * (vw / cw); // canvas height at the video's width
    final fh = (h0 + 0.5).floor() > vh ? even(h0) : vh;
    final w = even(vw.toDouble()), h = even(h0);
    final x = (vw - w) ~/ 2;
    final y = ((fh + h0) / 2 - h).toInt();
    final b = StringBuffer();
    var sub = '[0:s:$idx]';
    if (w != cw || h != ch) {
      b.write('[0:s:$idx]scale=$w:$h[ss];');
      sub = '[ss]';
    }
    var base = '[0:v:0]';
    if (fh != vh) {
      b.write('[0:v:0]pad=$vw:$fh:0:${(fh - vh) ~/ 2}[pv];');
      base = '[pv]';
    }
    b.write('$base${sub}overlay=$x:$y:eof_action=pass');
    return b.toString();
  }
}
