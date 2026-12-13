import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import 'cbt_exam_screen.dart';
import 'kurmer_report_snapshot_screen.dart';
import 'lms_classroom_detail_screen.dart';

const TextStyle _tabular = TextStyle(
  fontFeatures: [FontFeature.tabularFigures()],
);

String _fmtDateTime(String raw) {
  final parsed = DateTime.tryParse(raw)?.toLocal();
  if (parsed == null) return raw.isEmpty ? 'Tanpa tenggat' : raw;
  final hh = parsed.hour.toString().padLeft(2, '0');
  final mm = parsed.minute.toString().padLeft(2, '0');
  return '${formatIndoShortDate(parsed)} · $hh:$mm';
}

String _fmtScore(double? v) {
  if (v == null) return '-';
  return v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(1);
}

String _relationshipLabel(String raw) {
  final r = raw.trim().toLowerCase();
  if (r.isEmpty) return 'Orang Tua';
  return '${r[0].toUpperCase()}${r.substring(1)}';
}

/// Portal Siswa / Orang Tua (Fase 4): ringkasan akademik terpadu +
/// pemilih multi-anak. TIDAK PERNAH dipanggil pada sesi token siswa.
class PortalDashboardSection extends StatefulWidget {
  const PortalDashboardSection({
    super.key,
    required this.isParent,
    this.client,
  });

  final bool isParent;
  final ApiClient? client;

  @override
  State<PortalDashboardSection> createState() => _PortalDashboardSectionState();
}

class _PortalDashboardSectionState extends State<PortalDashboardSection> {
  ApiClient get _client => widget.client ?? apiClient;

  bool _loading = true;
  String? _error;
  JsonMap? _overview;
  List<JsonMap> _children = <JsonMap>[];
  String _selectedStudentId = '';
  int _requestToken = 0;

  bool get _blocked => _client.isTokenSession || _client.isCbtExamSession;

  @override
  void initState() {
    super.initState();
    if (_blocked) {
      _loading = false;
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) => _load());
    }
  }

  Future<void> _load({String? studentId}) async {
    if (_blocked) return;
    final token = ++_requestToken;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      if (widget.isParent) {
        final data = await _client.getParentPortalOverview(
          studentId: studentId ?? (_selectedStudentId.isEmpty ? null : _selectedStudentId),
        );
        if (!mounted || token != _requestToken) return;
        final ov = data['overview'];
        setState(() {
          _children = jChildren(data['children']);
          _selectedStudentId = jStr(data['selected_student_id']);
          _overview = ov is Map ? jMap(ov) : null;
        });
      } else {
        final data = await _client.getStudentPortalOverview();
        if (!mounted || token != _requestToken) return;
        setState(() => _overview = data);
      }
    } on ApiException catch (e) {
      if (mounted && token == _requestToken) setState(() => _error = e.message);
    } catch (_) {
      if (mounted && token == _requestToken) {
        setState(() => _error = 'Gagal memuat ringkasan portal.');
      }
    } finally {
      if (mounted && token == _requestToken) setState(() => _loading = false);
    }
  }

  void _selectChild(String id) {
    if (id == _selectedStudentId || id.isEmpty) return;
    setState(() => _selectedStudentId = id);
    _load(studentId: id);
  }

  void _openClassroom(JsonMap item) {
    final taId = jStr(item['teaching_assignment_id']);
    if (taId.isEmpty) return;
    Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (_) => LmsClassroomDetailScreen(
        taId: taId,
        subjectTitle: jStr(item['subject_title'], 'Kelas Virtual'),
        client: widget.client,
      ),
    ));
  }

  void _openCbt(JsonMap exam) {
    final id = jStr(exam['id']);
    if (id.isEmpty) return;
    Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (_) => CbtExamScreen(examId: id, client: widget.client),
    ));
  }

  void _openReport(JsonMap student, JsonMap report) {
    Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (_) => KurmerReportSnapshotScreen(
        studentId: jStr(student['id']),
        studentName: jStr(student['nama'], 'Siswa'),
        academicYear: jStr(report['academic_year']),
        semester: jInt(report['semester'], 1),
        getSnapshotFn: widget.client == null
            ? null
            : (sid, {required academicYear, required semester}) =>
                widget.client!.getStudentReportSnapshot(
                  sid,
                  academicYear: academicYear,
                  semester: semester,
                ),
      ),
    ));
  }

  @override
  Widget build(BuildContext context) {
    if (_blocked) return const SizedBox.shrink();

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (widget.isParent && _children.isNotEmpty) ...[
            _buildChildSwitcher(),
            const SizedBox(height: 12),
          ],
          if (_loading && _overview == null)
            const SizedBox(height: 240, child: SkeletonList(rows: 3))
          else if (_error != null && _overview == null)
            SizedBox(
              height: 260,
              child: ErrorState(message: _error!, onRetry: _load),
            )
          else if (_overview == null)
            _buildEmpty()
          else
            ..._buildOverview(_overview!),
        ],
      ),
    );
  }

  Widget _buildEmpty() {
    return SoftCard(
      padding: const EdgeInsets.all(20),
      child: Column(children: [
        Container(
          width: 56,
          height: 56,
          decoration: const BoxDecoration(
              color: AppColors.terracottaSoft, shape: BoxShape.circle),
          child: const Icon(Icons.link_off_rounded,
              color: AppColors.terracotta, size: 28),
        ),
        const SizedBox(height: 12),
        const Text('Belum Ada Anak Tertaut',
            style: TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w800,
                color: AppColors.espresso)),
        const SizedBox(height: 6),
        const Text(
          'Akun Orang Tua Anda belum ditautkan dengan peserta didik. Hubungi Admin Sekolah untuk menautkan data anak.',
          textAlign: TextAlign.center,
          style: TextStyle(fontSize: 12.5, height: 1.4, color: AppColors.charcoal),
        ),
      ]),
    );
  }

  Widget _buildChildSwitcher() {
    return SizedBox(
      height: 64,
      child: ListView.separated(
        key: const Key('child-switcher'),
        scrollDirection: Axis.horizontal,
        itemCount: _children.length,
        separatorBuilder: (_, __) => const SizedBox(width: 8),
        itemBuilder: (context, i) {
          final child = _children[i];
          final id = jStr(child['student_id']);
          final active = id == _selectedStudentId;
          final className = jStr(child['class_name']);
          return Material(
            color: active ? AppColors.terracotta : Colors.white,
            borderRadius: BorderRadius.circular(16),
            child: InkWell(
              key: Key('child-chip-$id'),
              borderRadius: BorderRadius.circular(16),
              onTap: () => _selectChild(id),
              child: Container(
                constraints:
                    const BoxConstraints(minHeight: 48, minWidth: 140),
                padding:
                    const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(16),
                  border: Border.all(
                      color: active
                          ? AppColors.terracotta
                          : AppColors.warmBorder),
                ),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(mainAxisSize: MainAxisSize.min, children: [
                      Text(
                        jStr(child['nama'], 'Siswa'),
                        style: TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w800,
                          color: active ? Colors.white : AppColors.espresso,
                        ),
                      ),
                      if (jBool(child['is_primary'])) ...[
                        const SizedBox(width: 6),
                        Icon(Icons.star_rounded,
                            size: 14,
                            color: active
                                ? Colors.white
                                : AppColors.terracotta),
                      ],
                    ]),
                    const SizedBox(height: 2),
                    Text(
                      '${className.isEmpty ? 'Belum ada rombel' : className} · ${_relationshipLabel(jStr(child['relationship']))}',
                      style: TextStyle(
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                        color: active
                            ? const Color(0xFFFFEDD5)
                            : AppColors.charcoal,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _sectionTitle(String text, {IconData? icon}) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(children: [
        if (icon != null) ...[
          Icon(icon, size: 18, color: AppColors.terracotta),
          const SizedBox(width: 6),
        ],
        Expanded(
          child: Text(text,
              style: const TextStyle(
                  fontSize: 15,
                  fontWeight: FontWeight.w800,
                  color: AppColors.espresso)),
        ),
      ]),
    );
  }

  Widget _attBox(String letter, int value, ChipTone tone) {
    return Expanded(
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 10),
        decoration: BoxDecoration(
          color: tone.background,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: tone.border),
        ),
        child: Column(children: [
          Text('$value',
              style: _tabular.copyWith(
                  fontSize: 20,
                  fontWeight: FontWeight.w800,
                  color: tone.foreground)),
          const SizedBox(height: 2),
          Text(letter,
              style: TextStyle(
                  fontSize: 11.5,
                  fontWeight: FontWeight.w800,
                  color: tone.foreground)),
        ]),
      ),
    );
  }

  ({String label, ChipTone tone}) _assignmentStatus(JsonMap a) {
    final st = jStr(a['submission_status']).toLowerCase();
    if (st == 'graded') {
      final score = jDouble(a['score']);
      return (
        label: score == null ? 'Dinilai' : 'Dinilai · ${_fmtScore(score)}',
        tone: toneEmerald
      );
    }
    if (st == 'submitted') return (label: 'Dikumpulkan', tone: toneSky);
    if (st == 'late') {
      return (label: 'Dikumpulkan (Terlambat)', tone: toneAmber);
    }
    if (jBool(a['is_overdue'])) return (label: 'Terlambat', tone: toneRose);
    return (
      label: 'Belum Dikumpulkan',
      tone: const ChipTone(AppColors.terracottaSoft,
          AppColors.terracottaBorder, AppColors.terracottaDeep)
    );
  }

  List<Widget> _buildOverview(JsonMap ov) {
    final student = jMap(ov['student']);
    final term = jMap(ov['term']);
    final att = jMap(ov['attendance_summary']);
    final schedule = jChildren(ov['today_schedule']);
    final assignments = jChildren(ov['upcoming_assignments']);
    final exams = jChildren(ov['upcoming_cbt_exams']);
    final grades = jChildren(ov['recent_grades']);
    final reports = jChildren(ov['finalized_reports']);
    final className = jStr(student['class_name']);
    final fase = jStr(student['fase']);
    final nis = jStr(student['nis']);
    final termText = jStr(term['academic_year']).isEmpty
        ? ''
        : 'TA ${jStr(term['academic_year'])} · Sem ${jInt(term['semester_order'])}';

    return [
      SoftCard(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              widget.isParent
                  ? 'PORTAL ORANG TUA · BACA SAJA'
                  : 'PORTAL SISWA',
              style: const TextStyle(
                  fontSize: 10.5,
                  fontWeight: FontWeight.w800,
                  letterSpacing: 0.6,
                  color: AppColors.terracottaDark),
            ),
            const SizedBox(height: 4),
            Text(jStr(student['nama'], 'Siswa'),
                style: const TextStyle(
                    fontSize: 20,
                    fontWeight: FontWeight.w800,
                    color: AppColors.espresso)),
            const SizedBox(height: 8),
            Wrap(spacing: 6, runSpacing: 6, children: [
              if (className.isNotEmpty)
                Pill(fase.isEmpty ? className : '$className · Fase $fase',
                    tone: toneNeutral, icon: Icons.class_rounded),
              if (nis.isNotEmpty)
                Pill('NIS $nis', tone: toneNeutral),
              if (termText.isNotEmpty)
                Pill(termText,
                    tone: const ChipTone(AppColors.terracottaSoft,
                        AppColors.terracottaBorder, AppColors.terracottaDeep),
                    icon: Icons.calendar_month_rounded),
            ]),
          ],
        ),
      ),
      const SizedBox(height: 14),
      _sectionTitle('Kehadiran Semester', icon: Icons.fact_check_rounded),
      Row(children: [
        _attBox('Hadir', jInt(att['hadir']), toneEmerald),
        const SizedBox(width: 8),
        _attBox('Sakit', jInt(att['sakit']), toneAmber),
        const SizedBox(width: 8),
        _attBox('Izin', jInt(att['izin']), toneSky),
        const SizedBox(width: 8),
        _attBox('Alfa', jInt(att['alfa']), toneRose),
      ]),
      const SizedBox(height: 16),
      _sectionTitle('Jadwal Hari Ini', icon: Icons.schedule_rounded),
      if (schedule.isEmpty)
        const SoftCard(
          child: Text('Tidak ada jadwal pelajaran hari ini.',
              style: TextStyle(fontSize: 12.5, color: AppColors.charcoal)),
        )
      else
        SoftCard(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
          child: Column(children: [
            for (final s in schedule)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Row(children: [
                  Text(
                    '${jStr(s['start_time']).padRight(5).substring(0, 5)}–${jStr(s['end_time']).padRight(5).substring(0, 5)}',
                    style: _tabular.copyWith(
                        fontSize: 12.5,
                        fontWeight: FontWeight.w800,
                        color: AppColors.terracottaDark),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(jStr(s['subject_title'], 'Mata Pelajaran'),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w700,
                            color: AppColors.espresso)),
                  ),
                ]),
              ),
          ]),
        ),
      const SizedBox(height: 16),
      _sectionTitle('Tugas Mendatang', icon: Icons.assignment_rounded),
      if (assignments.isEmpty)
        const SoftCard(
          child: Text('Belum ada tugas terbit pada semester aktif.',
              style: TextStyle(fontSize: 12.5, color: AppColors.charcoal)),
        )
      else
        for (final a in assignments.take(6)) _assignmentCard(a),
      const SizedBox(height: 16),
      _sectionTitle('Ujian / CBT Terjadwal', icon: Icons.quiz_rounded),
      if (exams.isEmpty)
        const SoftCard(
          child: Text('Belum ada ujian CBT yang dijadwalkan.',
              style: TextStyle(fontSize: 12.5, color: AppColors.charcoal)),
        )
      else
        for (final e in exams.take(6)) _examCard(e),
      const SizedBox(height: 16),
      _sectionTitle('Nilai Terbaru', icon: Icons.workspace_premium_rounded),
      if (grades.isEmpty)
        const SoftCard(
          child: Text('Belum ada nilai tugas atau CBT yang dipublikasikan.',
              style: TextStyle(fontSize: 12.5, color: AppColors.charcoal)),
        )
      else
        SoftCard(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 4),
          child: Column(children: [
            for (final g in grades.take(8)) _gradeRow(g),
          ]),
        ),
      const SizedBox(height: 16),
      _sectionTitle('Arsip E-Raport Final', icon: Icons.verified_rounded),
      if (reports.isEmpty)
        const SoftCard(
          child: Text('Belum ada E-Raport yang difinalisasi.',
              style: TextStyle(fontSize: 12.5, color: AppColors.charcoal)),
        )
      else
        for (final r in reports) _reportCard(student, r),
      const SizedBox(height: 8),
    ];
  }

  Widget _assignmentCard(JsonMap a) {
    final status = _assignmentStatus(a);
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: SoftCard(
        padding: const EdgeInsets.all(12),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: () => _openClassroom(a),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 48),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(children: [
                  Expanded(
                    child: Text(jStr(a['subject_title'], 'Mapel'),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                            fontSize: 11.5,
                            fontWeight: FontWeight.w700,
                            color: AppColors.slate500)),
                  ),
                  Pill(status.label, tone: status.tone),
                ]),
                const SizedBox(height: 4),
                Text(jStr(a['title']),
                    style: const TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w800,
                        color: AppColors.espresso)),
                const SizedBox(height: 3),
                Text('Tenggat: ${_fmtDateTime(jStr(a['due_at']))}',
                    style: _tabular.copyWith(
                        fontSize: 11.5, color: AppColors.charcoal)),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _examCard(JsonMap e) {
    final attempt = jStr(e['attempt_status']).toLowerCase();
    final done =
        attempt == 'graded' || attempt == 'submitted' || attempt == 'auto_submitted';
    final inProgress = attempt == 'in_progress';
    final tone = done ? toneEmerald : (inProgress ? toneAmber : toneIndigo);
    final label = done
        ? 'Sudah Dikerjakan'
        : (inProgress ? 'Sedang Berjalan' : 'Belum Mulai');
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: SoftCard(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(children: [
              Expanded(
                child: Text(jStr(e['subject_title'], 'Mapel'),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.w700,
                        color: AppColors.slate500)),
              ),
              Pill(label, tone: tone),
            ]),
            const SizedBox(height: 4),
            Text(jStr(e['title']),
                style: const TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w800,
                    color: AppColors.espresso)),
            const SizedBox(height: 3),
            Text(
              '${jInt(e['duration_minutes'])} menit · ${_fmtDateTime(jStr(e['opens_at']))}',
              style: _tabular.copyWith(
                  fontSize: 11.5, color: AppColors.charcoal),
            ),
            if (!widget.isParent && !done) ...[
              const SizedBox(height: 8),
              FilledButton.icon(
                style: FilledButton.styleFrom(
                  minimumSize: const Size(0, 48),
                  backgroundColor: AppColors.terracotta,
                ),
                onPressed: () => _openCbt(e),
                icon: const Icon(Icons.play_arrow_rounded, size: 18),
                label: const Text('Buka CBT',
                    style: TextStyle(fontWeight: FontWeight.w800)),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _gradeRow(JsonMap g) {
    final isCbt = jStr(g['source']) == 'cbt_exam';
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(children: [
        Pill(isCbt ? 'CBT' : 'Tugas',
            tone: isCbt ? toneIndigo : toneAmber),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(jStr(g['title']),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w800,
                      color: AppColors.espresso)),
              Text(jStr(g['subject_title']),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      fontSize: 11.5, color: AppColors.slate500)),
            ],
          ),
        ),
        const SizedBox(width: 8),
        Text(_fmtScore(jDouble(g['score'])),
            style: _tabular.copyWith(
                fontSize: 18,
                fontWeight: FontWeight.w800,
                color: AppColors.espresso)),
        Text(' / ${_fmtScore(jDouble(g['max_score']))}',
            style: _tabular.copyWith(
                fontSize: 11.5, color: AppColors.slate500)),
      ]),
    );
  }

  Widget _reportCard(JsonMap student, JsonMap r) {
    final sem = jInt(r['semester'], 1);
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: SoftCard(
        padding: const EdgeInsets.all(12),
        child: Row(children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'TA ${jStr(r['academic_year'])} · Semester $sem (${sem == 1 ? 'Ganjil' : 'Genap'})',
                  style: _tabular.copyWith(
                      fontSize: 13.5,
                      fontWeight: FontWeight.w800,
                      color: AppColors.espresso),
                ),
                const SizedBox(height: 3),
                const Text('Final & Terkunci',
                    style: TextStyle(
                        fontSize: 11.5,
                        fontWeight: FontWeight.w700,
                        color: AppColors.sageDark)),
              ],
            ),
          ),
          FilledButton(
            key: Key('portal-report-${jStr(r['report_card_id'])}'),
            style: FilledButton.styleFrom(
              minimumSize: const Size(48, 48),
              backgroundColor: AppColors.terracotta,
            ),
            onPressed: () => _openReport(student, r),
            child: Text(widget.isParent ? 'Lihat Rapor Anak' : 'Lihat Rapor',
                style: const TextStyle(
                    fontSize: 12.5, fontWeight: FontWeight.w800)),
          ),
        ]),
      ),
    );
  }
}
