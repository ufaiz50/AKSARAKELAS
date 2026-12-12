import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_file_dialog/flutter_file_dialog.dart';
import 'package:image_picker/image_picker.dart';
import 'package:path_provider/path_provider.dart';
import 'package:url_launcher/url_launcher.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import 'cbt_exam_screen.dart';
import 'report_preview_screen.dart';

String _stripHtml(String raw) {
  return raw
      .replaceAll(RegExp(r'<br\s*/?>', caseSensitive: false), '\n')
      .replaceAll(RegExp(r'</p\s*>', caseSensitive: false), '\n\n')
      .replaceAll(RegExp(r'<[^>]*>'), '')
      .replaceAll('&nbsp;', ' ')
      .replaceAll('&amp;', '&')
      .replaceAll('&lt;', '<')
      .replaceAll('&gt;', '>')
      .trim();
}

String _shortDateTime(String raw) {
  final parsed = DateTime.tryParse(raw)?.toLocal();
  if (parsed == null) return raw.isEmpty ? '-' : raw;
  final hh = parsed.hour.toString().padLeft(2, '0');
  final mm = parsed.minute.toString().padLeft(2, '0');
  return '${formatIndoShortDate(parsed)} · $hh:$mm';
}

/// Menormalkan string tanggal presensi (mis. `2026-12-10T00:00:00Z`) ke `YYYY-MM-DD`.
String formatSessionDateIso(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) return '-';
  final tIdx = trimmed.indexOf('T');
  if (tIdx >= 10) return trimmed.substring(0, 10);
  final spIdx = trimmed.indexOf(' ');
  if (spIdx >= 10) return trimmed.substring(0, 10);
  if (trimmed.length >= 10 &&
      RegExp(r'^\d{4}-\d{2}-\d{2}').hasMatch(trimmed)) {
    return trimmed.substring(0, 10);
  }
  return trimmed;
}

String _formatFileSize(int bytes) {
  if (bytes <= 0) return '';
  if (bytes < 1024) return '$bytes B';
  if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
  return '${(bytes / (1024 * 1024)).toStringAsFixed(1)} MB';
}

String _shortMimeLabel(String mimeType) {
  final lower = mimeType.toLowerCase();
  if (lower == 'application/pdf') return 'PDF';
  if (lower.contains('wordprocessingml')) return 'DOCX';
  if (lower == 'image/jpeg' || lower == 'image/jpg') return 'JPG';
  if (lower == 'image/png') return 'PNG';
  if (lower == 'image/webp') return 'WEBP';
  if (lower.startsWith('image/')) return 'GAMBAR';
  return 'BERKAS';
}

List<Map<String, dynamic>> _parseRubricItems(dynamic raw) {
  dynamic decoded = raw;
  if (raw is String) {
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return const [];
    try {
      decoded = jsonDecode(trimmed);
    } catch (_) {
      return const [];
    }
  }
  if (decoded is! List) return const [];
  final out = <Map<String, dynamic>>[];
  for (final item in decoded) {
    if (item is Map) {
      final m = Map<String, dynamic>.from(item);
      final criterion = jStr(m['criterion'], jStr(m['title']));
      final maxPts = jDouble(m['max_points']) ?? jDouble(m['points']) ?? 0;
      if (criterion.isNotEmpty || maxPts > 0) {
        out.add({'criterion': criterion, 'max_points': maxPts});
      }
    }
  }
  return out;
}

void _showAuthenticatedMediaSheet(
  BuildContext context, {
  required ApiClient client,
  required String mediaId,
  String? title,
  String? fileName,
  String? mimeType,
}) {
  showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    backgroundColor: Colors.white,
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
    ),
    builder: (_) => _AuthenticatedMediaViewerSheet(
      client: client,
      mediaId: mediaId,
      title: title,
      fileName: fileName,
      mimeType: mimeType,
    ),
  );
}

/// Ruang Kelas Virtual Mobile: Stream, Materi, Tugas & Penilaian, Presensi Sesi.
class LmsClassroomDetailScreen extends StatefulWidget {
  const LmsClassroomDetailScreen({
    super.key,
    required this.taId,
    required this.subjectTitle,
    this.className = '',
    this.client,
  });

  final String taId;
  final String subjectTitle;
  final String className;
  final ApiClient? client;

  @override
  State<LmsClassroomDetailScreen> createState() =>
      _LmsClassroomDetailScreenState();
}

class _LmsClassroomDetailScreenState extends State<LmsClassroomDetailScreen> {
  JsonMap _classroom = {};
  List<JsonMap> _modules = [];
  List<JsonMap> _materials = [];
  List<JsonMap> _announcements = [];
  List<JsonMap> _assignments = [];
  List<JsonMap> _cbtExams = [];
  List<JsonMap> _attendanceSessions = [];
  final Set<String> _completedMaterialIds = {};

  bool _loading = true;
  String? _error;

  ApiClient get _client => widget.client ?? apiClient;
  bool get _canWrite => _client.isStaffWrite;
  bool get _isLearner => _client.isSiswa || _client.isOrangTua;

  @override
  void initState() {
    super.initState();
    _loadAll();
  }

  Future<void> _loadAll() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await Future.wait<dynamic>([
        _client.getLmsClassroomDetail(widget.taId),
        _client.getLmsAssignments(widget.taId),
        _client
            .getClassroomCbtExams(widget.taId)
            .catchError((_) => <JsonMap>[]),
      ]);
      final detail = results[0] as JsonMap;
      final classroom = jMap(detail['classroom']);
      final classId = jStr(classroom['class_id']);
      final ayId = jStr(classroom['academic_year_id']);
      final semId = jStr(classroom['semester_id']);

      List<JsonMap> attSessions = [];
      if (classId.isNotEmpty) {
        try {
          final allAtt = await _client.getLmsAttendanceSessions(query: {
            'class_id': classId,
            if (ayId.isNotEmpty) 'academic_year_id': ayId,
            if (semId.isNotEmpty) 'semester_id': semId,
          });
          attSessions = allAtt.where((s) {
            final taRef = jStr(s['teaching_assignment_id']);
            return jStr(s['scope']) == 'homeroom_daily' ||
                taRef.isEmpty ||
                taRef == widget.taId;
          }).toList();
        } catch (_) {
          attSessions = [];
        }
      }

      final completedRaw = detail['completed_material_ids'];
      final hydratedCompleted = <String>{};
      if (completedRaw is List) {
        for (final entry in completedRaw) {
          final id = entry?.toString().trim() ?? '';
          if (id.isNotEmpty) hydratedCompleted.add(id);
        }
      }

      if (!mounted) return;
      setState(() {
        _classroom = classroom;
        _modules = jList(detail['modules']);
        _materials = jList(detail['materials']);
        _announcements = jList(detail['announcements']);
        _assignments = results[1] as List<JsonMap>;
        _cbtExams = results[2] as List<JsonMap>;
        _attendanceSessions = attSessions;
        _completedMaterialIds
          ..clear()
          ..addAll(hydratedCompleted);
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat detail kelas.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _markMaterialDone(String materialId) async {
    try {
      await _client.markMaterialProgress(materialId, status: 'completed');
      if (!mounted) return;
      setState(() => _completedMaterialIds.add(materialId));
      showSnack(context, 'Materi ditandai selesai.');
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  Future<void> _openExternalUrl(String rawUrl) async {
    final uri = Uri.tryParse(rawUrl.trim());
    if (uri == null || (uri.scheme != 'http' && uri.scheme != 'https')) {
      showSnack(context, 'Tautan tidak valid.', error: true);
      return;
    }
    await launchUrl(uri, mode: LaunchMode.externalApplication);
  }

  void _openStudentSubmissionSheet(JsonMap asgn, {bool readOnly = false}) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _StudentSubmissionSheet(
        assignment: asgn,
        client: _client,
        readOnly: readOnly,
        onSubmitted: _loadAll,
      ),
    );
  }

  void _openTeacherGradingSheet(JsonMap asgn) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _TeacherGradingSheet(
        assignment: asgn,
        client: _client,
        canWrite: _canWrite,
      ),
    );
  }

  void _openAttendanceSessionSheet(JsonMap sess) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _AttendanceSessionSheet(
        session: sess,
        classId: jStr(_classroom['class_id']),
        schoolId: jStr(_classroom['school_id']),
        client: _client,
        canWrite: _canWrite,
        isLearner: _isLearner,
      ),
    );
  }

  Future<void> _createAttendanceSessionDialog() async {
    final topicCtrl = TextEditingController();
    final today = DateTime.now();
    final isoDate =
        '${today.year.toString().padLeft(4, '0')}-${today.month.toString().padLeft(2, '0')}-${today.day.toString().padLeft(2, '0')}';
    final meetingNo = _attendanceSessions.length + 1;

    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Buat Sesi Presensi'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'Tanggal: $isoDate · Pertemuan #$meetingNo',
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w700,
                color: AppColors.slate600,
                fontFeatures: [FontFeature.tabularFigures()],
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: topicCtrl,
              decoration: const InputDecoration(
                labelText: 'Topik Pertemuan (Opsional)',
                hintText: 'Contoh: Latihan Bab 2',
              ),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('Batal'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('Buat Sesi'),
          ),
        ],
      ),
    );

    if (confirmed != true) {
      topicCtrl.dispose();
      return;
    }

    try {
      final created = await _client.createLmsAttendanceSession({
        if (_client.isSuperAdmin && jStr(_classroom['school_id']).isNotEmpty)
          'school_id': jStr(_classroom['school_id']),
        'academic_year_id': jStr(_classroom['academic_year_id']),
        'semester_id': jStr(_classroom['semester_id']),
        'class_id': jStr(_classroom['class_id']),
        'teaching_assignment_id': widget.taId,
        'scope': 'subject_session',
        'session_date': isoDate,
        'meeting_no': meetingNo,
        'topic': topicCtrl.text.trim(),
      });
      topicCtrl.dispose();
      if (!mounted) return;
      showSnack(context, 'Sesi presensi dibuat.');
      await _loadAll();
      if (mounted && entityId(created).isNotEmpty) {
        _openAttendanceSessionSheet(created);
      }
    } on ApiException catch (e) {
      topicCtrl.dispose();
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final title = jStr(_classroom['subject_title'], widget.subjectTitle);
    final clsName = jStr(_classroom['class_name'], widget.className);

    return DefaultTabController(
      length: 5,
      child: Scaffold(
        backgroundColor: AppColors.slate50,
        appBar: AppBar(
          backgroundColor: AppColors.emeraldDeep,
          foregroundColor: Colors.white,
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style:
                    const TextStyle(fontSize: 16, fontWeight: FontWeight.w800),
              ),
              if (clsName.isNotEmpty)
                Text(
                  clsName,
                  style: TextStyle(
                    fontSize: 12,
                    color: Colors.white.withValues(alpha: 0.85),
                    fontWeight: FontWeight.w600,
                  ),
                ),
            ],
          ),
          bottom: const TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            labelColor: Colors.white,
            unselectedLabelColor: Color(0xFFFFEDD5),
            indicatorColor: Colors.white,
            indicatorWeight: 3,
            labelStyle: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w800),
            tabs: [
              Tab(text: 'Stream'),
              Tab(text: 'Materi'),
              Tab(text: 'Tugas'),
              Tab(text: 'Ujian / CBT'),
              Tab(text: 'Presensi'),
            ],
          ),
        ),
        body: _loading
            ? const SkeletonList(rows: 5)
            : _error != null
                ? ErrorState(message: _error!, onRetry: _loadAll)
                : TabBarView(
                    children: [
                      _buildStreamTab(),
                      _buildMaterialsTab(),
                      _buildAssignmentsTab(),
                      _buildCbtExamsTab(),
                      _buildAttendanceTab(),
                    ],
                  ),
      ),
    );
  }

  Widget _buildStreamTab() {
    if (_announcements.isEmpty) {
      return EmptyState(
        title: 'Belum ada pengumuman',
        message: 'Pengumuman kelas dari guru akan tampil di sini.',
        icon: Icons.campaign_outlined,
        actionLabel: 'Muat Ulang',
        onAction: _loadAll,
      );
    }
    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.all(14),
        itemCount: _announcements.length,
        itemBuilder: (_, idx) {
          final ann = _announcements[idx];
          final pinned = jBool(ann['is_pinned']);
          final body = _stripHtml(jStr(ann['body_html']));
          final mediaId = jStr(ann['media_object_id']);
          final annTitle = jStr(ann['title'], 'Pengumuman');
          return SoftCard(
            margin: const EdgeInsets.only(bottom: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    if (pinned) ...[
                      const Pill('Disematkan',
                          tone: toneIndigo, icon: Icons.push_pin_rounded),
                      const SizedBox(width: 8),
                    ],
                    Expanded(
                      child: Text(
                        annTitle,
                        style: const TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900,
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                Text(
                  _shortDateTime(jStr(ann['created_at'])),
                  style: const TextStyle(
                    fontSize: 11.5,
                    color: AppColors.slate500,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
                if (body.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  Text(
                    body,
                    style: const TextStyle(
                      fontSize: 13.5,
                      height: 1.5,
                      color: AppColors.slate700,
                    ),
                  ),
                ],
                if (mediaId.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(48, 48),
                    ),
                    onPressed: () => _showAuthenticatedMediaSheet(
                      context,
                      client: _client,
                      mediaId: mediaId,
                      title: annTitle,
                    ),
                    icon: const Icon(Icons.attach_file_rounded, size: 18),
                    label: const Text('Lihat / Unduh Lampiran'),
                  ),
                ],
              ],
            ),
          );
        },
      ),
    );
  }

  Widget _buildMaterialsTab() {
    if (_materials.isEmpty) {
      return EmptyState(
        title: 'Belum ada materi belajar',
        message: 'Bahan ajar yang diterbitkan guru akan tampil di sini.',
        icon: Icons.menu_book_outlined,
        actionLabel: 'Muat Ulang',
        onAction: _loadAll,
      );
    }

    final moduleTitles = <String, String>{
      for (final m in _modules) entityId(m): jStr(m['title'], 'Modul'),
    };

    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.all(14),
        itemCount: _materials.length,
        itemBuilder: (_, idx) {
          final mat = _materials[idx];
          final matId = entityId(mat);
          final modId = jStr(mat['module_id']);
          final modLabel = moduleTitles[modId] ?? '';
          final body = _stripHtml(jStr(mat['body_html']));
          final extUrl = jStr(mat['external_url']);
          final mediaId = jStr(mat['media_object_id']);
          final matTitle = jStr(mat['title'], 'Materi');
          final done = _completedMaterialIds.contains(matId);

          return SoftCard(
            margin: const EdgeInsets.only(bottom: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (modLabel.isNotEmpty) ...[
                  Pill(modLabel, tone: toneNeutral),
                  const SizedBox(height: 6),
                ],
                Text(
                  matTitle,
                  style: const TextStyle(
                    fontSize: 15.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900,
                  ),
                ),
                if (body.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text(
                    body,
                    style: const TextStyle(
                      fontSize: 13.5,
                      height: 1.5,
                      color: AppColors.slate700,
                    ),
                  ),
                ],
                const SizedBox(height: 12),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    if (mediaId.isNotEmpty)
                      OutlinedButton.icon(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(48, 48),
                        ),
                        onPressed: () => _showAuthenticatedMediaSheet(
                          context,
                          client: _client,
                          mediaId: mediaId,
                          title: matTitle,
                        ),
                        icon: const Icon(Icons.attach_file_rounded, size: 18),
                        label: const Text('Lihat / Unduh Lampiran'),
                      ),
                    if (extUrl.isNotEmpty)
                      OutlinedButton.icon(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(48, 48),
                        ),
                        onPressed: () => _openExternalUrl(extUrl),
                        icon: const Icon(Icons.open_in_new_rounded, size: 17),
                        label: const Text('Buka Tautan'),
                      ),
                    if (_client.isSiswa)
                      FilledButton.icon(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(48, 48),
                          backgroundColor:
                              done ? AppColors.emerald : AppColors.emeraldDark,
                        ),
                        onPressed: done ? null : () => _markMaterialDone(matId),
                        icon: Icon(
                          done
                              ? Icons.check_circle_rounded
                              : Icons.check_circle_outline_rounded,
                          size: 18,
                        ),
                        label: Text(done ? 'Sudah Selesai' : 'Tandai Selesai'),
                      ),
                  ],
                ),
              ],
            ),
          );
        },
      ),
    );
  }

  Widget _buildAssignmentsTab() {
    if (_assignments.isEmpty) {
      return EmptyState(
        title: 'Belum ada tugas',
        message: 'Tugas dari guru akan tampil di sini.',
        icon: Icons.assignment_outlined,
        actionLabel: 'Muat Ulang',
        onAction: _loadAll,
      );
    }

    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.all(14),
        itemCount: _assignments.length,
        itemBuilder: (_, idx) {
          final asgn = _assignments[idx];
          final status = jStr(asgn['status'], 'published');
          final maxScore = jDouble(asgn['max_score']) ?? 100;
          final dueRaw = jStr(asgn['due_at']);
          return SoftCard(
            margin: const EdgeInsets.only(bottom: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    Pill(
                      status == 'closed'
                          ? 'Ditutup'
                          : status == 'draft'
                              ? 'Draf'
                              : 'Aktif',
                      tone: status == 'closed'
                          ? toneRose
                          : status == 'draft'
                              ? toneNeutral
                              : toneEmerald,
                    ),
                    Pill('Maks ${formatNumber(maxScore)}', tone: toneIndigo),
                  ],
                ),
                const SizedBox(height: 8),
                Text(
                  jStr(asgn['title'], 'Tugas'),
                  style: const TextStyle(
                    fontSize: 15.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900,
                  ),
                ),
                if (dueRaw.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Row(
                    children: [
                      const Icon(Icons.schedule_rounded,
                          size: 14, color: AppColors.slate500),
                      const SizedBox(width: 5),
                      Text(
                        'Tenggat: ${_shortDateTime(dueRaw)}',
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: AppColors.slate600,
                          fontFeatures: [FontFeature.tabularFigures()],
                        ),
                      ),
                    ],
                  ),
                ],
                const SizedBox(height: 12),
                if (_client.isSiswa)
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton.icon(
                      style: FilledButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () => _openStudentSubmissionSheet(asgn),
                      icon: const Icon(Icons.upload_file_rounded, size: 18),
                      label: const Text('Buka & Kumpulkan Tugas'),
                    ),
                  )
                else if (_client.isOrangTua)
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () =>
                          _openStudentSubmissionSheet(asgn, readOnly: true),
                      icon: const Icon(Icons.visibility_outlined, size: 18),
                      label: const Text('Lihat Detail'),
                    ),
                  )
                else if (!_isLearner)
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton.icon(
                      style: FilledButton.styleFrom(
                        minimumSize: const Size(48, 48),
                        backgroundColor: AppColors.indigo,
                      ),
                      onPressed: () => _openTeacherGradingSheet(asgn),
                      icon: const Icon(Icons.fact_check_outlined, size: 18),
                      label: const Text('Periksa & Nilai Kiriman'),
                    ),
                  ),
              ],
            ),
          );
        },
      ),
    );
  }

  Widget _buildCbtExamsTab() {
    if (_cbtExams.isEmpty) {
      return EmptyState(
        title: 'Belum ada kuis atau ujian CBT',
        message: 'Kuis atau ujian CBT yang dipublikasikan guru akan tampil di sini.',
        icon: Icons.quiz_outlined,
        actionLabel: 'Muat Ulang',
        onAction: _loadAll,
      );
    }

    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.all(14),
        itemCount: _cbtExams.length,
        itemBuilder: (_, idx) {
          final ex = _cbtExams[idx];
          final examId = entityId(ex);
          final status = jStr(ex['status'], 'published');
          final duration = jInt(ex['duration_minutes'], 60);
          final category = jStr(ex['assessment_category'], 'formatif');
          final requireToken = jBool(ex['require_session_token']);
          final qCount = jInt(ex['question_count'], 0);

          final catLabel = category == 'sas_sat'
              ? 'SAS / SAT'
              : category == 'sumatif'
                  ? 'Sumatif'
                  : 'Formatif';

          return SoftCard(
            margin: const EdgeInsets.only(bottom: 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    Pill(
                      status == 'closed'
                          ? 'Ditutup'
                          : status == 'draft'
                              ? 'Draf'
                              : 'Aktif',
                      tone: status == 'closed'
                          ? toneRose
                          : status == 'draft'
                              ? toneNeutral
                              : toneEmerald,
                    ),
                    Pill(catLabel, tone: toneIndigo),
                    if (requireToken)
                      const Pill(
                        'Wajib Token CBT',
                        tone: toneAmber,
                        icon: Icons.key_rounded,
                      ),
                  ],
                ),
                const SizedBox(height: 8),
                Text(
                  jStr(ex['title'], 'Ujian CBT'),
                  style: const TextStyle(
                    fontSize: 15.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  qCount > 0
                      ? '$duration menit · $qCount soal'
                      : '$duration menit',
                  style: const TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate700,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  'Jadwal: ${_shortDateTime(jStr(ex['opens_at']))} — ${_shortDateTime(jStr(ex['closes_at']))}',
                  style: const TextStyle(
                    fontSize: 11.5,
                    color: AppColors.slate500,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
                if (_client.isSiswa && examId.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton.icon(
                      style: FilledButton.styleFrom(
                        minimumSize: const Size(double.infinity, 48),
                        backgroundColor: AppColors.emeraldDark,
                      ),
                      onPressed: () {
                        Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) => CbtExamScreen(
                              examId: examId,
                              client: _client,
                            ),
                          ),
                        );
                      },
                      icon: const Icon(Icons.play_arrow_rounded, size: 20),
                      label: const Text('Mulai / Lanjutkan Ujian'),
                    ),
                  ),
                ],
              ],
            ),
          );
        },
      ),
    );
  }

  Widget _buildAttendanceTab() {
    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView(
        padding: const EdgeInsets.all(14),
        children: [
          if (_canWrite) ...[
            SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                style: FilledButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: _createAttendanceSessionDialog,
                icon: const Icon(Icons.add_rounded, size: 20),
                label: const Text('Buat Sesi Presensi Hari Ini'),
              ),
            ),
            const SizedBox(height: 12),
          ],
          if (_attendanceSessions.isEmpty)
            EmptyState(
              title: 'Belum ada sesi presensi',
              message: _canWrite
                  ? 'Ketuk tombol di atas untuk mencatat kehadiran pertemuan hari ini.'
                  : 'Riwayat presensi pertemuan akan tampil di sini.',
              icon: Icons.how_to_reg_outlined,
              actionLabel: 'Muat Ulang',
              onAction: _loadAll,
            )
          else
            for (final sess in _attendanceSessions)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: Material(
                  color: Colors.white,
                  borderRadius: BorderRadius.circular(18),
                  child: InkWell(
                    borderRadius: BorderRadius.circular(18),
                    onTap: () => _openAttendanceSessionSheet(sess),
                    child: Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: AppColors.slate200),
                      ),
                      child: Row(
                        children: [
                          Container(
                            width: 44,
                            height: 44,
                            decoration: BoxDecoration(
                              color: AppColors.terracottaSoft,
                              borderRadius: BorderRadius.circular(12),
                            ),
                            child: const Icon(Icons.event_available_rounded,
                                color: AppColors.emeraldDark),
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  formatSessionDateIso(jStr(sess['session_date'])),
                                  style: const TextStyle(
                                    fontSize: 14.5,
                                    fontWeight: FontWeight.w800,
                                    color: AppColors.slate900,
                                    fontFeatures: [
                                      FontFeature.tabularFigures()
                                    ],
                                  ),
                                ),
                                const SizedBox(height: 2),
                                Text(
                                  jStr(sess['topic']).isNotEmpty
                                      ? jStr(sess['topic'])
                                      : (jStr(sess['scope']) == 'homeroom_daily'
                                          ? 'Presensi Harian Wali Kelas'
                                          : 'Pertemuan #${jInt(sess['meeting_no'], 1)}'),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                    fontSize: 12.5,
                                    color: AppColors.slate600,
                                  ),
                                ),
                              ],
                            ),
                          ),
                          const Icon(Icons.chevron_right_rounded,
                              color: AppColors.slate400),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
        ],
      ),
    );
  }
}

/// Bottom sheet pengumpulan tugas siswa (teks + unggah foto/gambar via `/media/upload`)
/// serta mode baca-saja untuk `orang_tua` (`readOnly: true`).
class _StudentSubmissionSheet extends StatefulWidget {
  const _StudentSubmissionSheet({
    required this.assignment,
    required this.client,
    required this.onSubmitted,
    this.readOnly = false,
  });

  final JsonMap assignment;
  final ApiClient client;
  final VoidCallback onSubmitted;
  final bool readOnly;

  @override
  State<_StudentSubmissionSheet> createState() =>
      _StudentSubmissionSheetState();
}

class _StudentSubmissionSheetState extends State<_StudentSubmissionSheet> {
  final _textCtrl = TextEditingController();
  final List<({String id, String name, String mimeType, int sizeBytes})>
      _attachments = [];
  bool _loading = true;
  bool _submitting = false;
  bool _uploading = false;
  JsonMap _detailAsgn = {};
  JsonMap? _existingSub;
  List<JsonMap> _childSubmissions = [];

  @override
  void initState() {
    super.initState();
    _detailAsgn = Map<String, dynamic>.from(widget.assignment);
    _loadExisting();
  }

  @override
  void dispose() {
    _textCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadExisting() async {
    try {
      final res =
          await widget.client.getLmsAssignmentDetail(entityId(widget.assignment));
      final asgnData = jMap(res['data']);
      final mySub = jMap(res['my_submission']);
      final sub = jMap(mySub['submission']);
      final atts = jList(mySub['attachments']);
      final childSubs = jList(res['child_submissions']);
      if (!mounted) return;
      setState(() {
        if (asgnData.isNotEmpty) _detailAsgn = asgnData;
        _existingSub = sub.isEmpty ? null : sub;
        _childSubmissions = childSubs;
        _textCtrl.text = _stripHtml(jStr(sub['text_answer']));
        _attachments
          ..clear()
          ..addAll(atts.map((a) => (
                id: jStr(a['media_object_id']),
                name: jStr(a['original_name'], 'Lampiran'),
                mimeType: jStr(a['mime_type']),
                sizeBytes: jInt(a['size_bytes']),
              )));
      });
    } catch (_) {
      // ignore if none
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _pickPhoto() async {
    if (_attachments.length >= 5) {
      showSnack(context, 'Maksimal 5 lampiran per tugas.', error: true);
      return;
    }
    final picker = ImagePicker();
    final picked =
        await picker.pickImage(source: ImageSource.gallery, imageQuality: 80);
    if (picked == null) return;
    setState(() => _uploading = true);
    try {
      final sid = widget.client.studentId;
      final res = await widget.client.uploadMedia(
        filePath: picked.path,
        scope: 'assignment_submission',
        ownerEntityType: sid.isNotEmpty ? 'student' : null,
        ownerEntityId: sid.isNotEmpty ? sid : null,
        fileName: picked.name,
      );
      final obj = jObject(res);
      final id = entityId(obj);
      if (id.isNotEmpty && mounted) {
        setState(() {
          _attachments.add((
            id: id,
            name: jStr(obj['original_name'], picked.name),
            mimeType: jStr(obj['mime_type']),
            sizeBytes: jInt(obj['size_bytes']),
          ));
        });
      }
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      if (mounted) setState(() => _uploading = false);
    }
  }

  Future<void> _submit() async {
    setState(() => _submitting = true);
    try {
      await widget.client.submitLmsAssignment(
        entityId(widget.assignment),
        textAnswer: _textCtrl.text.trim(),
        mediaObjectIds: _attachments.map((e) => e.id).toList(),
      );
      if (!mounted) return;
      showSnack(context, 'Tugas berhasil dikumpulkan.');
      widget.onSubmitted();
      Navigator.of(context).pop();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  String _submissionStatusLabel(String st) {
    switch (st) {
      case 'graded':
        return 'Dinilai';
      case 'submitted':
        return 'Terkumpul';
      case 'late':
        return 'Terlambat';
      case 'revision_requested':
        return 'Perlu Revisi';
      case 'draft':
        return 'Draf';
      default:
        return 'Belum Mengumpulkan';
    }
  }

  @override
  Widget build(BuildContext context) {
    final asgn = _detailAsgn.isNotEmpty ? _detailAsgn : widget.assignment;
    final status = jStr(_existingSub?['status']);
    final asgnStatus = jStr(asgn['status'], 'published');
    final maxScore = jDouble(asgn['max_score']) ?? 100;
    final dueRaw = jStr(asgn['due_at']);
    final isLocked = widget.readOnly ||
        status == 'graded' ||
        asgnStatus == 'closed';
    final instructions = _stripHtml(jStr(asgn['instructions_html']));
    final rubricItems = _parseRubricItems(asgn['rubric_json']);

    return Padding(
      padding: EdgeInsets.fromLTRB(
          18, 16, 18, MediaQuery.of(context).viewInsets.bottom + 20),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    jStr(asgn['title'], 'Detail Tugas'),
                    style: const TextStyle(
                      fontSize: 17,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close_rounded),
                ),
              ],
            ),
            if (dueRaw.isNotEmpty) ...[
              Text(
                'Tenggat: ${_shortDateTime(dueRaw)}',
                style: const TextStyle(
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                  color: AppColors.slate500,
                  fontFeatures: [FontFeature.tabularFigures()],
                ),
              ),
              const SizedBox(height: 8),
            ],
            if (_loading)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 28),
                child: Center(child: CircularProgressIndicator()),
              )
            else ...[
              if (widget.readOnly) ...[
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    Pill(
                      asgnStatus == 'closed'
                          ? 'Ditutup'
                          : asgnStatus == 'draft'
                              ? 'Draf'
                              : 'Aktif',
                      tone: asgnStatus == 'closed'
                          ? toneRose
                          : asgnStatus == 'draft'
                              ? toneNeutral
                              : toneEmerald,
                    ),
                    Pill('Skor Maks ${formatNumber(maxScore)}',
                        tone: toneIndigo),
                    if (jBool(asgn['allow_late']))
                      const Pill('Boleh Terlambat', tone: toneNeutral),
                  ],
                ),
                const SizedBox(height: 12),
              ],
              if (!widget.readOnly && status == 'revision_requested')
                InfoBanner(
                  message:
                      'Guru meminta revisi: ${_stripHtml(jStr(_existingSub?['feedback']))}',
                  icon: Icons.edit_note_rounded,
                  tone: toneRose,
                ),
              if (!widget.readOnly && status == 'graded')
                InfoBanner(
                  message:
                      'Nilai Anda: ${formatNumber(jDouble(_existingSub?['score']) ?? 0)} · ${_stripHtml(jStr(_existingSub?['feedback']))}',
                  icon: Icons.verified_rounded,
                  tone: toneEmerald,
                ),
              if (instructions.isNotEmpty) ...[
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: AppColors.slate50,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'Instruksi Tugas',
                        style: TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate700,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        instructions,
                        style: const TextStyle(
                            fontSize: 13,
                            height: 1.45,
                            color: AppColors.slate700),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
              ] else if (widget.readOnly) ...[
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: AppColors.slate50,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: const Text(
                    'Tidak ada instruksi tertulis tambahan dari guru.',
                    style: TextStyle(fontSize: 12.5, color: AppColors.slate500),
                  ),
                ),
                const SizedBox(height: 12),
              ],
              if (rubricItems.isNotEmpty) ...[
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: Colors.white,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Rubrik Penilaian (${rubricItems.length} kriteria)',
                        style: const TextStyle(
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate700,
                        ),
                      ),
                      const SizedBox(height: 6),
                      for (final r in rubricItems)
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 3),
                          child: Row(
                            children: [
                              Expanded(
                                child: Text(
                                  jStr(r['criterion'], '-'),
                                  style: const TextStyle(
                                    fontSize: 12.5,
                                    color: AppColors.slate700,
                                  ),
                                ),
                              ),
                              const SizedBox(width: 8),
                              Text(
                                'Maks ${formatNumber(jDouble(r['max_points']) ?? 0)}',
                                style: const TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w700,
                                  color: AppColors.indigo,
                                  fontFeatures: [FontFeature.tabularFigures()],
                                ),
                              ),
                            ],
                          ),
                        ),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
              ],
              if (widget.readOnly) ...[
                if (_childSubmissions.isNotEmpty)
                  for (final entry in _childSubmissions) ...[
                    Builder(builder: (_) {
                      final cSub = jMap(entry['submission']);
                      final cStatus = jStr(cSub['status'], 'not_submitted');
                      final cScore = jDouble(cSub['score']);
                      final cFeedback = _stripHtml(jStr(cSub['feedback']));
                      return SoftCard(
                        margin: const EdgeInsets.only(bottom: 10),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Expanded(
                                  child: Text(
                                    jStr(entry['student_name'], 'Status Anak'),
                                    style: const TextStyle(
                                      fontSize: 13.5,
                                      fontWeight: FontWeight.w800,
                                      color: AppColors.slate900,
                                    ),
                                  ),
                                ),
                                Pill(
                                  cScore != null
                                      ? '${_submissionStatusLabel(cStatus)} · ${formatNumber(cScore)}'
                                      : _submissionStatusLabel(cStatus),
                                  tone: cStatus == 'graded'
                                      ? toneEmerald
                                      : cStatus == 'late'
                                          ? toneAmber
                                          : cStatus == 'revision_requested'
                                              ? toneRose
                                              : toneNeutral,
                                ),
                              ],
                            ),
                            if (cFeedback.isNotEmpty) ...[
                              const SizedBox(height: 6),
                              Text(
                                'Umpan balik: $cFeedback',
                                style: const TextStyle(
                                  fontSize: 12.5,
                                  color: AppColors.slate700,
                                ),
                              ),
                            ],
                          ],
                        ),
                      );
                    }),
                  ]
                else if (_existingSub != null)
                  SoftCard(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            const Expanded(
                              child: Text(
                                'Status Pengumpulan Anak',
                                style: TextStyle(
                                  fontSize: 13.5,
                                  fontWeight: FontWeight.w800,
                                ),
                              ),
                            ),
                            Pill(
                              _existingSub!['score'] != null
                                  ? '${_submissionStatusLabel(status)} · ${formatNumber(jDouble(_existingSub!['score']) ?? 0)}'
                                  : _submissionStatusLabel(status),
                              tone: status == 'graded'
                                  ? toneEmerald
                                  : status == 'late'
                                      ? toneAmber
                                      : toneNeutral,
                            ),
                          ],
                        ),
                        if (jStr(_existingSub!['feedback']).isNotEmpty) ...[
                          const SizedBox(height: 6),
                          Text(
                            'Umpan balik: ${_stripHtml(jStr(_existingSub!['feedback']))}',
                            style: const TextStyle(
                              fontSize: 12.5,
                              color: AppColors.slate700,
                            ),
                          ),
                        ],
                      ],
                    ),
                  )
                else
                  const InfoBanner(
                    message:
                        'Tampilan baca-saja untuk Orang Tua. Pengumpulan jawaban dilakukan melalui akun atau token sesi siswa.',
                    icon: Icons.info_outline_rounded,
                    tone: toneNeutral,
                  ),
              ] else ...[
                TextField(
                  controller: _textCtrl,
                  enabled: !isLocked && !_submitting,
                  maxLines: 5,
                  decoration: const InputDecoration(
                    labelText: 'Jawaban Teks',
                    hintText: 'Tulis jawaban Anda di sini...',
                  ),
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Text(
                      'Lampiran (${_attachments.length}/5)',
                      style: const TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                        color: AppColors.slate900,
                        fontFeatures: [FontFeature.tabularFigures()],
                      ),
                    ),
                    const Spacer(),
                    if (!isLocked && _attachments.length < 5)
                      OutlinedButton.icon(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(48, 48),
                        ),
                        onPressed: _uploading ? null : _pickPhoto,
                        icon: _uploading
                            ? const SizedBox(
                                width: 16,
                                height: 16,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.photo_library_outlined,
                                size: 18),
                        label: const Text('Tambah Foto'),
                      ),
                  ],
                ),
                for (final att in _attachments)
                  ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(Icons.attach_file_rounded,
                        color: AppColors.emeraldDark),
                    title: Text(att.name,
                        maxLines: 1, overflow: TextOverflow.ellipsis),
                    onTap: att.id.isNotEmpty
                        ? () => _showAuthenticatedMediaSheet(
                              context,
                              client: widget.client,
                              mediaId: att.id,
                              fileName: att.name,
                              mimeType: att.mimeType,
                            )
                        : null,
                    trailing: isLocked
                        ? null
                        : IconButton(
                            onPressed: () => setState(() => _attachments
                                .removeWhere((e) => e.id == att.id)),
                            icon: const Icon(Icons.close_rounded, size: 18),
                          ),
                  ),
                const SizedBox(height: 14),
                if (!isLocked)
                  FilledButton.icon(
                    style: FilledButton.styleFrom(
                        minimumSize: const Size(double.infinity, 48)),
                    onPressed: _submitting || _uploading ? null : _submit,
                    icon: _submitting
                        ? const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(
                                strokeWidth: 2, color: Colors.white),
                          )
                        : const Icon(Icons.send_rounded, size: 18),
                    label: const Text('Kumpulkan Tugas'),
                  ),
              ],
            ],
          ],
        ),
      ),
    );
  }
}

/// Bottom sheet antrean penilaian guru (quick grading).
class _TeacherGradingSheet extends StatefulWidget {
  const _TeacherGradingSheet({
    required this.assignment,
    required this.client,
    required this.canWrite,
  });

  final JsonMap assignment;
  final ApiClient client;
  final bool canWrite;

  @override
  State<_TeacherGradingSheet> createState() => _TeacherGradingSheetState();
}

class _TeacherGradingSheetState extends State<_TeacherGradingSheet> {
  List<JsonMap> _queue = [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final list = await widget.client
          .getLmsAssignmentSubmissions(entityId(widget.assignment));
      if (mounted) setState(() => _queue = list);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _gradeStudent(JsonMap item) async {
    final sub = jMap(item['submission']);
    final subId = entityId(sub);
    if (subId.isEmpty) return;

    final attachments = jList(item['attachments']);
    final maxScore = jDouble(widget.assignment['max_score']) ?? 100;
    final scoreCtrl = TextEditingController(
      text: sub['score'] != null
          ? formatNumber(jDouble(sub['score']) ?? 0)
          : '',
    );
    final fbCtrl = TextEditingController(text: _stripHtml(jStr(sub['feedback'])));

    final action = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(jStr(item['student_name'], 'Siswa')),
        content: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (jStr(sub['text_answer']).isNotEmpty) ...[
                Text(
                  _stripHtml(jStr(sub['text_answer'])),
                  style: const TextStyle(
                      fontSize: 13, color: AppColors.slate700, height: 1.4),
                ),
                const SizedBox(height: 12),
              ],
              if (attachments.isNotEmpty) ...[
                Text(
                  'Lampiran Siswa (${attachments.length})',
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate700,
                  ),
                ),
                const SizedBox(height: 6),
                for (final att in attachments)
                  Builder(builder: (_) {
                    final attMediaId = jStr(att['media_object_id']);
                    final attName = jStr(att['original_name'], 'Lampiran');
                    final attMime = jStr(att['mime_type']);
                    final attSize = jInt(att['size_bytes']);
                    final metaParts = <String>[
                      _shortMimeLabel(attMime),
                      if (attSize > 0) _formatFileSize(attSize),
                    ];
                    return Container(
                      margin: const EdgeInsets.only(bottom: 8),
                      padding: const EdgeInsets.symmetric(
                          horizontal: 10, vertical: 8),
                      decoration: BoxDecoration(
                        color: AppColors.slate50,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: AppColors.slate200),
                      ),
                      child: Row(
                        children: [
                          const Icon(Icons.attach_file_rounded,
                              size: 18, color: AppColors.emeraldDark),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  attName,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                    fontSize: 12.5,
                                    fontWeight: FontWeight.w700,
                                    color: AppColors.slate900,
                                  ),
                                ),
                                const SizedBox(height: 2),
                                Text(
                                  metaParts.join(' · '),
                                  style: const TextStyle(
                                    fontSize: 11,
                                    fontWeight: FontWeight.w600,
                                    color: AppColors.slate500,
                                    fontFeatures: [
                                      FontFeature.tabularFigures()
                                    ],
                                  ),
                                ),
                              ],
                            ),
                          ),
                          if (attMediaId.isNotEmpty)
                            OutlinedButton(
                              style: OutlinedButton.styleFrom(
                                minimumSize: const Size(48, 48),
                                padding:
                                    const EdgeInsets.symmetric(horizontal: 10),
                              ),
                              onPressed: () => _showAuthenticatedMediaSheet(
                                ctx,
                                client: widget.client,
                                mediaId: attMediaId,
                                title: attName,
                                fileName: attName,
                                mimeType: attMime,
                              ),
                              child: const Text('Lihat'),
                            ),
                        ],
                      ),
                    );
                  }),
                const SizedBox(height: 8),
              ],
              TextField(
                controller: scoreCtrl,
                enabled: widget.canWrite,
                keyboardType:
                    const TextInputType.numberWithOptions(decimal: true),
                decoration: InputDecoration(
                  labelText: 'Nilai (0 – ${formatNumber(maxScore)})',
                ),
              ),
              const SizedBox(height: 10),
              TextField(
                controller: fbCtrl,
                enabled: widget.canWrite,
                maxLines: 3,
                decoration: const InputDecoration(
                  labelText: 'Umpan Balik',
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(),
            child: Text(widget.canWrite ? 'Batal' : 'Tutup'),
          ),
          if (widget.canWrite) ...[
            OutlinedButton(
              onPressed: () => Navigator.of(ctx).pop('revision_requested'),
              child: const Text('Revisi'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(ctx).pop('graded'),
              child: const Text('Simpan Nilai'),
            ),
          ],
        ],
      ),
    );

    if (action == null) {
      scoreCtrl.dispose();
      fbCtrl.dispose();
      return;
    }

    try {
      final parsedScore = scoreCtrl.text.trim().isEmpty
          ? null
          : double.tryParse(scoreCtrl.text.trim().replaceAll(',', '.'));
      await widget.client.gradeLmsSubmission(
        subId,
        score: parsedScore,
        feedback: fbCtrl.text.trim(),
        status: action,
      );
      if (mounted) {
        showSnack(
          context,
          action == 'revision_requested'
              ? 'Permintaan revisi dikirim.'
              : 'Nilai tersimpan.',
        );
        await _load();
      }
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      scoreCtrl.dispose();
      fbCtrl.dispose();
    }
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.78,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 14, 10, 10),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    'Kiriman: ${jStr(widget.assignment['title'])}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close_rounded),
                ),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: _loading
                ? const SkeletonList(rows: 5)
                : _error != null
                    ? ErrorState(message: _error!, onRetry: _load)
                    : ListView.separated(
                        padding: const EdgeInsets.all(14),
                        itemCount: _queue.length,
                        separatorBuilder: (_, __) => const SizedBox(height: 8),
                        itemBuilder: (_, idx) {
                          final item = _queue[idx];
                          final st = jStr(item['status'], 'not_submitted');
                          final sub = jMap(item['submission']);
                          final attCount = jList(item['attachments']).length;
                          final hasSub = sub.isNotEmpty;
                          return SoftCard(
                            padding: const EdgeInsets.all(12),
                            child: Row(
                              children: [
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        jStr(item['student_name'], 'Siswa'),
                                        style: const TextStyle(
                                          fontWeight: FontWeight.w800,
                                          fontSize: 14,
                                        ),
                                      ),
                                      const SizedBox(height: 4),
                                      Wrap(
                                        spacing: 6,
                                        runSpacing: 4,
                                        children: [
                                          Pill(
                                            st == 'graded'
                                                ? 'Dinilai · ${formatNumber(jDouble(sub['score']) ?? 0)}'
                                                : st == 'submitted'
                                                    ? 'Terkumpul'
                                                    : st == 'late'
                                                        ? 'Terlambat'
                                                        : st == 'revision_requested'
                                                            ? 'Perlu Revisi'
                                                            : 'Belum Kumpul',
                                            tone: st == 'graded'
                                                ? toneEmerald
                                                : st == 'late'
                                                    ? toneAmber
                                                    : st == 'revision_requested'
                                                        ? toneRose
                                                        : toneNeutral,
                                          ),
                                          if (attCount > 0)
                                            Pill(
                                              '$attCount Lampiran',
                                              tone: toneIndigo,
                                              icon: Icons.attach_file_rounded,
                                            ),
                                        ],
                                      ),
                                    ],
                                  ),
                                ),
                                if (hasSub)
                                  FilledButton(
                                    style: FilledButton.styleFrom(
                                      minimumSize: const Size(48, 48),
                                    ),
                                    onPressed: () => _gradeStudent(item),
                                    child: Text(
                                        widget.canWrite ? 'Nilai' : 'Lihat'),
                                  ),
                              ],
                            ),
                          );
                        },
                      ),
          ),
        ],
      ),
    );
  }
}

/// Bottom sheet presensi sesi: tombol cepat H/S/I/A >= 48dp untuk guru, baca-saja untuk siswa.
class _AttendanceSessionSheet extends StatefulWidget {
  const _AttendanceSessionSheet({
    required this.session,
    required this.classId,
    required this.client,
    required this.canWrite,
    required this.isLearner,
    this.schoolId = '',
  });

  final JsonMap session;
  final String classId;
  final String schoolId;
  final ApiClient client;
  final bool canWrite;
  final bool isLearner;

  @override
  State<_AttendanceSessionSheet> createState() =>
      _AttendanceSessionSheetState();
}

class _AttendanceSessionSheetState extends State<_AttendanceSessionSheet> {
  static const List<(String, String, Color)> _statuses = [
    ('hadir', 'H', AppColors.emerald),
    ('sakit', 'S', Color(0xFFD97706)),
    ('izin', 'I', Color(0xFF0284C7)),
    ('alfa', 'A', Color(0xFFBE123C)),
  ];

  List<JsonMap> _students = [];
  List<JsonMap> _records = [];
  final Map<String, String> _selected = {};
  bool _loading = true;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final detail = await widget.client
          .getLmsAttendanceSessionDetail(entityId(widget.session));
      final recs = jList(detail['records']);
      List<JsonMap> stuList = [];
      if (!widget.isLearner && widget.classId.isNotEmpty) {
        final superAdminSchoolQuery = <String, dynamic>{
          if (widget.client.isSuperAdmin) ...appSession.schoolQuery,
          if (widget.client.isSuperAdmin &&
              !appSession.schoolQuery.containsKey('school_id') &&
              appSession.selectedSchoolId != null &&
              appSession.selectedSchoolId!.isNotEmpty)
            'school_id': appSession.selectedSchoolId,
          if (widget.client.isSuperAdmin &&
              !appSession.schoolQuery.containsKey('school_id') &&
              (appSession.selectedSchoolId == null ||
                  appSession.selectedSchoolId!.isEmpty) &&
              widget.schoolId.isNotEmpty)
            'school_id': widget.schoolId,
        };
        final stuRes = await widget.client.get('/students', query: {
          'class_id': widget.classId,
          'offset': 0,
          'limit': 200,
          ...superAdminSchoolQuery,
        });
        stuList = jList(stuRes);
        stuList.sort((a, b) => jStr(a['nama']).compareTo(jStr(b['nama'])));
      }
      if (!mounted) return;
      final map = <String, String>{};
      for (final s in stuList) {
        map[entityId(s)] = 'hadir';
      }
      for (final r in recs) {
        map[jStr(r['student_id'])] = jStr(r['status'], 'hadir');
      }
      setState(() {
        _students = stuList;
        _records = recs;
        _selected
          ..clear()
          ..addAll(map);
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _save() async {
    if (_students.isEmpty) return;
    setState(() => _saving = true);
    try {
      final payload = _students
          .map((s) => {
                'student_id': entityId(s),
                'status': _selected[entityId(s)] ?? 'hadir',
                'notes': '',
              })
          .toList();
      await widget.client
          .saveLmsAttendanceRecords(entityId(widget.session), payload);
      if (!mounted) return;
      showSnack(context, 'Presensi sesi tersimpan.');
      Navigator.of(context).pop();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.8,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 14, 10, 10),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Presensi · ${formatSessionDateIso(jStr(widget.session['session_date']))}',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900,
                          fontFeatures: [FontFeature.tabularFigures()],
                        ),
                      ),
                      if (jStr(widget.session['topic']).isNotEmpty)
                        Text(
                          jStr(widget.session['topic']),
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500),
                        ),
                    ],
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close_rounded),
                ),
              ],
            ),
          ),
          const Divider(height: 1),
          Expanded(
            child: _loading
                ? const SkeletonList(rows: 6)
                : _error != null
                    ? ErrorState(message: _error!, onRetry: _load)
                    : widget.isLearner
                        ? _records.isEmpty
                            ? const EmptyState(
                                title: 'Belum ada catatan presensi',
                                icon: Icons.how_to_reg_outlined,
                              )
                            : ListView(
                                padding: const EdgeInsets.all(16),
                                children: [
                                  for (final rec in _records)
                                    SoftCard(
                                      margin: const EdgeInsets.only(bottom: 10),
                                      child: Row(
                                        children: [
                                          const Expanded(
                                            child: Text(
                                              'Status Kehadiran Anda',
                                              style: TextStyle(
                                                fontWeight: FontWeight.w700,
                                                fontSize: 14,
                                              ),
                                            ),
                                          ),
                                          Pill(
                                            jStr(rec['status']).toUpperCase(),
                                            tone: jStr(rec['status']) == 'hadir'
                                                ? toneEmerald
                                                : jStr(rec['status']) == 'alfa'
                                                    ? toneRose
                                                    : toneAmber,
                                          ),
                                        ],
                                      ),
                                    ),
                                ],
                              )
                        : ListView.separated(
                            padding: const EdgeInsets.all(14),
                            itemCount: _students.length,
                            separatorBuilder: (_, __) =>
                                const SizedBox(height: 8),
                            itemBuilder: (_, idx) {
                              final st = _students[idx];
                              final sid = entityId(st);
                              final cur = _selected[sid] ?? 'hadir';
                              return SoftCard(
                                padding: const EdgeInsets.all(12),
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      '${idx + 1}. ${jStr(st['nama'], 'Siswa')}',
                                      style: const TextStyle(
                                        fontWeight: FontWeight.w800,
                                        fontSize: 14,
                                        color: AppColors.slate900,
                                      ),
                                    ),
                                    const SizedBox(height: 8),
                                    Row(
                                      children: [
                                        for (final (val, short, color)
                                            in _statuses) ...[
                                          Expanded(
                                            child: Padding(
                                              padding:
                                                  const EdgeInsets.symmetric(
                                                      horizontal: 3),
                                              child: SizedBox(
                                                height: 48,
                                                child: OutlinedButton(
                                                  style:
                                                      OutlinedButton.styleFrom(
                                                    padding: EdgeInsets.zero,
                                                    backgroundColor: cur == val
                                                        ? color
                                                        : Colors.white,
                                                    foregroundColor: cur == val
                                                        ? Colors.white
                                                        : AppColors.slate700,
                                                    side: BorderSide(
                                                      color: cur == val
                                                          ? color
                                                          : AppColors.slate200,
                                                    ),
                                                  ),
                                                  onPressed: widget.canWrite
                                                      ? () => setState(() =>
                                                          _selected[sid] = val)
                                                      : null,
                                                  child: Text(
                                                    short,
                                                    style: const TextStyle(
                                                        fontWeight:
                                                            FontWeight.w800),
                                                  ),
                                                ),
                                              ),
                                            ),
                                          ),
                                        ],
                                      ],
                                    ),
                                  ],
                                ),
                              );
                            },
                          ),
          ),
          if (widget.canWrite && !widget.isLearner && _students.isNotEmpty)
            SafeArea(
              top: false,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
                child: FilledButton.icon(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(double.infinity, 48),
                  ),
                  onPressed: _saving ? null : _save,
                  icon: _saving
                      ? const SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(
                              strokeWidth: 2, color: Colors.white),
                        )
                      : const Icon(Icons.save_rounded, size: 18),
                  label: const Text('Simpan Presensi Sesi'),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// Bottom sheet pratinjau & unduh lampiran media privat terautentikasi (`GET /media/:id/stream`).
class _AuthenticatedMediaViewerSheet extends StatefulWidget {
  const _AuthenticatedMediaViewerSheet({
    required this.client,
    required this.mediaId,
    this.title,
    this.fileName,
    this.mimeType,
  });

  final ApiClient client;
  final String mediaId;
  final String? title;
  final String? fileName;
  final String? mimeType;

  @override
  State<_AuthenticatedMediaViewerSheet> createState() =>
      _AuthenticatedMediaViewerSheetState();
}

class _AuthenticatedMediaViewerSheetState
    extends State<_AuthenticatedMediaViewerSheet> {
  DownloadedMedia? _media;
  bool _loading = true;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final downloaded = await widget.client.downloadMediaObject(
        widget.mediaId,
        fallbackMimeType: widget.mimeType,
        fallbackFileName: widget.fileName,
      );
      if (mounted) setState(() => _media = downloaded);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat berkas lampiran.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _saveToDevice(DownloadedMedia media) async {
    setState(() => _saving = true);
    try {
      final name = media.fileName ?? 'lampiran';
      final dir = await getTemporaryDirectory();
      final file = File('${dir.path}/$name');
      await file.writeAsBytes(media.bytes, flush: true);
      final saved = await FlutterFileDialog.saveFile(
        params: SaveFileDialogParams(
          sourceFilePath: file.path,
          fileName: name,
        ),
      );
      if (!mounted) return;
      if (saved == null) {
        showSnack(context, 'Penyimpanan berkas dibatalkan.');
      } else {
        showSnack(context, 'Berkas tersimpan: $name');
      }
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menyimpan berkas ke perangkat.', error: true);
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  void _openPdfPreview(DownloadedMedia media) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => ReportPreviewScreen(
          title: widget.title ?? media.fileName ?? 'Dokumen PDF',
          bytes: media.bytes,
          onDownload: () => _saveToDevice(media),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final media = _media;
    final heading = (widget.title != null && widget.title!.trim().isNotEmpty)
        ? widget.title!.trim()
        : (widget.fileName ?? 'Lampiran Berkas');

    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(18, 14, 18, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    heading,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close_rounded),
                ),
              ],
            ),
            const Divider(height: 1),
            const SizedBox(height: 12),
            if (_loading)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 40),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    CircularProgressIndicator(),
                    SizedBox(height: 12),
                    Text(
                      'Memuat berkas terautentikasi...',
                      style: TextStyle(
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                        color: AppColors.slate500,
                      ),
                    ),
                  ],
                ),
              )
            else if (_error != null || media == null)
              ErrorState(
                message: _error ?? 'Berkas tidak tersedia.',
                onRetry: _load,
              )
            else ...[
              if (media.isImage)
                ConstrainedBox(
                  constraints: BoxConstraints(
                    maxHeight: MediaQuery.sizeOf(context).height * 0.52,
                  ),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(14),
                    child: Container(
                      color: AppColors.slate50,
                      child: InteractiveViewer(
                        minScale: 0.8,
                        maxScale: 4.0,
                        child: Image.memory(
                          media.bytes,
                          fit: BoxFit.contain,
                        ),
                      ),
                    ),
                  ),
                )
              else
                Container(
                  padding: const EdgeInsets.all(16),
                  decoration: BoxDecoration(
                    color: AppColors.slate50,
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: Row(
                    children: [
                      Container(
                        width: 48,
                        height: 48,
                        decoration: BoxDecoration(
                          color: Colors.white,
                          borderRadius: BorderRadius.circular(12),
                          border: Border.all(color: AppColors.slate200),
                        ),
                        child: Icon(
                          media.isPdf
                              ? Icons.picture_as_pdf_rounded
                              : Icons.description_outlined,
                          color: media.isPdf
                              ? const Color(0xFFBE123C)
                              : AppColors.indigo,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              media.fileName ?? 'Lampiran',
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                fontSize: 13.5,
                                fontWeight: FontWeight.w800,
                                color: AppColors.slate900,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              [
                                _shortMimeLabel(media.mimeType),
                                _formatFileSize(media.bytes.length),
                              ].where((s) => s.isNotEmpty).join(' · '),
                              style: const TextStyle(
                                fontSize: 12,
                                fontWeight: FontWeight.w600,
                                color: AppColors.slate500,
                                fontFeatures: [FontFeature.tabularFigures()],
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              const SizedBox(height: 14),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  if (media.isPdf)
                    OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () => _openPdfPreview(media),
                      icon: const Icon(Icons.visibility_outlined, size: 18),
                      label: const Text('Pratinjau PDF'),
                    ),
                  FilledButton.icon(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(48, 48),
                    ),
                    onPressed: _saving ? null : () => _saveToDevice(media),
                    icon: _saving
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(
                                strokeWidth: 2, color: Colors.white),
                          )
                        : const Icon(Icons.download_rounded, size: 18),
                    label: const Text('Simpan Berkas'),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}
