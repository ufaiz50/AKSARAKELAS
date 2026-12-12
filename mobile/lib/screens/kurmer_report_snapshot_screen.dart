import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_file_dialog/flutter_file_dialog.dart';
import 'package:path_provider/path_provider.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import 'report_preview_screen.dart';

/// Format NIP secara kondisional: kembalikan null bila kosong atau `"-"`
/// sehingga baris `NIP.` tidak pernah tampil kosong (`"NIP. -"`).
String? formatNipConditional(String? raw) {
  if (raw == null) return null;
  final trimmed = raw.trim();
  if (trimmed.isEmpty || trimmed == '-') return null;
  return 'NIP. $trimmed';
}

/// Layar pratinjau native Snapshot v2 E-Raport Kurikulum Merdeka (SD–SMP–SMA)
/// bergaya Terracotta & Kertas Gading dengan verifikasi SHA-256 & unduh PDF A4/F4.
class KurmerReportSnapshotScreen extends StatefulWidget {
  const KurmerReportSnapshotScreen({
    super.key,
    required this.studentId,
    required this.studentName,
    required this.academicYear,
    required this.semester,
    this.initialPaper = 'a4',
    this.initialSnapshot,
    this.getSnapshotFn,
    this.downloadPdfFn,
    this.saveFileFn,
  });

  final String studentId;
  final String studentName;
  final String academicYear;
  final int semester;
  final String initialPaper;
  final JsonMap? initialSnapshot;
  final Future<JsonMap> Function(
    String studentId, {
    required String academicYear,
    required int semester,
  })? getSnapshotFn;
  final Future<Uint8List> Function(String path, {Map<String, dynamic>? query})?
      downloadPdfFn;
  final Future<String?> Function({
    required Uint8List bytes,
    required String fileName,
  })? saveFileFn;

  @override
  State<KurmerReportSnapshotScreen> createState() =>
      _KurmerReportSnapshotScreenState();
}

class _KurmerReportSnapshotScreenState
    extends State<KurmerReportSnapshotScreen> {
  JsonMap? _snapshotPayload;
  bool _loading = false;
  String? _error;
  late String _paper;
  bool _downloading = false;

  static const _tabularStyle = TextStyle(
    fontFeatures: [FontFeature.tabularFigures()],
  );

  @override
  void initState() {
    super.initState();
    _paper = widget.initialPaper.trim().toLowerCase() == 'f4' ? 'f4' : 'a4';
    if (widget.initialSnapshot != null) {
      _snapshotPayload = widget.initialSnapshot;
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) => _load());
    }
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = widget.getSnapshotFn != null
          ? await widget.getSnapshotFn!(
              widget.studentId,
              academicYear: widget.academicYear,
              semester: widget.semester,
            )
          : await apiClient.getStudentReportSnapshot(
              widget.studentId,
              academicYear: widget.academicYear,
              semester: widget.semester,
              extraQuery: appSession.schoolQuery,
            );
      if (!mounted) return;
      setState(() => _snapshotPayload = data);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) {
        setState(() => _error = 'Gagal memuat pratinjau rapor siswa.');
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<String?> _saveBytes(Uint8List bytes, String fileName) async {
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

  Future<void> _downloadPdf({bool previewOnly = false}) async {
    if (_downloading) return;
    setState(() => _downloading = true);
    try {
      final path = '/reports/students/${widget.studentId}/pdf';
      final query = <String, dynamic>{
        'academic_year': widget.academicYear,
        'semester': widget.semester,
        'paper': _paper,
        ...appSession.schoolQuery,
      };
      final Uint8List bytes = widget.downloadPdfFn != null
          ? await widget.downloadPdfFn!(path, query: query)
          : await apiClient.downloadStudentReportPdf(
              widget.studentId,
              academicYear: widget.academicYear,
              semester: widget.semester,
              paper: _paper,
              extraQuery: appSession.schoolQuery,
            );
      if (!mounted) return;
      final safeName = safeFileName(widget.studentName);
      final fileName =
          'Rapor_${safeName}_S${widget.semester}_${_paper.toUpperCase()}.pdf';
      if (previewOnly) {
        await Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => ReportPreviewScreen(
              title: 'Rapor (${_paper.toUpperCase()}) · ${widget.studentName}',
              bytes: bytes,
              onDownload: () async {
                final saved = await _saveBytes(bytes, fileName);
                if (!mounted) return;
                if (saved == null) {
                  showSnack(context, 'Penyimpanan PDF dibatalkan.');
                } else {
                  showSnack(context, 'PDF tersimpan: $fileName');
                }
              },
            ),
          ),
        );
      } else {
        final saved = await _saveBytes(bytes, fileName);
        if (!mounted) return;
        if (saved == null) {
          showSnack(context, 'Penyimpanan PDF dibatalkan.');
        } else {
          showSnack(context, 'PDF tersimpan: $fileName');
        }
      }
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal mengunduh PDF rapor. Coba lagi.', error: true);
      }
    } finally {
      if (mounted) setState(() => _downloading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.ivory,
      appBar: AppBar(
        backgroundColor: Colors.white,
        foregroundColor: AppColors.espresso,
        surfaceTintColor: Colors.white,
        elevation: 0,
        bottom: const PreferredSize(
          preferredSize: Size.fromHeight(1),
          child: Divider(height: 1, color: AppColors.warmBorder),
        ),
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'Rapor · ${widget.studentName}',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w800,
                color: AppColors.espresso,
              ),
            ),
            Text(
              'TA ${widget.academicYear} · Semester ${widget.semester}',
              style: const TextStyle(
                fontSize: 11.5,
                color: AppColors.charcoal,
              ),
            ),
          ],
        ),
      ),
      body: SafeArea(
        child: _loading && _snapshotPayload == null
            ? const SkeletonList(rows: 5)
            : _error != null && _snapshotPayload == null
                ? ErrorState(message: _error!, onRetry: _load)
                : _buildContent(context),
      ),
    );
  }

  Widget _buildContent(BuildContext context) {
    final payload = _snapshotPayload ?? const <String, dynamic>{};
    final status = jStr(payload['status'], 'draft').toLowerCase();
    final isFinalized = status == 'finalized';
    final snapshotVerified = jBool(payload['snapshot_verified']);
    final snapshotHash = jStr(payload['snapshot_hash']);
    final hashSnippet = snapshotHash.length > 12
        ? '${snapshotHash.substring(0, 12)}…'
        : snapshotHash;

    final report = jMap(payload['report']);
    final school = jMap(report['school']);
    final student = jMap(report['student']);
    final intraGroups = jChildren(report['intrakurikuler']);
    final p5Projects = jChildren(report['p5_projects']);
    final extracurriculars = jChildren(report['extracurriculars']);
    final attendance = jMap(report['attendance']);
    final homeroomNote = jStr(report['homeroom_note']).trim();
    final promotion = jMap(report['promotion_decision']);
    final showP5 = p5Projects.isNotEmpty;

    final ekskulLetter = showP5 ? 'C' : 'B';
    final attLetter = showP5 ? 'D' : 'C';
    final noteLetter = showP5 ? 'E' : 'D';

    return RefreshIndicator(
      color: AppColors.terracotta,
      onRefresh: _load,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 32),
        children: [
          // 1. Verification Status & Paper Selector Card
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    if (isFinalized && snapshotVerified)
                      const Pill(
                        'Final & Terkunci · SHA-256 Terverifikasi',
                        tone: toneEmerald,
                        icon: Icons.verified_user_rounded,
                      )
                    else if (isFinalized && !snapshotVerified)
                      const Pill(
                        'Peringatan Integritas Snapshot',
                        tone: toneRose,
                        icon: Icons.gpp_maybe_rounded,
                      )
                    else
                      const Pill(
                        'Draf Pratinjau',
                        tone: ChipTone(
                          AppColors.terracottaSoft,
                          AppColors.terracottaBorder,
                          AppColors.terracottaDark,
                        ),
                        icon: Icons.edit_document,
                      ),
                    if (isFinalized && hashSnippet.isNotEmpty)
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 8, vertical: 4),
                        decoration: BoxDecoration(
                          color: AppColors.ivory,
                          borderRadius: BorderRadius.circular(8),
                          border: Border.all(color: AppColors.warmBorder),
                        ),
                        child: Text(
                          'SHA-256: $hashSnippet',
                          style: _tabularStyle.copyWith(
                            fontSize: 11,
                            fontFamily: 'monospace',
                            fontWeight: FontWeight.w600,
                            color: AppColors.charcoal,
                          ),
                        ),
                      ),
                  ],
                ),
                const SizedBox(height: 12),
                const Text(
                  'Ukuran Kertas Cetak / PDF',
                  style: TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w700,
                    color: AppColors.charcoal,
                  ),
                ),
                const SizedBox(height: 6),
                Row(
                  children: [
                    Expanded(
                      child: _PaperOptionButton(
                        key: const Key('paper-toggle-a4'),
                        label: 'A4 (210×297 mm)',
                        selected: _paper == 'a4',
                        onTap: () => setState(() => _paper = 'a4'),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _PaperOptionButton(
                        key: const Key('paper-toggle-f4'),
                        label: 'F4 (215×330 mm)',
                        selected: _paper == 'f4',
                        onTap: () => setState(() => _paper = 'f4'),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    Expanded(
                      child: FilledButton.icon(
                        key: const Key('snapshot-download-pdf-btn'),
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(0, 48),
                          backgroundColor: AppColors.terracotta,
                          foregroundColor: Colors.white,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(14),
                          ),
                        ),
                        onPressed:
                            _downloading ? null : () => _downloadPdf(previewOnly: false),
                        icon: _downloading
                            ? const SizedBox(
                                width: 16,
                                height: 16,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                  color: Colors.white,
                                ),
                              )
                            : const Icon(Icons.download_rounded, size: 18),
                        label: Text(
                          'Unduh PDF (${_paper.toUpperCase()})',
                          style: const TextStyle(
                              fontSize: 12.5, fontWeight: FontWeight.w700),
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(0, 48),
                        foregroundColor: AppColors.espresso,
                        side: const BorderSide(color: AppColors.warmBorder),
                        backgroundColor: AppColors.ivory,
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(14),
                        ),
                      ),
                      onPressed:
                          _downloading ? null : () => _downloadPdf(previewOnly: true),
                      icon: const Icon(Icons.picture_as_pdf_outlined, size: 18),
                      label: const Text(
                        'Buka PDF',
                        style: TextStyle(
                            fontSize: 12.5, fontWeight: FontWeight.w700),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),

          const SizedBox(height: 12),

          // 2. Identity Card
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  jStr(school['name'], 'Sekolah').toUpperCase(),
                  style: const TextStyle(
                    fontSize: 13.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.terracottaDark,
                    letterSpacing: 0.3,
                  ),
                ),
                if (jStr(school['address']).isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    '${jStr(school['address'])}${jStr(school['npsn']).isNotEmpty ? ' · NPSN: ${jStr(school['npsn'])}' : ''}',
                    style: const TextStyle(
                        fontSize: 11.5, color: AppColors.charcoal),
                  ),
                ],
                const Padding(
                  padding: EdgeInsets.symmetric(vertical: 10),
                  child: Divider(height: 1, color: AppColors.warmBorder),
                ),
                _MetaRow(
                    label: 'Nama Siswa',
                    value: jStr(student['name'], widget.studentName),
                    bold: true),
                _MetaRow(
                  label: 'NIS / NISN',
                  value:
                      '${jStr(student['nis'], '-')} / ${jStr(student['nisn'], '-')}',
                  tabular: true,
                ),
                _MetaRow(
                  label: 'Kelas / Fase',
                  value:
                      '${jStr(student['class_name'], '-')}${jStr(student['fase']).isNotEmpty ? ' · Fase ${jStr(student['fase'])}' : ''}',
                ),
                _MetaRow(
                  label: 'Semester / TA',
                  value:
                      '${jStr(report['semester_label'], 'Semester ${widget.semester}')} · ${jStr(report['academic_year'], widget.academicYear)}',
                  tabular: true,
                ),
              ],
            ),
          ),

          const SizedBox(height: 14),

          // 3. Section A: Nilai Intrakurikuler (Grouped)
          const _SectionTitle('A. Nilai Intrakurikuler'),
          const SizedBox(height: 8),
          if (intraGroups.isEmpty)
            const SoftCard(
              padding: EdgeInsets.all(14),
              child: Text(
                'Belum ada nilai intrakurikuler pada semester ini.',
                style: TextStyle(fontSize: 12.5, color: AppColors.charcoal),
              ),
            )
          else
            for (final group in intraGroups) ...[
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: SoftCard(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.symmetric(
                            horizontal: 10, vertical: 6),
                        decoration: BoxDecoration(
                          color: AppColors.ivorySubtle,
                          borderRadius: BorderRadius.circular(10),
                        ),
                        child: Text(
                          jStr(group['group_label'], 'Mata Pelajaran'),
                          style: const TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w800,
                            color: AppColors.espresso,
                          ),
                        ),
                      ),
                      const SizedBox(height: 8),
                      for (final subj in jChildren(group['subjects']))
                        _SubjectCardRow(subj: subj),
                    ],
                  ),
                ),
              ),
            ],

          // 4. Section B (Optional): Projek P5
          if (showP5) ...[
            const SizedBox(height: 4),
            const _SectionTitle(
                'B. Projek Penguatan Profil Pelajar Pancasila (P5)'),
            const SizedBox(height: 8),
            for (var i = 0; i < p5Projects.length; i++)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: _P5ProjectCard(index: i + 1, project: p5Projects[i]),
              ),
          ],

          // 5. Section C/B: Ekstrakurikuler
          const SizedBox(height: 4),
          _SectionTitle('$ekskulLetter. Ekstrakurikuler'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: extracurriculars.isEmpty
                ? const Text(
                    'Tidak ada kegiatan ekstrakurikuler tercatat.',
                    style: TextStyle(fontSize: 12.5, color: AppColors.charcoal),
                  )
                : Column(
                    children: [
                      for (var i = 0; i < extracurriculars.length; i++) ...[
                        if (i > 0)
                          const Divider(height: 16, color: AppColors.warmBorder),
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    jStr(extracurriculars[i]['activity_name'],
                                        '-'),
                                    style: const TextStyle(
                                      fontSize: 13.5,
                                      fontWeight: FontWeight.w700,
                                      color: AppColors.espresso,
                                    ),
                                  ),
                                  if (jStr(extracurriculars[i]['description'])
                                      .isNotEmpty) ...[
                                    const SizedBox(height: 3),
                                    Text(
                                      jStr(extracurriculars[i]['description']),
                                      style: const TextStyle(
                                        fontSize: 12,
                                        color: AppColors.charcoal,
                                        height: 1.4,
                                      ),
                                    ),
                                  ],
                                ],
                              ),
                            ),
                            const SizedBox(width: 8),
                            Pill(
                              jStr(extracurriculars[i]['predicate'], '-'),
                              tone: toneForScore(
                                  jStr(extracurriculars[i]['predicate'])),
                            ),
                          ],
                        ),
                      ],
                    ],
                  ),
          ),

          const SizedBox(height: 14),

          // 6. Section D/C: Ketidakhadiran
          _SectionTitle('$attLetter. Ketidakhadiran'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: Row(
              children: [
                Expanded(
                  child: _AttendanceMetric(
                    label: 'Sakit',
                    days: jInt(attendance['sick_days']),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: _AttendanceMetric(
                    label: 'Izin',
                    days: jInt(attendance['permission_days']),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: _AttendanceMetric(
                    label: 'Tanpa Ket.',
                    days: jInt(attendance['absent_days']),
                  ),
                ),
              ],
            ),
          ),

          const SizedBox(height: 14),

          // 7. Section E/D: Catatan Wali Kelas
          _SectionTitle('$noteLetter. Catatan Wali Kelas'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: Text(
              homeroomNote.isNotEmpty ? homeroomNote : '-',
              style: const TextStyle(
                fontSize: 13,
                color: AppColors.espresso,
                height: 1.5,
              ),
            ),
          ),

          // 8. Promotion / Graduation Decision (when present)
          if (promotion.isNotEmpty &&
              jStr(promotion['decision_label']).isNotEmpty) ...[
            const SizedBox(height: 14),
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: AppColors.terracottaSoft,
                borderRadius: BorderRadius.circular(18),
                border: Border.all(color: AppColors.terracottaBorder, width: 1.5),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Row(
                    children: [
                      Icon(Icons.school_rounded,
                          size: 18, color: AppColors.terracottaDark),
                      SizedBox(width: 6),
                      Text(
                        'KEPUTUSAN',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
                          color: AppColors.terracottaDark,
                          letterSpacing: 0.4,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    'Berdasarkan pencapaian seluruh kompetensi, peserta didik dinyatakan: ${jStr(promotion['decision_label'])}',
                    style: const TextStyle(
                      fontSize: 13.5,
                      fontWeight: FontWeight.w700,
                      color: AppColors.espresso,
                      height: 1.4,
                    ),
                  ),
                  if (jStr(promotion['decision_note']).isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(
                      'Catatan: ${jStr(promotion['decision_note'])}',
                      style: const TextStyle(
                        fontSize: 12,
                        color: AppColors.charcoal,
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ],

          const SizedBox(height: 14),

          // 9. Signatures with Conditional NIP (never render "NIP. -")
          const _SectionTitle('Pengesahan & Tanda Tangan'),
          const SizedBox(height: 8),
          SoftCard(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (jStr(school['report_place']).isNotEmpty ||
                    jStr(school['report_date']).isNotEmpty) ...[
                  Text(
                    [
                      jStr(school['report_place']).trim(),
                      jStr(school['report_date']).trim(),
                    ].where((s) => s.isNotEmpty).join(', '),
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      color: AppColors.charcoal,
                    ),
                  ),
                  const SizedBox(height: 10),
                ],
                _SignatureTile(
                  roleLabel: 'Orang Tua / Wali',
                  name: jStr(student['parent_name'], '-'),
                  nip: null,
                ),
                const Divider(height: 18, color: AppColors.warmBorder),
                _SignatureTile(
                  roleLabel: 'Wali Kelas',
                  name: jStr(school['homeroom_teacher_name'], '-'),
                  nip: formatNipConditional(jStr(school['homeroom_teacher_nip'])),
                ),
                const Divider(height: 18, color: AppColors.warmBorder),
                _SignatureTile(
                  roleLabel: 'Kepala Sekolah',
                  name: jStr(school['principal_name'], '-'),
                  nip: formatNipConditional(jStr(school['principal_nip'])),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _PaperOptionButton extends StatelessWidget {
  const _PaperOptionButton({
    super.key,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected ? AppColors.terracottaSoft : AppColors.ivory,
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(12),
        child: Container(
          constraints: const BoxConstraints(minHeight: 48),
          alignment: Alignment.center,
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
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
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.text);
  final String text;

  @override
  Widget build(BuildContext context) {
    return Text(
      text,
      style: const TextStyle(
        fontSize: 13.5,
        fontWeight: FontWeight.w800,
        color: AppColors.espresso,
        letterSpacing: 0.2,
      ),
    );
  }
}

class _MetaRow extends StatelessWidget {
  const _MetaRow({
    required this.label,
    required this.value,
    this.bold = false,
    this.tabular = false,
  });

  final String label;
  final String value;
  final bool bold;
  final bool tabular;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 100,
            child: Text(
              label,
              style: const TextStyle(fontSize: 12, color: AppColors.charcoal),
            ),
          ),
          const Text(': ', style: TextStyle(fontSize: 12)),
          Expanded(
            child: Text(
              value,
              style: TextStyle(
                fontSize: 12.5,
                fontWeight: bold ? FontWeight.w800 : FontWeight.w600,
                color: AppColors.espresso,
                fontFeatures: tabular ? const [FontFeature.tabularFigures()] : null,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SubjectCardRow extends StatelessWidget {
  const _SubjectCardRow({required this.subj});
  final JsonMap subj;

  @override
  Widget build(BuildContext context) {
    final score = jInt(subj['final_score_rounded']);
    final desc = jStr(subj['final_description']).trim();
    return Container(
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: AppColors.ivory,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: AppColors.warmBorder),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  jStr(subj['subject_name'], '-'),
                  style: const TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: AppColors.espresso,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                decoration: BoxDecoration(
                  color: Colors.white,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: AppColors.terracottaBorder),
                ),
                child: Text(
                  '$score',
                  style: const TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w800,
                    color: AppColors.terracottaDark,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ),
            ],
          ),
          if (desc.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              desc,
              style: const TextStyle(
                fontSize: 12,
                color: AppColors.charcoal,
                height: 1.45,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _P5ProjectCard extends StatelessWidget {
  const _P5ProjectCard({required this.index, required this.project});
  final int index;
  final JsonMap project;

  @override
  Widget build(BuildContext context) {
    final ratings = jChildren(project['dimension_ratings']);
    final notes = jStr(project['process_notes']).trim();
    return SoftCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Pill(
            jStr(project['theme'], 'Projek P5'),
            tone: const ChipTone(
              AppColors.terracottaSoft,
              AppColors.terracottaBorder,
              AppColors.terracottaDark,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            '$index. ${jStr(project['title'], '-')}',
            style: const TextStyle(
              fontSize: 14,
              fontWeight: FontWeight.w800,
              color: AppColors.espresso,
            ),
          ),
          if (jStr(project['description']).trim().isNotEmpty) ...[
            const SizedBox(height: 4),
            Text(
              jStr(project['description']).trim(),
              style: const TextStyle(
                  fontSize: 12, color: AppColors.charcoal, height: 1.4),
            ),
          ],
          if (ratings.isNotEmpty) ...[
            const SizedBox(height: 10),
            for (final rt in ratings)
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            jStr(rt['dimension'], '-'),
                            style: const TextStyle(
                              fontSize: 12.5,
                              fontWeight: FontWeight.w700,
                              color: AppColors.espresso,
                            ),
                          ),
                          if (jStr(rt['sub_element']).trim().isNotEmpty)
                            Text(
                              jStr(rt['sub_element']).trim(),
                              style: const TextStyle(
                                fontSize: 11.5,
                                color: AppColors.charcoal,
                              ),
                            ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    Pill(
                      jStr(rt['rating']).toUpperCase(),
                      tone: toneForScore(jStr(rt['rating'])),
                    ),
                  ],
                ),
              ),
          ],
          if (notes.isNotEmpty) ...[
            const SizedBox(height: 6),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: AppColors.ivory,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: AppColors.warmBorder),
              ),
              child: Text(
                'Catatan Proses: $notes',
                style: const TextStyle(
                  fontSize: 12,
                  fontStyle: FontStyle.italic,
                  color: AppColors.charcoal,
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _AttendanceMetric extends StatelessWidget {
  const _AttendanceMetric({required this.label, required this.days});
  final String label;
  final int days;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 8),
      decoration: BoxDecoration(
        color: AppColors.ivory,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: AppColors.warmBorder),
      ),
      child: Column(
        children: [
          Text(
            '$days hari',
            style: const TextStyle(
              fontSize: 15,
              fontWeight: FontWeight.w800,
              color: AppColors.espresso,
              fontFeatures: [FontFeature.tabularFigures()],
            ),
          ),
          const SizedBox(height: 2),
          Text(
            label,
            style: const TextStyle(
              fontSize: 11.5,
              fontWeight: FontWeight.w600,
              color: AppColors.charcoal,
            ),
          ),
        ],
      ),
    );
  }
}

class _SignatureTile extends StatelessWidget {
  const _SignatureTile({
    required this.roleLabel,
    required this.name,
    required this.nip,
  });

  final String roleLabel;
  final String name;
  final String? nip;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          roleLabel,
          style: const TextStyle(
            fontSize: 11.5,
            fontWeight: FontWeight.w600,
            color: AppColors.charcoal,
          ),
        ),
        const SizedBox(height: 2),
        Text(
          name.trim().isNotEmpty ? name.trim() : '-',
          style: const TextStyle(
            fontSize: 13.5,
            fontWeight: FontWeight.w800,
            color: AppColors.espresso,
          ),
        ),
        if (nip != null && nip!.isNotEmpty) ...[
          const SizedBox(height: 1),
          Text(
            nip!,
            style: const TextStyle(
              fontSize: 11.5,
              color: AppColors.charcoal,
              fontFeatures: [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ],
    );
  }
}
