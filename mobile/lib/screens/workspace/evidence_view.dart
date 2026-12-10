import 'dart:collection';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/api_client.dart';
import '../../core/json_utils.dart';
import '../../core/workspace_controller.dart';
import '../../widgets/common.dart';

typedef EvidenceBytesDownloader = Future<Uint8List> Function(String apiPath);

enum EvidenceImageStatus { idle, loading, ready, error }

@immutable
class EvidenceImageState {
  const EvidenceImageState._(this.status, [this.bytes]);

  const EvidenceImageState.idle() : this._(EvidenceImageStatus.idle);
  const EvidenceImageState.loading() : this._(EvidenceImageStatus.loading);
  const EvidenceImageState.ready(Uint8List bytes)
      : this._(EvidenceImageStatus.ready, bytes);
  const EvidenceImageState.error() : this._(EvidenceImageStatus.error);

  final EvidenceImageStatus status;
  final Uint8List? bytes;
}

/// Cache memori terbatas (LRU maks 60 entri) untuk byte foto bukti yang sudah
/// diunduh lewat `apiClient.downloadBytes` agar hemat kuota tanpa OOM,
/// dengan langganan reaktif per `apiPath` dan pembersihan lintas-tenant.
class EvidenceImageCache {
  EvidenceImageCache({EvidenceBytesDownloader? downloader})
      : _downloaderOverride = downloader;

  static const int _maxEntries = 60;
  final LinkedHashMap<String, Uint8List> _entries =
      LinkedHashMap<String, Uint8List>();
  final Map<String, Future<Uint8List>> _inflight = {};
  final Map<String, ValueNotifier<EvidenceImageState>> _notifiers = {};
  final Map<String, int> _listenerCounts = {};
  final Map<String, int> _generations = {};
  int _epoch = 0;

  EvidenceBytesDownloader? _downloaderOverride;

  @visibleForTesting
  void setDownloaderForTest(EvidenceBytesDownloader? downloader) {
    _downloaderOverride = downloader;
  }

  Future<Uint8List> _download(String apiPath) {
    final fn = _downloaderOverride ?? apiClient.downloadBytes;
    return Future.sync(() => fn(apiPath));
  }

  @visibleForTesting
  int get entryCount => _entries.length;

  @visibleForTesting
  int get inflightCount => _inflight.length;

  @visibleForTesting
  int get notifierCount => _notifiers.length;

  @visibleForTesting
  bool hasEntry(String key) => _entries.containsKey(key);

  Uint8List? get(String key) {
    final value = _entries.remove(key);
    if (value != null) _entries[key] = value;
    return value;
  }

  void put(String key, Uint8List bytes) {
    _entries.remove(key);
    _entries[key] = bytes;
    while (_entries.length > _maxEntries) {
      final evictedKey = _entries.keys.first;
      _entries.remove(evictedKey);
      _maybeDisposeNotifier(evictedKey);
    }
  }

  void remove(String key) => _entries.remove(key);

  bool _hasListeners(String apiPath) => (_listenerCounts[apiPath] ?? 0) > 0;

  void _maybeDisposeNotifier(String apiPath) {
    final notifier = _notifiers[apiPath];
    if (notifier != null &&
        !_hasListeners(apiPath) &&
        !_entries.containsKey(apiPath) &&
        !_inflight.containsKey(apiPath)) {
      notifier.dispose();
      _notifiers.remove(apiPath);
      _listenerCounts.remove(apiPath);
    }
  }

  ValueNotifier<EvidenceImageState> _ensureNotifier(String apiPath) {
    final existing = _notifiers[apiPath];
    if (existing != null) return existing;
    final cached = _entries[apiPath];
    final initial = cached != null
        ? EvidenceImageState.ready(cached)
        : (_inflight.containsKey(apiPath)
            ? const EvidenceImageState.loading()
            : const EvidenceImageState.idle());
    final notifier = ValueNotifier<EvidenceImageState>(initial);
    _notifiers[apiPath] = notifier;
    return notifier;
  }

  void _setNotifier(String apiPath, EvidenceImageState state) {
    final notifier = _notifiers[apiPath];
    if (notifier == null) return;
    if (notifier.value.status == state.status &&
        identical(notifier.value.bytes, state.bytes)) {
      return;
    }
    notifier.value = state;
  }

  ValueNotifier<EvidenceImageState> subscribe(
      String apiPath, VoidCallback listener) {
    final notifier = _ensureNotifier(apiPath);
    final cached = get(apiPath);
    if (cached != null && notifier.value.status != EvidenceImageStatus.ready) {
      notifier.value = EvidenceImageState.ready(cached);
    } else if (cached == null &&
        _inflight.containsKey(apiPath) &&
        notifier.value.status != EvidenceImageStatus.loading) {
      notifier.value = const EvidenceImageState.loading();
    }
    notifier.addListener(listener);
    _listenerCounts[apiPath] = (_listenerCounts[apiPath] ?? 0) + 1;
    return notifier;
  }

  void unsubscribe(String apiPath, VoidCallback listener) {
    final notifier = _notifiers[apiPath];
    if (notifier == null) return;
    notifier.removeListener(listener);
    final nextCount = (_listenerCounts[apiPath] ?? 1) - 1;
    if (nextCount <= 0) {
      _listenerCounts.remove(apiPath);
    } else {
      _listenerCounts[apiPath] = nextCount;
    }
    _maybeDisposeNotifier(apiPath);
  }

  void clear() {
    _epoch++;
    _entries.clear();
    _inflight.clear();
    _generations.clear();
    final toRemove = <String>[];
    for (final entry in _notifiers.entries) {
      entry.value.value = const EvidenceImageState.idle();
      if (!_hasListeners(entry.key)) {
        entry.value.dispose();
        toRemove.add(entry.key);
      }
    }
    for (final key in toRemove) {
      _notifiers.remove(key);
      _listenerCounts.remove(key);
    }
  }

  Future<Uint8List> load(String apiPath, {bool force = false}) {
    if (apiPath.isEmpty) {
      return Future<Uint8List>.error(ArgumentError.value(apiPath, 'apiPath'));
    }
    if (!force) {
      final cached = get(apiPath);
      if (cached != null) {
        _setNotifier(apiPath, EvidenceImageState.ready(cached));
        return Future<Uint8List>.value(cached);
      }
      final existing = _inflight[apiPath];
      if (existing != null) {
        _setNotifier(apiPath, const EvidenceImageState.loading());
        return existing;
      }
    } else {
      remove(apiPath);
      _inflight.remove(apiPath);
    }

    final epoch = _epoch;
    final gen = (_generations[apiPath] ?? 0) + 1;
    _generations[apiPath] = gen;
    _setNotifier(apiPath, const EvidenceImageState.loading());

    late final Future<Uint8List> future;
    future = _download(apiPath).then((bytes) {
      if (_epoch == epoch && _generations[apiPath] == gen) {
        put(apiPath, bytes);
        _setNotifier(apiPath, EvidenceImageState.ready(bytes));
      }
      return bytes;
    }, onError: (Object err, StackTrace st) {
      if (_epoch == epoch && _generations[apiPath] == gen) {
        _setNotifier(apiPath, const EvidenceImageState.error());
      }
      Error.throwWithStackTrace(err, st);
    }).whenComplete(() {
      if (identical(_inflight[apiPath], future)) {
        _inflight.remove(apiPath);
      }
      _maybeDisposeNotifier(apiPath);
    });

    _inflight[apiPath] = future;
    return future;
  }
}

final EvidenceImageCache _evidenceImageCache =
    _createDefaultEvidenceImageCache();

EvidenceImageCache _createDefaultEvidenceImageCache() {
  final cache = EvidenceImageCache();
  apiClient.addTenantClearListener(cache.clear);
  return cache;
}

/// Menghapus cache foto bukti di memori agar foto siswa tidak bertahan lintas tenant.
void clearEvidenceImageCache() {
  _evidenceImageCache.clear();
}

@visibleForTesting
EvidenceImageCache get evidenceImageCacheForTest => _evidenceImageCache;

/// Normalisasi `file_url` backend (mis. `/api/v1/student-evidences/.../file`)
/// menjadi path relatif terhadap `apiClient.baseUrl` untuk `downloadBytes`.
String _normalizeEvidencePath(String fileUrl) {
  final trimmed = fileUrl.trim();
  if (trimmed.isEmpty) return '';
  final base = apiClient.baseUrl.replaceAll(RegExp(r'/$'), '');
  if (trimmed.startsWith(base)) {
    final rest = trimmed.substring(base.length);
    return rest.startsWith('/') ? rest : '/$rest';
  }
  if (trimmed.startsWith('/api/v1/')) {
    return trimmed.substring('/api/v1'.length);
  }
  if (trimmed.startsWith('http://') || trimmed.startsWith('https://')) {
    final uri = Uri.tryParse(trimmed);
    if (uri != null) {
      var path = uri.path;
      if (path.startsWith('/api/v1/')) path = path.substring('/api/v1'.length);
      return uri.hasQuery ? '$path?${uri.query}' : path;
    }
  }
  return trimmed.startsWith('/') ? trimmed : '/$trimmed';
}

/// Widget gambar terautentikasi yang mengunduh byte melalui `apiClient.downloadBytes`
/// sehingga otomatis memakai refresh token 401 dan menyediakan tombol muat ulang.
class _AuthEvidenceImage extends StatefulWidget {
  const _AuthEvidenceImage({
    super.key,
    required this.fileUrl,
    required this.cache,
    this.fit = BoxFit.cover,
    this.compact = true,
    this.onTap,
  });

  final String fileUrl;
  final EvidenceImageCache cache;
  final BoxFit fit;
  final bool compact;
  final VoidCallback? onTap;

  @override
  State<_AuthEvidenceImage> createState() => _AuthEvidenceImageState();
}

class _AuthEvidenceImageState extends State<_AuthEvidenceImage> {
  String _apiPath = '';
  ValueNotifier<EvidenceImageState>? _notifier;
  EvidenceImageState _state = const EvidenceImageState.loading();
  bool _binding = false;

  @override
  void initState() {
    super.initState();
    _bindAndEnsureLoaded();
  }

  @override
  void didUpdateWidget(covariant _AuthEvidenceImage oldWidget) {
    super.didUpdateWidget(oldWidget);
    final nextPath = _normalizeEvidencePath(widget.fileUrl);
    if (oldWidget.cache != widget.cache ||
        oldWidget.fileUrl != widget.fileUrl ||
        nextPath != _apiPath) {
      _unbind(oldWidget.cache);
      _bindAndEnsureLoaded();
    } else if (_state.bytes == null) {
      _binding = true;
      try {
        final cached = _apiPath.isEmpty ? null : widget.cache.get(_apiPath);
        if (cached != null) {
          _state = EvidenceImageState.ready(cached);
        } else if (_notifier != null && _notifier!.value != _state) {
          _state = _notifier!.value;
        }
        if (_apiPath.isNotEmpty && _state.status == EvidenceImageStatus.idle) {
          _state = const EvidenceImageState.loading();
          _triggerLoad(_apiPath, force: false);
        }
      } finally {
        _binding = false;
      }
    }
  }

  @override
  void dispose() {
    _unbind(widget.cache);
    super.dispose();
  }

  void _onNotifierChanged() {
    if (!mounted || _notifier == null) return;
    final next = _notifier!.value;
    if (_binding) {
      _state = next;
      return;
    }
    setState(() => _state = next);
  }

  void _unbind(EvidenceImageCache cache) {
    if (_apiPath.isNotEmpty && _notifier != null) {
      cache.unsubscribe(_apiPath, _onNotifierChanged);
    }
    _notifier = null;
  }

  void _bindAndEnsureLoaded() {
    _binding = true;
    try {
      final path = _normalizeEvidencePath(widget.fileUrl);
      _apiPath = path;
      if (path.isEmpty) {
        _notifier = null;
        _state = const EvidenceImageState.error();
        return;
      }
      final notifier = widget.cache.subscribe(path, _onNotifierChanged);
      _notifier = notifier;
      final cached = widget.cache.get(path);
      if (cached != null) {
        _state = EvidenceImageState.ready(cached);
        return;
      }
      final current = notifier.value;
      if (current.status == EvidenceImageStatus.idle) {
        _state = const EvidenceImageState.loading();
        _triggerLoad(path, force: false);
      } else {
        _state = current;
      }
    } finally {
      _binding = false;
    }
  }

  void _triggerLoad(String path, {required bool force}) {
    widget.cache.load(path, force: force).then<void>(
      (_) {},
      onError: (_) {},
    );
  }

  void _retry() {
    if (_apiPath.isEmpty) return;
    setState(() => _state = const EvidenceImageState.loading());
    _triggerLoad(_apiPath, force: true);
  }

  @override
  Widget build(BuildContext context) {
    if (_state.status == EvidenceImageStatus.loading ||
        _state.status == EvidenceImageStatus.idle) {
      return Container(
        color: widget.compact ? AppColors.slate100 : Colors.black,
        alignment: Alignment.center,
        padding: widget.compact ? EdgeInsets.zero : const EdgeInsets.all(24),
        child: SizedBox(
          width: widget.compact ? 20 : 28,
          height: widget.compact ? 20 : 28,
          child: CircularProgressIndicator(
            strokeWidth: 2,
            color: widget.compact ? AppColors.emeraldDark : Colors.white70,
          ),
        ),
      );
    }
    if (_state.status == EvidenceImageStatus.error || _state.bytes == null) {
      if (widget.compact) {
        return GestureDetector(
          onTap: _retry,
          child: Container(
            color: const Color(0xFFFFF1F2),
            alignment: Alignment.center,
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
            child: const Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(Icons.refresh_rounded,
                    size: 20, color: Color(0xFFBE123C)),
                SizedBox(height: 2),
                Text(
                  'Muat ulang',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 10.5,
                    fontWeight: FontWeight.w700,
                    color: Color(0xFFBE123C),
                  ),
                ),
              ],
            ),
          ),
        );
      }
      return Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.broken_image_outlined,
                size: 40, color: Colors.white70),
            const SizedBox(height: 10),
            const Text(
              'Gagal memuat foto bukti',
              style: TextStyle(color: Colors.white, fontSize: 14),
            ),
            const SizedBox(height: 12),
            OutlinedButton.icon(
              onPressed: _retry,
              style: OutlinedButton.styleFrom(
                foregroundColor: Colors.white,
                side: const BorderSide(color: Colors.white54),
              ),
              icon: const Icon(Icons.refresh_rounded, size: 18),
              label: const Text('Coba Muat Ulang'),
            ),
          ],
        ),
      );
    }

    final img = Image.memory(
      _state.bytes!,
      fit: widget.fit,
      gaplessPlayback: true,
      errorBuilder: (_, __, ___) => GestureDetector(
        onTap: _retry,
        child: Container(
          color: AppColors.slate100,
          alignment: Alignment.center,
          child: const Icon(Icons.broken_image_outlined,
              color: AppColors.slate400),
        ),
      ),
    );
    if (widget.onTap == null) return img;
    return GestureDetector(onTap: widget.onTap, child: img);
  }
}

/// Tab 2: Foto Bukti (kamera / galeri).
class EvidenceView extends StatefulWidget {
  const EvidenceView({
    super.key,
    required this.ctrl,
    this.focusStudentId,
    @visibleForTesting this.imageCache,
  });

  final WorkspaceController ctrl;
  final String? focusStudentId;
  final EvidenceImageCache? imageCache;

  @override
  State<EvidenceView> createState() => _EvidenceViewState();
}

class _EvidenceViewState extends State<EvidenceView>
    with AutomaticKeepAliveClientMixin {
  final ImagePicker _picker = ImagePicker();
  final GlobalKey _focusKey = GlobalKey();
  String? _elementId;
  String? _scrolledFocusId;
  bool _picking = false;

  @override
  bool get wantKeepAlive => true;

  WorkspaceController get c => widget.ctrl;

  @override
  void didUpdateWidget(covariant EvidenceView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.focusStudentId != oldWidget.focusStudentId) {
      _scrolledFocusId = null;
      WidgetsBinding.instance.addPostFrameCallback((_) => _scrollToFocus());
    }
  }

  void _scrollToFocus() {
    final target = widget.focusStudentId;
    if (!mounted || target == null || target.isEmpty) return;
    if (_scrolledFocusId == target) return;
    final ctx = _focusKey.currentContext;
    if (ctx != null) {
      _scrolledFocusId = target;
      Scrollable.ensureVisible(
        ctx,
        duration: const Duration(milliseconds: 300),
        alignment: 0.15,
      );
    }
  }

  Future<void> _pick(
      StudentRow row, String elementId, ImageSource source) async {
    final key = 'ev:${row.studentId}:$elementId';
    if (_picking || c.busyKeys.contains(key)) return;
    _picking = true;
    XFile? file;
    try {
      file = await _picker.pickImage(
        source: source,
        maxWidth: 1600,
        maxHeight: 1600,
        imageQuality: 80,
      );
    } catch (_) {
      if (mounted) {
        showSnack(context,
            'Tidak dapat mengakses kamera/galeri. Periksa izin aplikasi.',
            error: true);
      }
      return;
    } finally {
      _picking = false;
    }
    if (file == null || !mounted) return;
    try {
      await c.uploadEvidence(row, elementId, file.path, fileName: file.name);
    } catch (_) {
      if (mounted) {
        showSnack(context,
            'Gagal mengunggah foto. Periksa koneksi internet lalu coba lagi.',
            error: true);
      }
    }
  }

  void _chooseSource(StudentRow row, String elementId) {
    final key = 'ev:${row.studentId}:$elementId';
    if (_picking || c.busyKeys.contains(key)) return;
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          ListTile(
            leading:
                const Icon(Icons.photo_camera, color: AppColors.emeraldDark),
            title: const Text('Kamera'),
            subtitle: const Text('Ambil foto kegiatan sekarang'),
            onTap: () {
              Navigator.of(ctx).pop();
              _pick(row, elementId, ImageSource.camera);
            },
          ),
          ListTile(
            leading: const Icon(Icons.photo_library, color: AppColors.indigo),
            title: const Text('Galeri'),
            subtitle: const Text('Pilih foto yang sudah ada'),
            onTap: () {
              Navigator.of(ctx).pop();
              _pick(row, elementId, ImageSource.gallery);
            },
          ),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final elements = c.evidenceElements;
    if (c.evidencesLoading && !c.evidencesLoaded) {
      return const SkeletonList(rows: 5);
    }
    if (c.evidencesError != null && !c.evidencesLoaded) {
      return ErrorState(
        message: c.evidencesError!,
        onRetry: () => c.ensureEvidences(force: true),
      );
    }
    if (elements.isEmpty) {
      return const EmptyState(
        title: 'Belum ada elemen',
        message:
            'Belum ada kelompok penilaian pada kelas ini, sehingga foto bukti belum bisa ditambahkan.',
        icon: Icons.photo_camera_outlined,
      );
    }
    if (_elementId == null ||
        !elements.any((e) => jStr(e['id']) == _elementId)) {
      _elementId = jStr(elements.first['id']);
    }
    final elementId = _elementId!;
    final elementTitle =
        jStr(elements.firstWhere((e) => jStr(e['id']) == elementId)['title']);

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 12, 12, 40),
      children: [
        SoftCard(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
          child: DropdownButtonHideUnderline(
            child: DropdownButton<String>(
              isExpanded: true,
              value: elementId,
              items: elements
                  .map((e) => DropdownMenuItem<String>(
                      value: jStr(e['id']),
                      child: Text(jStr(e['title']),
                          overflow: TextOverflow.ellipsis)))
                  .toList(),
              onChanged: (v) => setState(() => _elementId = v),
            ),
          ),
        ),
        const SizedBox(height: 4),
        const Padding(
          padding: EdgeInsets.symmetric(vertical: 6),
          child: Text(
              'Maksimal 3 foto untuk setiap siswa dan elemen pada satu semester.',
              style: TextStyle(fontSize: 12, color: AppColors.slate500)),
        ),
        for (var i = 0; i < c.rows.length; i++)
          _studentCard(i, c.rows[i], elementId, elementTitle),
      ],
    );
  }

  Widget _studentCard(
      int i, StudentRow row, String elementId, String elementTitle) {
    final items = c.evidencesFor(row.studentId, elementId);
    final busy = c.busyKeys.contains('ev:${row.studentId}:$elementId');
    final isFocused = row.studentId == widget.focusStudentId;
    if (isFocused) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _scrollToFocus());
    }
    return Container(
      key: isFocused ? _focusKey : null,
      margin: const EdgeInsets.only(bottom: 10),
      decoration: isFocused
          ? BoxDecoration(
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: AppColors.indigo, width: 1.8),
            )
          : null,
      child: SoftCard(
      margin: EdgeInsets.zero,
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        StudentTitle(
          index: i,
          name: row.name,
          subtitle:
              '${items.length}/3 foto · total ${c.evidenceCount(row.studentId)} foto',
          trailing: busy
              ? const SizedBox(
                  width: 22,
                  height: 22,
                  child: CircularProgressIndicator(strokeWidth: 2))
              : (items.length < 3 && !c.readOnly
                  ? FilledButton.tonalIcon(
                      style: FilledButton.styleFrom(
                          minimumSize: const Size(0, 40)),
                      onPressed: () => _chooseSource(row, elementId),
                      icon: const Icon(Icons.add_a_photo, size: 18),
                      label: const Text('Foto'),
                    )
                  : null),
        ),
        if (items.isNotEmpty) ...[
          const SizedBox(height: 10),
          for (final item in items)
            _EvidenceTile(
              key: ValueKey('ev-${entityId(item)}'),
              item: item,
              cache: widget.imageCache ?? _evidenceImageCache,
              readOnly: c.readOnly,
              title: '${row.name} · $elementTitle',
              onCaption: (text) => c.saveCaption(item, text),
              onDelete: () async {
                final ok = await confirmDialog(
                  context,
                  title: 'Hapus foto?',
                  message:
                      'Foto kegiatan milik ${row.name} akan dihapus permanen.',
                  confirmLabel: 'Ya, Hapus',
                  danger: true,
                );
                if (ok) await c.deleteEvidence(item);
              },
            ),
        ],
      ]),
    ),
    );
  }
}

class _EvidenceTile extends StatefulWidget {
  const _EvidenceTile(
      {super.key,
      required this.item,
      required this.cache,
      required this.readOnly,
      required this.title,
      required this.onCaption,
      required this.onDelete});

  final JsonMap item;
  final EvidenceImageCache cache;
  final bool readOnly;
  final String title;
  final ValueChanged<String> onCaption;
  final VoidCallback onDelete;

  @override
  State<_EvidenceTile> createState() => _EvidenceTileState();
}

class _EvidenceTileState extends State<_EvidenceTile> {
  late final TextEditingController _caption;
  late final FocusNode _focus;
  String _saved = '';

  @override
  void initState() {
    super.initState();
    _saved = jStr(widget.item['caption']);
    _caption = TextEditingController(text: _saved);
    _focus = FocusNode()..addListener(_onFocus);
  }

  void _onFocus() {
    if (_focus.hasFocus) return;
    final text = _caption.text.trim();
    if (text == _saved) return;
    _saved = text;
    widget.onCaption(text);
  }

  @override
  void dispose() {
    _focus.removeListener(_onFocus);
    _focus.dispose();
    _caption.dispose();
    super.dispose();
  }

  void _preview(String fileUrl) {
    showDialog<void>(
      context: context,
      builder: (ctx) => Dialog(
        backgroundColor: Colors.black,
        insetPadding: const EdgeInsets.all(12),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 8, 4, 0),
            child: Row(children: [
              Expanded(
                  child: Text(widget.title,
                      style: const TextStyle(color: Colors.white, fontSize: 13),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis)),
              IconButton(
                  icon: const Icon(Icons.close, color: Colors.white),
                  onPressed: () => Navigator.of(ctx).pop()),
            ]),
          ),
          Flexible(
            child: InteractiveViewer(
              child: _AuthEvidenceImage(
                key: ValueKey('preview-${entityId(widget.item)}-$fileUrl'),
                fileUrl: fileUrl,
                cache: widget.cache,
                fit: BoxFit.contain,
                compact: false,
              ),
            ),
          ),
          if (_caption.text.trim().isNotEmpty)
            Padding(
                padding: const EdgeInsets.all(10),
                child: Text(_caption.text,
                    style: const TextStyle(color: Colors.white70))),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final fileUrl = jStr(widget.item['file_url']);
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(8),
      decoration: BoxDecoration(
          border: Border.all(color: AppColors.slate200),
          borderRadius: BorderRadius.circular(14)),
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        ClipRRect(
          borderRadius: BorderRadius.circular(10),
          child: SizedBox(
            width: 104,
            height: 78,
            child: _AuthEvidenceImage(
              key: ValueKey('img-${entityId(widget.item)}-$fileUrl'),
              fileUrl: fileUrl,
              cache: widget.cache,
              fit: BoxFit.cover,
              compact: true,
              onTap: () => _preview(fileUrl),
            ),
          ),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Column(children: [
            TextField(
              controller: _caption,
              focusNode: _focus,
              enabled: !widget.readOnly,
              maxLines: 2,
              minLines: 1,
              textInputAction: TextInputAction.done,
              decoration: const InputDecoration(
                  isDense: true, hintText: 'Keterangan kegiatan anak...'),
              style: const TextStyle(fontSize: 13),
            ),
            Align(
              alignment: Alignment.centerRight,
              child: TextButton.icon(
                onPressed: widget.readOnly ? null : widget.onDelete,
                style: TextButton.styleFrom(
                    foregroundColor: const Color(0xFFBE123C),
                    visualDensity: VisualDensity.compact),
                icon: const Icon(Icons.delete_outline, size: 18),
                label: const Text('Hapus'),
              ),
            ),
          ]),
        ),
      ]),
    );
  }
}
