// A small Matroska (MKV) reader for subtitles in files on this device, the way VLC or
// KMPlayer read them: the track list and, for a stretch of time, the blocks of the subtitle
// tracks. It jumps near the start through the Cues index and then walks the clusters reading
// only block headers — video and audio are skipped, not read — in a background isolate.
import 'dart:io';
import 'dart:isolate';
import 'dart:typed_data';

class MkvTrack {
  MkvTrack(this.number, this.type, this.codec, this.private, this.lang, this.name, this.compAlgo, this.compSettings);
  final int number, type; // type 17 = subtitles
  final String codec, lang, name; // codec: "S_HDMV/PGS", "S_VOBSUB", "S_TEXT/ASS", "S_TEXT/SSA", "S_TEXT/UTF8"…
  final Uint8List? private;
  final int? compAlgo; // ContentCompression: 0 zlib, 3 header stripping
  final Uint8List? compSettings;
  bool get isSubtitle => type == 17;
}

class MkvBlock {
  MkvBlock(this.track, this.time, this.duration, this.data);
  final int track;
  final int time; // ms
  final int? duration; // ms
  final Uint8List data; // decompressed
}

/// The tracks of a Matroska file (throws if it isn't one).
Future<List<MkvTrack>> mkvTracks(String path) => Isolate.run(() => _Mkv(path).tracksOnly());

/// The blocks of [tracks] with times in [fromMs, toMs).
Future<List<MkvBlock>> mkvBlocks(String path, Set<int> tracks, int fromMs, int toMs) =>
    Isolate.run(() => _Mkv(path).blocks(tracks, fromMs, toMs));

const _ebml = 0x1A45DFA3, _segment = 0x18538067, _seekHead = 0x114D9B74, _seek = 0x4DBB, _seekId = 0x53AB, _seekPos = 0x53AC;
const _info = 0x1549A966, _scale = 0x2AD7B1, _tracks = 0x1654AE6B, _entry = 0xAE, _num = 0xD7, _type = 0x83, _codec = 0x86;
const _priv = 0x63A2, _lang = 0x22B59C, _name = 0x536E, _encs = 0x6D80, _enc = 0x6240, _comp = 0x5034, _compAlgo = 0x4254, _compSet = 0x4255;
const _cues = 0x1C53BB6B, _cuePoint = 0xBB, _cueTime = 0xB3, _cueTrackPos = 0xB7, _cueClusterPos = 0xF1;
const _cluster = 0x1F43B675, _clusterTs = 0xE7, _simpleBlock = 0xA3, _blockGroup = 0xA0, _block = 0xA1, _blockDur = 0x9B;
const _topLevel = {_seekHead, _info, _tracks, _cues, _cluster, 0x1941A469, 0x1043A770, 0x1254C367}; // + attachments, chapters, tags

class _El {
  _El(this.at, this.id, this.size, this.data);
  final int at; // where its header starts
  final int id;
  final int? size; // null: unknown
  final int data; // where its contents start
  int get end => data + (size ?? 0);
}

class _Mkv {
  _Mkv(String path) : f = File(path).openSync();
  final RandomAccessFile f;
  late final int fileLen = f.lengthSync();

  // a small read cache: block headers are read a few bytes at a time
  Uint8List _buf = Uint8List(0);
  int _bufAt = -1;

  Uint8List _read(int at, int n) {
    if (_bufAt >= 0 && at >= _bufAt && at + n <= _bufAt + _buf.length) {
      return Uint8List.sublistView(_buf, at - _bufAt, at - _bufAt + n);
    }
    if (n > 4096) {
      f.setPositionSync(at);
      return f.readSync(n);
    }
    f.setPositionSync(at);
    _buf = f.readSync(4096);
    _bufAt = at;
    return Uint8List.sublistView(_buf, 0, n < _buf.length ? n : _buf.length);
  }

  int _byte(int at) {
    final b = _read(at, 1);
    if (b.isEmpty) throw const FormatException('unexpected end of file');
    return b[0];
  }

  /// An element header at [at]: id (with its marker bits), size, where the data starts.
  _El _el(int at) {
    final b0 = _byte(at);
    var idLen = 1;
    while (idLen <= 4 && (b0 & (0x80 >> (idLen - 1))) == 0) {
      idLen++;
    }
    if (idLen > 4) throw FormatException('bad element id at $at');
    var id = 0;
    final ib = _read(at, idLen);
    for (final x in ib) {
      id = id << 8 | x;
    }
    final s0 = _byte(at + idLen);
    var sLen = 1;
    while (sLen <= 8 && (s0 & (0x80 >> (sLen - 1))) == 0) {
      sLen++;
    }
    if (sLen > 8) throw FormatException('bad element size at $at');
    final sb = _read(at + idLen, sLen);
    var size = sb[0] & ((0xFF >> sLen));
    var allOnes = size == (0xFF >> sLen);
    for (var i = 1; i < sLen; i++) {
      size = size << 8 | sb[i];
      if (sb[i] != 0xFF) allOnes = false;
    }
    return _El(at, id, allOnes ? null : size, at + idLen + sLen);
  }

  int _uint(_El e) {
    var v = 0;
    for (final x in _read(e.data, e.size ?? 0)) {
      v = v << 8 | x;
    }
    return v;
  }

  Uint8List _bytes(_El e) => Uint8List.fromList(_read(e.data, e.size ?? 0));

  /// Children of [e] (or of the range [from, to)).
  Iterable<_El> _children(int from, int to) sync* {
    var p = from;
    while (p < to) {
      final c = _el(p);
      yield c;
      if (c.size == null) return;
      p = c.end;
    }
  }

  late int _segData; // where the Segment's contents start (positions in SeekHead and Cues count from here)
  int _scaleNs = 1000000;
  final _trackList = <MkvTrack>[];
  final _cuePoints = <(int, int)>[]; // (time in ticks, cluster position)
  int? _firstCluster;

  void _header() {
    final h = _el(0);
    if (h.id != _ebml) throw const FormatException('not a Matroska file');
    final seg = _el(h.end);
    if (seg.id != _segment) throw const FormatException('no Segment');
    _segData = seg.data;
    final segEnd = seg.size == null ? fileLen : seg.end;
    // the top-level elements before the first cluster; SeekHead says where the rest are
    final where = <int, int>{};
    for (final c in _children(_segData, segEnd)) {
      if (c.id == _cluster) {
        _firstCluster = c.at;
        break;
      }
      where.putIfAbsent(c.id, () => c.at);
      if (c.id == _seekHead) {
        for (final s in _children(c.data, c.end)) {
          if (s.id != _seek) continue;
          int? id, pos;
          for (final x in _children(s.data, s.end)) {
            if (x.id == _seekId) id = _uint(x);
            if (x.id == _seekPos) pos = _uint(x);
          }
          if (id != null && pos != null) where.putIfAbsent(id, () => _segData + pos!);
        }
      }
    }
    final info = where[_info];
    if (info != null) {
      final e = _el(info);
      for (final c in _children(e.data, e.end)) {
        if (c.id == _scale) _scaleNs = _uint(c);
      }
    }
    final tracks = where[_tracks];
    if (tracks != null) {
      final e = _el(tracks);
      for (final t in _children(e.data, e.end)) {
        if (t.id != _entry) continue;
        var number = 0, type = 0;
        var codec = '', lang = 'eng', name = '';
        Uint8List? priv, compSet;
        int? algo;
        for (final c in _children(t.data, t.end)) {
          switch (c.id) {
            case _num:
              number = _uint(c);
            case _type:
              type = _uint(c);
            case _codec:
              codec = String.fromCharCodes(_bytes(c)).replaceAll('\x00', '');
            case _priv:
              priv = _bytes(c);
            case _lang:
              lang = String.fromCharCodes(_bytes(c)).replaceAll('\x00', '');
            case _name:
              name = String.fromCharCodes(_bytes(c)).replaceAll('\x00', '');
            case _encs:
              for (final enc in _children(c.data, c.end)) {
                if (enc.id != _enc) continue;
                for (final x in _children(enc.data, enc.end)) {
                  if (x.id != _comp) continue;
                  algo = 0;
                  for (final y in _children(x.data, x.end)) {
                    if (y.id == _compAlgo) algo = _uint(y);
                    if (y.id == _compSet) compSet = _bytes(y);
                  }
                }
              }
          }
        }
        _trackList.add(MkvTrack(number, type, codec, priv, lang, name, algo, compSet));
      }
    }
    final cues = where[_cues];
    if (cues != null) {
      try {
        final e = _el(cues);
        for (final cp in _children(e.data, e.end)) {
          if (cp.id != _cuePoint) continue;
          int? t, pos;
          for (final c in _children(cp.data, cp.end)) {
            if (c.id == _cueTime) t = _uint(c);
            if (c.id == _cueTrackPos) {
              for (final x in _children(c.data, c.end)) {
                if (x.id == _cueClusterPos) pos ??= _uint(x);
              }
            }
          }
          if (t != null && pos != null) _cuePoints.add((t, _segData + pos));
        }
        _cuePoints.sort((a, b) => a.$1.compareTo(b.$1));
      } catch (_) {
        _cuePoints.clear(); // a broken index: walk from the start
      }
    }
    _segEnd = segEnd;
  }

  late int _segEnd;

  List<MkvTrack> tracksOnly() {
    try {
      _header();
      return _trackList;
    } finally {
      f.closeSync();
    }
  }

  List<MkvBlock> blocks(Set<int> tracks, int fromMs, int toMs) {
    try {
      _header();
      final byNum = {for (final t in _trackList) t.number: t};
      final ticksPerMs = 1000000 / _scaleNs;
      // the last cue at or before the start (cue times are in ticks)
      int? start = _firstCluster;
      for (final c in _cuePoints) {
        if (c.$1 / ticksPerMs <= fromMs) {
          start = c.$2;
        } else {
          break;
        }
      }
      start ??= _segData;
      final out = <MkvBlock>[];
      var p = start;
      while (p < _segEnd && p < fileLen) {
        final e = _el(p);
        if (e.id == _cluster) {
          final more = _readCluster(e, tracks, byNum, ticksPerMs, fromMs, toMs, out);
          p = more;
          if (p < 0) break; // past the end of the stretch
          continue;
        }
        if (e.size == null) break;
        p = e.end;
      }
      return out;
    } finally {
      f.closeSync();
    }
  }

  /// Reads one cluster; returns where the next element starts, or -1 once past [toMs].
  int _readCluster(_El c, Set<int> tracks, Map<int, MkvTrack> byNum, double ticksPerMs, int fromMs, int toMs, List<MkvBlock> out) {
    var ts = 0;
    var p = c.data;
    final end = c.size == null ? _segEnd : c.end;
    while (p < end && p < fileLen) {
      final e = _el(p);
      if (c.size == null && _topLevel.contains(e.id)) return p; // unknown size: ends where the next top-level element starts
      if (e.id == _clusterTs) {
        ts = _uint(e);
        if (ts / ticksPerMs > toMs) return -1;
      } else if (e.id == _simpleBlock) {
        _blockAt(e.data, e.size!, null, ts, tracks, byNum, ticksPerMs, fromMs, toMs, out);
      } else if (e.id == _blockGroup) {
        int? at, len, dur;
        for (final g in _children(e.data, e.end)) {
          if (g.id == _block) {
            at = g.data;
            len = g.size;
          }
          if (g.id == _blockDur) dur = _uint(g);
        }
        if (at != null && len != null) _blockAt(at, len, dur, ts, tracks, byNum, ticksPerMs, fromMs, toMs, out);
      }
      if (e.size == null) break;
      p = e.end;
    }
    return end;
  }

  void _blockAt(int at, int len, int? dur, int clusterTs, Set<int> tracks, Map<int, MkvTrack> byNum, double ticksPerMs,
      int fromMs, int toMs, List<MkvBlock> out) {
    // track number (vint), relative time (int16), flags
    final b0 = _byte(at);
    var n = 1;
    while (n <= 8 && (b0 & (0x80 >> (n - 1))) == 0) {
      n++;
    }
    final hb = _read(at, n + 3);
    var track = hb[0] & (0xFF >> n);
    for (var i = 1; i < n; i++) {
      track = track << 8 | hb[i];
    }
    if (!tracks.contains(track)) return; // video, audio: skipped without reading
    var rel = hb[n] << 8 | hb[n + 1];
    if (rel >= 0x8000) rel -= 0x10000;
    final flags = hb[n + 2];
    if (flags & 0x06 != 0) return; // laced: subtitles never are
    final ms = ((clusterTs + rel) / ticksPerMs).round();
    if (ms < fromMs || ms >= toMs) return;
    var data = Uint8List.fromList(_read(at + n + 3, len - n - 3));
    final t = byNum[track];
    if (t?.compAlgo == 0) {
      try {
        data = Uint8List.fromList(zlib.decode(data));
      } catch (_) {
        return;
      }
    } else if (t?.compAlgo == 3 && t?.compSettings != null) {
      data = Uint8List.fromList([...t!.compSettings!, ...data]);
    }
    out.add(MkvBlock(track, ms, dur == null ? null : (dur / ticksPerMs).round(), data));
  }
}
