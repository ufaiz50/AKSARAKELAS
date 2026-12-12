import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_file_dialog/flutter_file_dialog.dart';
import 'package:path_provider/path_provider.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import 'kurmer_report_snapshot_screen.dart';
import 'report_preview_screen.dart';

/// Tab 3: kesiapan rapor per kelas, pratinjau & unduh PDF/Word.
class ReportsTab extends StatefulWidget {
  const ReportsTab({
    super.key,
    this.initialSummary,
    this.initialChecklists,
    this.getFn,
    this.downloadBytesFn,
    this.saveFileFn,
    this.roleOverride,
  });

  final JsonMap? initialSummary;
  final Map<String, JsonMap>? initialChecklists;
  final Future<dynamic> Function(String path, {Map<String, dynamic>? query})?
      getFn;
  final Future<Uint8List> Function(String path, {Map<String, dynamic>? query})?
      downloadBytesFn;
  final Future<String?> Function({
    required Uint8List bytes,
    required String fileName,
  })? saveFileFn;
  final String? roleOverride;

  @override
  State<ReportsTab> createState() => _ReportsTabState();
}

class _ReportsTabState extends State<ReportsTab> {
  JsonMap? _summary;
  bool _loading = false;
  String? _error;
  String _loadedKey = '';
  final Map<String, JsonMap> _checklists = {};
  final Set<String> _loadingChecklist = {};
  final Map<String, String> _checklistError = {};
  final Set<String> _busy = {};
  String _paper = 'a4';

  String get _effectiveRole =>
      ApiClient.normalizeRole(widget.roleOverride ?? apiClient.role);
  bool get _isSiswa => _effectiveRole == 'siswa';
  bool get _isOrangTua => _effectiveRole == 'orang_tua';
  bool get _isPortalUser => _isSiswa || _isOrangTua;

  @override
  void initState() {
    super.initState();
    if (widget.initialSummary != null) {
      _summary = widget.initialSummary;
      _loadedKey = appSession.termKey;
    }
    if (widget.initialChecklists != null) {
      _checklists.addAll(widget.initialChecklists!);
    }
    appSession.addListener(_maybeLoad);
    if (widget.initialSummary == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _maybeLoad());
    }
  }

  @override
  void dispose() {
    appSession.removeListener(_maybeLoad);
    super.dispose();
  }

  void _maybeLoad() {
    if (!mounted || !appSession.termReady) return;
    final key = appSession.termKey;
    if (key == _loadedKey || _loading) return;
    _load();
  }

  Future<void> _load() async {
    final key = appSession.termKey;
    setState(() {
      _loading = true;
      _error = null;
      _checklists.clear();
      _checklistError.clear();
    });
    try {
      final get = widget.getFn ?? apiClient.get;
      final res = await get('/reports/summary', query: {
        'semester': appSession.semesterNo,
        'academic_year': appSession.yearLabel,
        ...appSession.schoolQuery,
      });
      if (!mounted) return;
      setState(() => _summary = jObject(res));
      if (!_isPortalUser) {
        final first = jChildren(_summary?['classes']);
        if (first.isNotEmpty) _loadChecklist(jStr(first.first['class_id']));
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      _loadedKey = key;
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _loadChecklist(String classId) async {
    if (_loadingChecklist.contains(classId)) return;
    setState(() {
      _loadingChecklist.add(classId);
      _checklistError.remove(classId);
    });
    try {
      final get = widget.getFn ?? apiClient.get;
      final res = await get('/reports/classes/$classId/checklist', query: {
        'semester': appSession.semesterNo,
        'academic_year': appSession.yearLabel,
        ...appSession.schoolQuery,
      });
      if (mounted) setState(() => _checklists[classId] = jObject(res));
    } on ApiException catch (e) {
      if (mounted) setState(() => _checklistError[classId] = e.message);
    } finally {
      if (mounted) setState(() => _loadingChecklist.remove(classId));
    }
  }

  Future<_PdfFile> _fetchPdf(
      {required String studentId,
      required String studentName,
      required bool cover}) async {
    final path = cover
        ? '/reports/students/$studentId/cover-pdf'
        : '/reports/students/$studentId/pdf';
    final download = widget.downloadBytesFn ?? apiClient.downloadBytes;
    final bytes = await download(path, query: {
      'semester': appSession.semesterNo,
      'academic_year': appSession.yearLabel,
      if (!cover && appSession.isSdSmpSma) 'paper': _paper,
      ...appSession.schoolQuery,
    });
    final label = cover ? 'Sampul_Biodata' : 'Isi_Rapor';
    final paperSuffix =
        (!cover && appSession.isSdSmpSma) ? '_${_paper.toUpperCase()}' : '';
    final fileName = '${label}_${safeFileName(studentName)}$paperSuffix.pdf';
    return _PdfFile(bytes: bytes, fileName: fileName);
  }

  Future<void> _openKurmerSnapshot({
    required String studentId,
    required String studentName,
  }) {
    return Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => KurmerReportSnapshotScreen(
          studentId: studentId,
          studentName: studentName,
          academicYear: appSession.yearLabel,
          semester: appSession.semesterNo,
          initialPaper: _paper,
          downloadPdfFn: widget.downloadBytesFn,
          saveFileFn: widget.saveFileFn,
        ),
      ),
    );
  }

  Future<String?> _saveBytesToDevice(Uint8List bytes, String fileName) async {
    if (widget.saveFileFn != null) {
      return widget.saveFileFn!(bytes: bytes, fileName: fileName);
    }
    final dir = await getTemporaryDirectory();
    final file = File('${dir.path}/$fileName');
    await file.writeAsBytes(bytes, flush: true);
    return FlutterFileDialog.saveFile(
      params: SaveFileDialogParams(
        sourceFilePath: file.path,
        fileName: fileName,
      ),
    );
  }

  Future<void> _saveFile(_PdfFile pdf, {VoidCallback? onOpen}) async {
    final saved = await _saveBytesToDevice(pdf.bytes, pdf.fileName);
    if (!mounted) return;
    if (saved == null) {
      showSnack(context, 'Penyimpanan PDF dibatalkan.');
      return;
    }
    final messenger = ScaffoldMessenger.maybeOf(context);
    messenger
      ?..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(
        content: Text('PDF tersimpan: ${pdf.fileName}'),
        behavior: SnackBarBehavior.floating,
        backgroundColor: AppColors.emeraldDark,
        duration: const Duration(seconds: 6),
        action: onOpen == null
            ? null
            : SnackBarAction(
                label: 'Buka', textColor: Colors.white, onPressed: onOpen),
      ));
  }

  /// [action]: 'preview' | 'download'.
  Future<void> _runPdf({
    required String studentId,
    required String studentName,
    required bool cover,
    required String action,
  }) async {
    final key = '$action:${cover ? 'cover' : 'isi'}:$studentId';
    if (_busy.contains(key)) return;
    setState(() => _busy.add(key));
    try {
      final pdf = await _fetchPdf(
          studentId: studentId, studentName: studentName, cover: cover);
      if (!mounted) return;
      if (action == 'download') {
        await _saveFile(pdf,
            onOpen: () => _openPreview(pdf, studentName, cover));
      } else {
        await _openPreview(pdf, studentName, cover);
      }
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menyiapkan PDF. Coba lagi.', error: true);
      }
    } finally {
      if (mounted) setState(() => _busy.remove(key));
    }
  }

  Future<void> _runWord({
    required String studentId,
    required String studentName,
  }) async {
    final key = 'word:isi:$studentId';
    if (_busy.contains(key)) return;
    setState(() => _busy.add(key));
    try {
      final s = appSession;
      final download = widget.downloadBytesFn ?? apiClient.downloadBytes;
      final bytes = await download(
        '/reports/students/$studentId/docx',
        query: {
          'semester': s.semesterNo,
          'academic_year': s.yearLabel,
          ...s.schoolQuery,
        },
      );
      if (!mounted) return;
      final safeName = safeFileName(studentName);
      final safeYear = safeFileName(
        s.yearLabel.replaceAll(RegExp(r'[/\\]+'), '_'),
      );
      final fileName =
          'rapor_siswa_${safeName}_s${s.semesterNo}_$safeYear.docx';
      final saved = await _saveBytesToDevice(bytes, fileName);
      if (!mounted) return;
      if (saved == null) {
        showSnack(context, 'Penyimpanan file Word dibatalkan.');
        return;
      }
      showSnack(context, 'Word tersimpan: $fileName');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menyiapkan file Word. Coba lagi.', error: true);
      }
    } finally {
      if (mounted) setState(() => _busy.remove(key));
    }
  }

  Future<void> _openPreview(_PdfFile pdf, String studentName, bool cover) {
    return Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (_) => ReportPreviewScreen(
        title: '${cover ? 'Sampul' : 'Rapor'} · $studentName',
        bytes: pdf.bytes,
        onDownload: () => _saveFile(pdf),
      ),
    ));
  }

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    if (!s.termReady) {
      return const EmptyState(
          title: 'Pilih tahun ajaran',
          message: 'Tahun ajaran dan semester belum tersedia.',
          icon: Icons.event_outlined);
    }
    if (_loading && _summary == null) return const SkeletonList(rows: 4);
    if (_error != null && _summary == null) {
      return ErrorState(message: _error!, onRetry: _load);
    }

    final classes = jChildren(_summary?['classes']);
    final portalStudents = jChildren(_summary?['students']);
    final totals = jMap(_summary?['totals']);
    final titleText = _isSiswa
        ? 'Rapor Saya'
        : _isOrangTua
            ? 'Rapor Anak'
            : 'Cetak & Unduh Rapor';
    final subtitleText = _isPortalUser
        ? '${portalStudents.length} rapor · ${s.yearLabel} Semester ${s.semesterNo}'
        : '${jInt(totals['ready_students'])} dari ${jInt(totals['students'])} rapor siap · ${s.yearLabel} Semester ${s.semesterNo}';
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 32),
        children: [
          Text(titleText,
              style: const TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900)),
          const SizedBox(height: 2),
          Text(subtitleText,
              style:
                  const TextStyle(color: AppColors.slate500, fontSize: 12.5)),
          if (s.isSdSmpSma) ...[
            const SizedBox(height: 10),
            _paperSelectorBar(),
          ],
          const SizedBox(height: 12),
          if (_isPortalUser) ...[
            if (portalStudents.isEmpty)
              SizedBox(
                height: 260,
                child: EmptyState(
                    title: 'Belum ada data rapor',
                    message: _isOrangTua
                        ? 'Belum ada rapor anak yang tersedia pada semester ini.'
                        : 'Belum ada rapor Anda yang tersedia pada semester ini.',
                    icon: Icons.picture_as_pdf_outlined),
              )
            else
              for (final st in portalStudents) _portalStudentCard(st),
          ] else ...[
            if (classes.isEmpty)
              const SizedBox(
                height: 260,
                child: EmptyState(
                    title: 'Belum ada data rapor',
                    message: 'Belum ada siswa terdaftar pada semester ini.',
                    icon: Icons.picture_as_pdf_outlined),
              ),
            for (var i = 0; i < classes.length; i++)
              _classCard(classes[i], i == 0),
          ],
        ],
      ),
    );
  }

  Widget _paperSelectorBar() {
    Widget chip(String value, String label) {
      final selected = _paper == value;
      return Expanded(
        child: Material(
          color: selected ? AppColors.terracottaSoft : Colors.white,
          borderRadius: BorderRadius.circular(12),
          child: InkWell(
            onTap: () => setState(() => _paper = value),
            borderRadius: BorderRadius.circular(12),
            child: Container(
              constraints: const BoxConstraints(minHeight: 48),
              alignment: Alignment.center,
              padding: const EdgeInsets.symmetric(horizontal: 10),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(12),
                border: Border.all(
                  color: selected ? AppColors.terracotta : AppColors.warmBorder,
                  width: selected ? 1.5 : 1,
                ),
              ),
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: selected ? AppColors.terracottaDark : AppColors.charcoal,
                ),
              ),
            ),
          ),
        ),
      );
    }

    return SoftCard(
      padding: const EdgeInsets.all(10),
      child: Row(
        children: [
          const Padding(
            padding: EdgeInsets.only(left: 4, right: 10),
            child: Text(
              'Kertas:',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w700,
                color: AppColors.charcoal,
              ),
            ),
          ),
          chip('a4', 'A4 (210×297)'),
          const SizedBox(width: 8),
          chip('f4', 'F4 (215×330)'),
        ],
      ),
    );
  }

  /// Kartu rapor per siswa untuk peran `siswa` & `orang_tua` langsung dari
  /// payload `GET /reports/summary` (tanpa memanggil endpoint staf/kelas).
  Widget _portalStudentCard(JsonMap st) {
    final id = jStr(st['student_id']);
    final name = jStr(st['student_name'], 'Siswa');
    final className = jStr(st['class_name']);
    final finalized = jBool(st['finalized']);
    final pct = jInt(st['completeness_pct']).clamp(0, 100);
    final complete = finalized || pct >= 100;
    final badgeLabel = finalized
        ? 'Final'
        : complete
            ? 'Siap Cetak'
            : 'Progres $pct%';
    final badgeTone = finalized
        ? toneIndigo
        : complete
            ? toneEmerald
            : toneAmber;
    final badgeIcon = finalized
        ? Icons.verified_rounded
        : complete
            ? Icons.check
            : Icons.info_outline;

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: SoftCard(
        padding: const EdgeInsets.all(14),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(name,
                      style: const TextStyle(
                          fontWeight: FontWeight.w800,
                          fontSize: 15,
                          color: AppColors.slate900)),
                  if (className.isNotEmpty) ...[
                    const SizedBox(height: 3),
                    Text(className,
                        style: const TextStyle(
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                            color: AppColors.slate500)),
                  ],
                ],
              ),
            ),
            const SizedBox(width: 8),
            Pill(badgeLabel, tone: badgeTone, icon: badgeIcon),
          ]),
          const SizedBox(height: 12),
          _pdfSection(
              id: id,
              name: name,
              cover: false,
              title: 'Isi Rapor',
              icon: Icons.description_outlined),
          const SizedBox(height: 10),
          _pdfSection(
              id: id,
              name: name,
              cover: true,
              title: 'Sampul & Biodata',
              icon: Icons.menu_book_outlined),
        ]),
      ),
    );
  }

  Widget _classCard(JsonMap cls, bool first) {
    final classId = jStr(cls['class_id']);
    final total = jInt(cls['total_students']);
    final ready = jInt(cls['ready_students']);
    final pct = jInt(cls['completeness_pct']);
    final checklist = _checklists[classId];
    final loadingList = _loadingChecklist.contains(classId);
    final err = _checklistError[classId];
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: SoftCard(
        padding: EdgeInsets.zero,
        child: Theme(
          data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
          child: ExpansionTile(
            key: PageStorageKey('class-$classId'),
            initiallyExpanded: first,
            tilePadding:
                const EdgeInsets.symmetric(horizontal: 14, vertical: 4),
            childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
            shape: const Border(),
            collapsedShape: const Border(),
            onExpansionChanged: (open) {
              if (open && checklist == null) _loadChecklist(classId);
            },
            title: Text(jStr(cls['class_name']),
                style:
                    const TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    ClipRRect(
                      borderRadius: BorderRadius.circular(6),
                      child: LinearProgressIndicator(
                        value: pct.clamp(0, 100) / 100,
                        minHeight: 6,
                        backgroundColor: AppColors.slate100,
                        color: AppColors.emerald,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text('$ready/$total siap · $pct% lengkap',
                        style: const TextStyle(
                            fontSize: 12, color: AppColors.slate600)),
                  ]),
            ),
            children: [
              if (loadingList)
                const Padding(
                    padding: EdgeInsets.all(16),
                    child: Center(child: CircularProgressIndicator()))
              else if (err != null)
                Column(children: [
                  InfoBanner(
                      message: err, icon: Icons.cloud_off, tone: toneRose),
                  OutlinedButton.icon(
                      onPressed: () => _loadChecklist(classId),
                      icon: const Icon(Icons.refresh),
                      label: const Text('Coba Lagi')),
                ])
              else if (checklist == null)
                const SizedBox.shrink()
              else ...[
                if (checklist['school_complete'] == false)
                  InfoBanner(
                    message:
                        'Profil sekolah belum lengkap: ${jChildren(checklist['missing_school_fields']).isEmpty ? (checklist['missing_school_fields'] is List ? (checklist['missing_school_fields'] as List).join(', ') : '-') : '-'}',
                  ),
                for (final st in jChildren(checklist['students']))
                  _studentRow(st),
              ],
            ],
          ),
        ),
      ),
    );
  }

  Widget _studentRow(JsonMap st) {
    final id = jStr(st['student_id']);
    final name = jStr(st['student_name'], 'Siswa');
    final complete = jBool(st['complete']);
    final missing = (st['missing'] is List)
        ? (st['missing'] as List).map((e) => e.toString()).toList()
        : <String>[];
    return Container(
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: complete ? const Color(0xFFF0FDF4) : AppColors.slate50,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(
            color: complete ? const Color(0xFFBBF7D0) : AppColors.slate200),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(
              child: Text(name,
                  style: const TextStyle(
                      fontWeight: FontWeight.w700, fontSize: 14))),
          Pill(complete ? 'Lengkap' : 'Kurang',
              tone: complete ? toneEmerald : toneAmber,
              icon: complete ? Icons.check : Icons.info_outline),
        ]),
        if (!complete && missing.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final item in missing)
                  Pill('Belum: $item', tone: toneRose),
              ],
            ),
          ),
        const SizedBox(height: 12),
        _pdfSection(
            id: id,
            name: name,
            cover: false,
            title: 'Isi Rapor',
            icon: Icons.description_outlined),
        const SizedBox(height: 10),
        _pdfSection(
            id: id,
            name: name,
            cover: true,
            title: 'Sampul & Biodata',
            icon: Icons.menu_book_outlined),
      ]),
    );
  }

  Widget _pdfSection(
      {required String id,
      required String name,
      required bool cover,
      required String title,
      required IconData icon}) {
    final kind = cover ? 'cover' : 'isi';
    Widget actionBtn({
      required String action,
      required String label,
      required IconData ic,
      required VoidCallback onTap,
      bool primary = false,
    }) {
      final busy = _busy.contains('$action:$kind:$id');
      final anyBusy = _busy.any((k) => k.endsWith(':$kind:$id'));
      final iconW = busy
          ? SizedBox(
              width: 15,
              height: 15,
              child: CircularProgressIndicator(
                  strokeWidth: 2,
                  color: primary ? Colors.white : AppColors.emerald))
          : Icon(ic, size: 16);
      final child = Row(
        mainAxisSize: MainAxisSize.min,
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          iconW,
          const SizedBox(width: 4),
          Flexible(
            child: Text(label,
                maxLines: 1,
                softWrap: false,
                overflow: TextOverflow.ellipsis,
                style:
                    const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700)),
          ),
        ],
      );
      const pad = EdgeInsets.symmetric(horizontal: 6);
      const size = Size(0, 48);
      return Expanded(
        child: primary
            ? FilledButton(
                style: FilledButton.styleFrom(minimumSize: size, padding: pad),
                onPressed: anyBusy ? null : onTap,
                child: child)
            : OutlinedButton(
                style: OutlinedButton.styleFrom(
                    minimumSize: size,
                    padding: pad,
                    backgroundColor: Colors.white),
                onPressed: anyBusy ? null : onTap,
                child: child),
      );
    }

    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Row(children: [
        Icon(icon, size: 16, color: AppColors.slate600),
        const SizedBox(width: 6),
        Text(title,
            style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w800,
                color: AppColors.slate700)),
      ]),
      const SizedBox(height: 6),
      if (!cover && appSession.isSdSmpSma)
        Row(children: [
          actionBtn(
            action: 'snapshot',
            label: 'Lihat Rapor',
            ic: Icons.visibility_outlined,
            primary: true,
            onTap: () => _openKurmerSnapshot(studentId: id, studentName: name),
          ),
          const SizedBox(width: 6),
          actionBtn(
            action: 'download',
            label: 'PDF (${_paper.toUpperCase()})',
            ic: Icons.download_rounded,
            onTap: () => _runPdf(
                studentId: id,
                studentName: name,
                cover: false,
                action: 'download'),
          ),
        ])
      else
        Row(children: [
          actionBtn(
            action: 'preview',
            label: 'Preview',
            ic: Icons.visibility_outlined,
            primary: true,
            onTap: () => _runPdf(
                studentId: id,
                studentName: name,
                cover: cover,
                action: 'preview'),
          ),
          const SizedBox(width: 6),
          if (cover)
            actionBtn(
              action: 'download',
              label: 'Unduh',
              ic: Icons.download_rounded,
              onTap: () => _runPdf(
                  studentId: id,
                  studentName: name,
                  cover: true,
                  action: 'download'),
            )
          else ...[
            actionBtn(
              action: 'download',
              label: 'PDF',
              ic: Icons.download_rounded,
              onTap: () => _runPdf(
                  studentId: id,
                  studentName: name,
                  cover: false,
                  action: 'download'),
            ),
            const SizedBox(width: 6),
            actionBtn(
              action: 'word',
              label: 'Word',
              ic: Icons.description_outlined,
              onTap: () => _runWord(studentId: id, studentName: name),
            ),
          ],
        ]),
    ]);
  }
}

class _PdfFile {
  const _PdfFile({required this.bytes, required this.fileName});

  final Uint8List bytes;
  final String fileName;
}
