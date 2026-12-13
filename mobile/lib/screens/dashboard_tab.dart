import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';
import '../widgets/resource_crud.dart';
import 'admin_menus_screen.dart';
import 'notifications_screen.dart';
import 'portal_dashboard_section.dart';

/// Memetakan nama tab deep-link backend ke indeks tab `ClassWorkspaceScreen`.
int workspaceTabIndexFor(String tabName) {
  switch (tabName.trim().toLowerCase()) {
    case 'evidence':
      return 1;
    case 'health':
      return 2;
    case 'notes':
      return 3;
    case 'narratives':
      return 4;
    case 'grades':
    default:
      return 0;
  }
}

class DashboardTab extends StatefulWidget {
  const DashboardTab({
    super.key,
    this.initialSummary,
    this.isAdminOverride,
    this.classesOverride,
    this.termReadyOverride,
    this.client,
  });

  final JsonMap? initialSummary;
  final bool? isAdminOverride;
  final List<JsonMap>? classesOverride;
  final bool? termReadyOverride;
  final ApiClient? client;

  @override
  State<DashboardTab> createState() => _DashboardTabState();
}

class _DashboardTabState extends State<DashboardTab> {
  ApiClient get _client => widget.client ?? apiClient;
  JsonMap? _summary;
  bool _loading = false;
  String? _error;
  String _loadedKey = '';
  bool _onlyIncomplete = true;

  @override
  void initState() {
    super.initState();
    _summary = widget.initialSummary;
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
    if (!mounted || widget.initialSummary != null || !appSession.termReady) {
      return;
    }
    final key = appSession.termKey;
    if (key == _loadedKey || _loading) return;
    _load();
  }

  Future<void> _load() async {
    final key = appSession.termKey;
    if (widget.isAdminOverride == null &&
        (_client.isSiswa || _client.isOrangTua)) {
      _loadedKey = key;
      return;
    }
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await _client.get('/dashboard/summary', query: {
        'semester': appSession.semesterNo,
        'academic_year': appSession.yearLabel,
        ...appSession.schoolQuery,
      });
      if (!mounted) return;
      setState(() {
        _summary = jObject(res);
        _loadedKey = key;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
      _loadedKey = key;
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _refresh() async {
    await appSession.refreshSchoolData();
    await _load();
  }

  bool get _isAdminLike => widget.isAdminOverride ?? _client.isAdminLike;
  List<JsonMap> get _classes => widget.classesOverride ?? appSession.classes;
  bool get _termReady => widget.termReadyOverride ?? appSession.termReady;

  String _resolveRoleScope() {
    final fromApi = jStr(_summary?['role_scope']).trim();
    if (fromApi == 'admin' ||
        fromApi == 'homeroom_teacher' ||
        fromApi == 'non_homeroom_teacher') {
      if (!_isAdminLike && _classes.isEmpty && fromApi == 'homeroom_teacher') {
        return 'non_homeroom_teacher';
      }
      return fromApi;
    }
    if (_isAdminLike) return 'admin';
    if (_classes.isNotEmpty) return 'homeroom_teacher';
    return 'non_homeroom_teacher';
  }

  static String _roleBadgeLabel(String roleScope, String role) {
    final norm = ApiClient.normalizeRole(role);
    if (norm.isNotEmpty) {
      if (norm == 'guru_mapel' && roleScope == 'homeroom_teacher') {
        return 'Wali Kelas';
      }
      return ApiClient.roleLabelFor(norm);
    }
    if (roleScope == 'admin') return 'Admin Sekolah';
    if (roleScope == 'homeroom_teacher') return 'Wali Kelas';
    return 'Guru Mapel';
  }

  String _homeroom(JsonMap c, [JsonMap? sum]) {
    final fromSum = jStr(sum?['homeroom_teacher_name']);
    if (fromSum.isNotEmpty) return fromSum;
    final direct = jStr(c['homeroom_teacher_name']);
    if (direct.isNotEmpty) return direct;
    final t = jMap(c['homeroom_teacher']);
    final n = jStr(t['nama_lengkap']);
    return n.isNotEmpty ? n : jStr(t['name']);
  }

  List<JsonMap> _classCompletenessList() {
    final cc = jChildren(_summary?['class_completeness']);
    if (cc.isNotEmpty) return cc;
    return jChildren(_summary?['classes']);
  }

  JsonMap? _classSummary(String classId) {
    for (final c in _classCompletenessList()) {
      if (jStr(c['class_id']) == classId) return c;
    }
    return null;
  }

  JsonMap? _findClassById(String classId) {
    for (final c in _classes) {
      if (entityId(c) == classId) return c;
    }
    return null;
  }

  /// Ringkasan kesiapan rapor dari `class_completeness` / `totals`.
  ({int total, int ready, List<JsonMap> incomplete}) _readiness() {
    final list = _classCompletenessList();
    var total = 0;
    var ready = 0;
    final incomplete = <JsonMap>[];
    for (final c in list) {
      final t = jInt(c['total_students']);
      final r = jInt(c['ready_students']);
      total += t;
      ready += r;
      if (t > 0 && r < t) incomplete.add(c);
    }
    return (total: total, ready: ready, incomplete: incomplete);
  }

  Widget _smartCard(BuildContext context) {
    if (_summary == null || !_termReady) {
      return const SizedBox.shrink();
    }
    final s = appSession;
    final r = _readiness();
    if (r.total == 0) return const SizedBox.shrink();

    if (r.incomplete.isNotEmpty) {
      final missing = r.total - r.ready;
      final names = r.incomplete
          .map((c) =>
              '${jStr(c['class_name'], 'Kelas')} (${jInt(c['ready_students'])}/${jInt(c['total_students'])} siap)')
          .join(', ');
      final firstId = jStr(r.incomplete.first['class_id']);
      final target = _findClassById(firstId);
      return _ActionCard(
        emoji: '⚡',
        title: 'Perlu Diselesaikan',
        subtitle: 'Ada $missing rapor siswa yang belum lengkap di $names.',
        button: 'Lengkapi Sekarang →',
        tone: const ChipTone(
            Color(0xFFFFFBEB), Color(0xFFFDE68A), Color(0xFF92400E)),
        accent: AppColors.coral,
        onTap: () {
          if (target != null) {
            s.openWorkspace(target);
          } else {
            s.tab.value = 2;
          }
        },
      );
    }
    return _ActionCard(
      emoji: '🎉',
      title: 'Seluruh ${r.total} Rapor Siap Cetak!',
      subtitle:
          'Semua nilai indikator, kesehatan fisik, absensi, dan narasi pada semester ini sudah lengkap.',
      button: 'Buka Cetak Rapor →',
      tone: toneEmerald,
      accent: AppColors.emerald,
      onTap: () => s.tab.value = 2,
    );
  }

  void _handleReminderAction(BuildContext context, String href) {
    final clean = href.split('?').first.trim();
    if (clean == '/school-profile') {
      Navigator.of(context).push(
          MaterialPageRoute<void>(builder: (_) => const SchoolProfileScreen()));
    } else if (clean == '/teachers') {
      Navigator.of(context).push(MaterialPageRoute<void>(
          builder: (_) => ResourceScreen(config: teachersConfig())));
    } else if (clean == '/students') {
      Navigator.of(context).push(MaterialPageRoute<void>(
          builder: (_) => ResourceScreen(config: studentsConfig())));
    } else if (clean == '/classes') {
      Navigator.of(context).push(MaterialPageRoute<void>(
          builder: (_) => ResourceScreen(config: classesConfig())));
    } else if (clean == '/reports') {
      appSession.tab.value = 2;
    } else if (clean == '/grades') {
      appSession.tab.value = 1;
    } else {
      appSession.tab.value = 3;
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    final user = _client.user;
    final roleScope = _resolveRoleScope();
    final effectiveRole = widget.isAdminOverride != null
        ? (_isAdminLike ? 'admin' : 'wali_kelas')
        : (_client.role.isNotEmpty ? _client.role : 'guru_mapel');
    final services = servicesForRole(effectiveRole);
    final isStudentPortal = widget.isAdminOverride == null &&
        (_client.isSiswa || _client.isOrangTua);

    return RefreshIndicator(
      onRefresh: _refresh,
      edgeOffset: 80,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: 110),
        children: [
          HeaderWithCard(
            headerHeight: 184,
            overlap: 40,
            header:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              BrandBar(
                title: 'Aksara Kelas',
                subtitle: s.schoolName.isEmpty
                    ? 'LMS & E-Raport SD–SMA'
                    : s.schoolName,
                trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                  if (!_client.isTokenSession &&
                      !_client.isCbtExamSession &&
                      _client.isLoggedIn &&
                      widget.isAdminOverride == null)
                    NotificationBellButton(client: widget.client, onDark: true),
                  const UserAvatar(size: 40),
                ]),
              ),
              const SizedBox(height: 14),
              Text('Halo, ${user?.displayName ?? 'Guru'} 👋',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                      fontSize: 19,
                      fontWeight: FontWeight.w800,
                      color: Colors.white)),
              const SizedBox(height: 7),
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                decoration: BoxDecoration(
                  color: Colors.white.withValues(alpha: 0.22),
                  borderRadius: BorderRadius.circular(16),
                  border:
                      Border.all(color: Colors.white.withValues(alpha: 0.4)),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: 7,
                      height: 7,
                      decoration: const BoxDecoration(
                        color: Color(0xFF34D399),
                        shape: BoxShape.circle,
                      ),
                    ),
                    const SizedBox(width: 6),
                    Text(
                      _roleBadgeLabel(roleScope, _client.role).toUpperCase(),
                      style: const TextStyle(
                        fontSize: 11,
                        fontWeight: FontWeight.w800,
                        letterSpacing: 0.5,
                        color: Colors.white,
                      ),
                    ),
                  ],
                ),
              ),
            ]),
            card: const TermCard(),
          ),
          const SizedBox(height: 14),
          if (roleScope != 'non_homeroom_teacher') ...[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: SoftCard(
                padding: const EdgeInsets.fromLTRB(6, 14, 6, 8),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Padding(
                          padding: const EdgeInsets.fromLTRB(10, 0, 10, 6),
                          child: SectionTitle(_isAdminLike
                              ? 'Layanan Utama & Menu Admin'
                              : 'Layanan Utama')),
                      ServiceGrid(
                          items: services,
                          onTap: (it) => openService(context, it)),
                    ]),
              ),
            ),
          ],
          if (_loading)
            const Padding(
              padding: EdgeInsets.fromLTRB(16, 10, 16, 0),
              child: LinearProgressIndicator(minHeight: 2),
            ),
          if (_error != null) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
              child: InfoBanner(
                  message: 'Ringkasan belum dapat dimuat: $_error',
                  icon: Icons.cloud_off,
                  tone: toneRose),
            ),
          ],
          if (_termReady && !s.isYearActive && widget.initialSummary == null)
            const Padding(
              padding: EdgeInsets.fromLTRB(16, 12, 16, 0),
              child: InfoBanner(
                  message:
                      'Tahun ajaran ini berstatus arsip. Data hanya dapat dilihat, tidak dapat diubah.'),
            ),
          if (isStudentPortal)
            _buildStudentParentPortalView(context, s)
          else if (roleScope == 'non_homeroom_teacher')
            _buildNonHomeroomView(context, s)
          else if (roleScope == 'homeroom_teacher')
            _buildHomeroomView(context, s)
          else
            _buildAdminView(context, s),
        ],
      ),
    );
  }

  Widget _buildStudentParentPortalView(BuildContext context, AppSession s) {
    final isParent = _client.isOrangTua;
    if (!_client.isTokenSession && !_client.isCbtExamSession) {
      return PortalDashboardSection(
        isParent: isParent,
        client: widget.client,
      );
    }
    final classNames =
        s.classes.map((c) => jStr(c['name'])).where((e) => e.isNotEmpty).join(', ');
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
      child: SoftCard(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              isParent ? 'Portal Orang Tua' : 'Portal Siswa',
              style: const TextStyle(
                fontSize: 16.5,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900,
              ),
            ),
            const SizedBox(height: 6),
            Text(
              isParent
                  ? 'Pantau jadwal pelajaran anak dan pratinjau rapor semester secara langsung.'
                  : classNames.isNotEmpty
                      ? 'Terdaftar pada kelas $classNames. Buka tab Jadwal untuk melihat mata pelajaran harian dan tab Rapor untuk hasil belajar.'
                      : 'Buka tab Jadwal untuk melihat jadwal pelajaran dan tab Rapor untuk hasil belajar Anda.',
              style: const TextStyle(
                fontSize: 13,
                height: 1.45,
                color: AppColors.slate600,
              ),
            ),
            const SizedBox(height: 14),
            Wrap(
              spacing: 10,
              runSpacing: 8,
              children: [
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(0, 48),
                    backgroundColor: AppColors.indigo,
                  ),
                  onPressed: () => appSession.tab.value = 1,
                  icon: const Icon(Icons.calendar_today_rounded, size: 18),
                  label: const Text('Buka Jadwal'),
                ),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(0, 48),
                  ),
                  onPressed: () => appSession.tab.value = 2,
                  icon: const Icon(Icons.picture_as_pdf_rounded, size: 18),
                  label: Text(isParent ? 'Rapor Anak' : 'Rapor Saya'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildNonHomeroomView(BuildContext context, AppSession s) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
      child: SoftCard(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(children: [
              Container(
                width: 46,
                height: 46,
                decoration: BoxDecoration(
                  color: toneIndigo.background,
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(color: toneIndigo.border),
                ),
                child: Icon(Icons.assignment_ind_outlined,
                    color: toneIndigo.foreground, size: 24),
              ),
              const SizedBox(width: 12),
              const Expanded(
                child: Text(
                  'Belum Ditugaskan sebagai Wali Kelas',
                  style: TextStyle(
                    fontSize: 16,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900,
                  ),
                ),
              ),
            ]),
            const SizedBox(height: 10),
            const Text(
              'Akun Anda belum ditugaskan sebagai wali kelas pada semester ini. Hubungi Admin Sekolah untuk penugasan kelas agar dapat mengakses ruang penilaian dan daftar siswa.',
              style: TextStyle(
                fontSize: 13,
                height: 1.45,
                color: AppColors.slate600,
              ),
            ),
            const SizedBox(height: 14),
            FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: AppColors.emerald,
                minimumSize: const Size.fromHeight(44),
              ),
              onPressed: () => s.tab.value = 4,
              icon: const Icon(Icons.person_rounded, size: 18),
              label: const Text(
                'Buka Tab Akun',
                style: TextStyle(fontWeight: FontWeight.w800),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAdminView(BuildContext context, AppSession s) {
    final totals = jMap(_summary?['totals']);
    final adminKpis = jMap(_summary?['admin_kpis']);
    final activeStudents =
        jInt(adminKpis['active_students'], jInt(totals['students']));
    final activeClasses = jInt(adminKpis['active_classes'],
        jInt(totals['classes'], _classes.length));
    final readyReports =
        jInt(adminKpis['ready_reports'], jInt(totals['ready_students']));
    final finalizedReports = jInt(
        adminKpis['finalized_reports'], jInt(totals['finalized_students']));
    final profile = jMap(adminKpis['school_profile']);
    final reminders = jChildren(_summary?['reminders']);
    final dist = jMap(_summary?['capaian_distribution']);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
          child: _smartCard(context),
        ),
        const SizedBox(height: 14),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(children: [
                _StatCard(
                    label: 'Kelas',
                    value: '$activeClasses',
                    icon: Icons.class_rounded,
                    tone: toneEmerald),
                const SizedBox(width: 10),
                _StatCard(
                    label: 'Siswa',
                    value: '$activeStudents',
                    icon: Icons.groups_2_rounded,
                    tone: toneSky),
              ]),
              const SizedBox(height: 10),
              Row(children: [
                _StatCard(
                    label: 'Rapor Siap',
                    value: '$readyReports',
                    icon: Icons.task_alt_rounded,
                    tone: toneEmerald,
                    progress:
                        activeStudents == 0 ? 0 : readyReports / activeStudents),
                const SizedBox(width: 10),
                _StatCard(
                    label: 'Final',
                    value: '$finalizedReports',
                    icon: Icons.lock_rounded,
                    tone: toneAmber,
                    progress: activeStudents == 0
                        ? 0
                        : finalizedReports / activeStudents),
              ]),
              if (dist.isNotEmpty) ...[
                const SizedBox(height: 16),
                _CapaianDistributionCard(dist: dist),
              ],
              if (profile.isNotEmpty || reminders.isNotEmpty) ...[
                const SizedBox(height: 16),
                _AdminProfileAndRemindersCard(
                  profile: profile,
                  reminders: reminders,
                  onOpenProfile: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                        builder: (_) => const SchoolProfileScreen()),
                  ),
                  onAction: (href) => _handleReminderAction(context, href),
                ),
              ],
              const SizedBox(height: 18),
              const SectionTitle('Progress Kelas'),
              const SizedBox(height: 8),
              ..._buildClassCards(s),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildHomeroomView(BuildContext context, AppSession s) {
    final totals = jMap(_summary?['totals']);
    final tk = jMap(_summary?['teacher_kpis']);
    final totalStudents = jInt(tk['students'], jInt(totals['students']));
    final gradesReady = jInt(tk['grades_ready_students']);
    final supportReady = jInt(tk['support_ready_students']);
    final readyReports =
        jInt(tk['ready_reports'], jInt(totals['ready_students']));
    final checklist = jChildren(_summary?['students_checklist']);
    final incompleteList =
        checklist.where((it) => !jBool(it['complete'])).toList();
    final completeCount = checklist.length - incompleteList.length;
    final visibleList = _onlyIncomplete ? incompleteList : checklist;
    final dist = jMap(_summary?['capaian_distribution']);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 16, 0),
          child: _smartCard(context),
        ),
        const SizedBox(height: 14),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // 4 KPI Guru Wali Kelas (tanpa kartu Kelas!)
              Row(children: [
                _StatCard(
                    label: 'Siswa Ampuan',
                    value: '$totalStudents',
                    icon: Icons.groups_2_rounded,
                    tone: toneSky),
                const SizedBox(width: 10),
                _StatCard(
                    label: s.isSdSmpSma ? 'Nilai Mapel' : 'Nilai Indikator',
                    value: '$gradesReady/$totalStudents',
                    icon: Icons.menu_book_rounded,
                    tone: toneIndigo,
                    progress:
                        totalStudents == 0 ? 0 : gradesReady / totalStudents),
              ]),
              const SizedBox(height: 10),
              Row(children: [
                _StatCard(
                    label: s.isSdSmpSma
                        ? 'Absensi & Catatan'
                        : 'Kesehatan/Absen/Catatan',
                    value: '$supportReady/$totalStudents',
                    icon: Icons.favorite_outline_rounded,
                    tone: toneAmber,
                    progress:
                        totalStudents == 0 ? 0 : supportReady / totalStudents),
                const SizedBox(width: 10),
                _StatCard(
                    label: s.isSdSmpSma
                        ? 'Deskripsi & Siap Cetak'
                        : 'Narasi & Siap Cetak',
                    value: '$readyReports/$totalStudents',
                    icon: Icons.task_alt_rounded,
                    tone: toneEmerald,
                    progress:
                        totalStudents == 0 ? 0 : readyReports / totalStudents),
              ]),
              const SizedBox(height: 18),
              Row(children: [
                const Expanded(
                    child: SectionTitle('Siswa Perlu Dilengkapi')),
              ]),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 6,
                children: [
                  ChoiceChip(
                    label: Text(
                      'Belum Lengkap (${incompleteList.length})',
                      style: const TextStyle(
                          fontWeight: FontWeight.w700, fontSize: 12),
                    ),
                    selected: _onlyIncomplete,
                    selectedColor: const Color(0xFFE0E7FF),
                    onSelected: (_) => setState(() => _onlyIncomplete = true),
                  ),
                  ChoiceChip(
                    label: Text(
                      'Semua (${checklist.length})',
                      style: const TextStyle(
                          fontWeight: FontWeight.w700, fontSize: 12),
                    ),
                    selected: !_onlyIncomplete,
                    selectedColor: const Color(0xFFE0E7FF),
                    onSelected: (_) => setState(() => _onlyIncomplete = false),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              if (checklist.isNotEmpty)
                incompleteList.isEmpty
                    ? InfoBanner(
                        message:
                            'Seluruh ${checklist.length} siswa sudah lengkap & siap cetak!',
                        icon: Icons.celebration_rounded,
                        tone: toneEmerald,
                      )
                    : InfoBanner(
                        message:
                            'Menampilkan ${incompleteList.length} dari ${checklist.length} siswa yang belum lengkap — $completeCount siswa sudah lengkap & siap cetak',
                        icon: Icons.info_outline_rounded,
                        tone: toneAmber,
                      ),
              if (checklist.isEmpty)
                const SoftCard(
                  child: Text(
                    'Belum ada siswa aktif pada kelas ampuan Anda semester ini.',
                    style: TextStyle(fontSize: 13, color: AppColors.slate600),
                  ),
                )
              else if (visibleList.isEmpty)
                const SoftCard(
                  child: Text(
                    'Tidak ada siswa yang belum lengkap. Pilih filter "Semua" untuk melihat seluruh siswa.',
                    style: TextStyle(fontSize: 13, color: AppColors.slate600),
                  ),
                )
              else
                ...visibleList.map((stu) => _buildStudentChecklistCard(s, stu)),
              if (dist.isNotEmpty) ...[
                const SizedBox(height: 14),
                _CapaianDistributionCard(dist: dist),
              ],
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildStudentChecklistCard(AppSession s, JsonMap stu) {
    final studentId = jStr(stu['student_id']);
    final studentName = jStr(stu['student_name'], 'Siswa');
    final classId = jStr(stu['class_id']);
    final className = jStr(stu['class_name'], 'Kelas');
    final complete = jBool(stu['complete']);
    final pct = jInt(stu['completeness_pct']);
    final checks = jMap(stu['checks']);
    final noEvidence = !jBool(checks['evidence'], true);
    final gradesDone = jBool(checks['grades']);
    final completedGrades = jInt(stu['completed_grades']);
    final requiredGrades = jInt(stu['required_grades']);
    final rawMissing = stu['missing_chips'];
    final missingChips = rawMissing is List
        ? rawMissing.map((e) => e.toString()).where((e) => e.isNotEmpty).toList()
        : <String>[];
    String missingChipLabel(String chip) {
      if (chip == 'Nilai' && !gradesDone && requiredGrades > 0) {
        return 'Belum: Nilai ($completedGrades/$requiredGrades)';
      }
      return 'Belum: $chip';
    }
    final primaryTab = jStr(stu['primary_missing_tab'], 'grades');
    final targetCls =
        _findClassById(classId) ?? {'id': classId, 'name': className};

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: SoftCard(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(children: [
              Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(studentName,
                          style: const TextStyle(
                              fontSize: 14.5,
                              fontWeight: FontWeight.w800,
                              color: AppColors.slate900)),
                      const SizedBox(height: 2),
                      Text(className,
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500)),
                    ]),
              ),
              Pill('$pct%', tone: complete ? toneEmerald : toneAmber),
            ]),
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                if (complete)
                  const Pill('Lengkap & Siap Cetak',
                      tone: toneEmerald, icon: Icons.check_circle_outline)
                else
                  for (final chip in missingChips)
                    Pill(missingChipLabel(chip), tone: toneRose),
                if (noEvidence)
                  const Pill('Belum ada foto', tone: toneSky),
              ],
            ),
            const SizedBox(height: 10),
            Align(
              alignment: Alignment.centerRight,
              child: FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor:
                      complete ? AppColors.slate700 : AppColors.indigo,
                  minimumSize: const Size(0, 38),
                  padding:
                      const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                ),
                onPressed: () {
                  s.openWorkspace(
                    targetCls,
                    initialTab: workspaceTabIndexFor(primaryTab),
                    focusStudentId: studentId,
                  );
                },
                child: Text(
                  complete ? 'Lihat Penilaian →' : 'Lengkapi →',
                  style: const TextStyle(
                      fontSize: 12.5, fontWeight: FontWeight.w800),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  List<Widget> _buildClassCards(AppSession s) {
    if (s.loading && _classes.isEmpty && widget.initialSummary == null) {
      return const [SizedBox(height: 220, child: SkeletonList(rows: 3))];
    }
    final summaryRows = _classCompletenessList();
    final items = _classes.isNotEmpty ? _classes : summaryRows;
    if (items.isEmpty) {
      return const [
        SizedBox(
          height: 220,
          child: EmptyState(
              title: 'Belum ada kelas',
              message: 'Data kelas sekolah akan tampil di sini.',
              icon: Icons.class_outlined),
        )
      ];
    }
    return items.map((c) {
      final cid = jStr(c['class_id']).isNotEmpty ? jStr(c['class_id']) : entityId(c);
      final sum = _classSummary(cid) ?? c;
      final classObj = _findClassById(cid) ?? c;
      final total = jInt(sum['total_students'],
          s.students.where((x) => jStr(x['class_id']) == cid).length);
      final ready = jInt(sum['ready_students']);
      final pct = jInt(sum['completeness_pct']);
      final gradePct = jInt(sum['grade_pct']);
      final hasGradesReady = sum['grades_ready_students'] != null;
      final gradesReady = jInt(sum['grades_ready_students']);
      final gradePillText = hasGradesReady && gradePct > 0 && gradesReady < total
          ? 'Nilai $gradePct% ($gradesReady/$total tuntas)'
          : 'Nilai $gradePct%';
      final evidencePct = jInt(sum['evidence_pct']);
      final healthPct = jInt(sum['health_pct']);
      final attNotePct =
          ((jInt(sum['attendance_pct']) + jInt(sum['report_note_pct'])) / 2)
              .round();
      final narrativePct = jInt(sum['narrative_pct']);
      final homeroomName = _homeroom(classObj, sum);

      return Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: InkWell(
          borderRadius: BorderRadius.circular(20),
          onTap: _termReady ? () => s.openWorkspace(classObj) : null,
          child: SoftCard(
            padding: EdgeInsets.zero,
            child: ClipRRect(
              borderRadius: BorderRadius.circular(20),
              child: IntrinsicHeight(
                child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Container(
                          width: 6,
                          decoration: const BoxDecoration(
                              gradient: LinearGradient(
                                  begin: Alignment.topCenter,
                                  end: Alignment.bottomCenter,
                                  colors: [
                                AppColors.emeraldLight,
                                AppColors.emeraldDeep
                              ]))),
                      Expanded(
                        child: Padding(
                          padding: const EdgeInsets.all(14),
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(children: [
                                  Container(
                                    width: 44,
                                    height: 44,
                                    decoration: BoxDecoration(
                                        gradient: heroGradient,
                                        borderRadius:
                                            BorderRadius.circular(14)),
                                    child: const Icon(Icons.child_care_rounded,
                                        color: Colors.white),
                                  ),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Column(
                                        crossAxisAlignment:
                                            CrossAxisAlignment.start,
                                        children: [
                                          Text(
                                              jStr(classObj['name'],
                                                  jStr(sum['class_name'], '-')),
                                              style: const TextStyle(
                                                  fontSize: 16.5,
                                                  fontWeight: FontWeight.w800,
                                                  color: AppColors.slate900)),
                                          if (homeroomName.isNotEmpty)
                                            Text('Wali: $homeroomName',
                                                maxLines: 1,
                                                overflow: TextOverflow.ellipsis,
                                                style: const TextStyle(
                                                    color: AppColors.slate500,
                                                    fontSize: 12)),
                                        ]),
                                  ),
                                  Pill('$total siswa',
                                      tone: toneSky,
                                      icon: Icons.groups_2_rounded),
                                ]),
                                const SizedBox(height: 12),
                                ClipRRect(
                                  borderRadius: BorderRadius.circular(8),
                                  child: TweenAnimationBuilder<double>(
                                    tween: Tween(
                                        begin: 0,
                                        end: pct.clamp(0, 100) / 100),
                                    duration:
                                        const Duration(milliseconds: 600),
                                    curve: Curves.easeOutCubic,
                                    builder: (_, v, __) =>
                                        LinearProgressIndicator(
                                            value: v,
                                            minHeight: 8,
                                            backgroundColor: AppColors.slate100,
                                            color: AppColors.emerald),
                                  ),
                                ),
                                const SizedBox(height: 8),
                                Wrap(
                                  spacing: 6,
                                  runSpacing: 6,
                                  children: [
                                    Pill(gradePillText, tone: toneIndigo),
                                    Pill('Foto $evidencePct%', tone: toneSky),
                                    Pill('Kesehatan $healthPct%',
                                        tone: toneAmber),
                                    Pill('Absen & Cat $attNotePct%',
                                        tone: toneAmber),
                                    Pill('Narasi $narrativePct%',
                                        tone: toneEmerald),
                                  ],
                                ),
                                const SizedBox(height: 8),
                                Row(children: [
                                  Expanded(
                                      child: Text(
                                          '$ready/$total rapor siap · $pct%',
                                          style: const TextStyle(
                                              fontSize: 12,
                                              color: AppColors.slate600))),
                                  Container(
                                    padding: const EdgeInsets.symmetric(
                                        horizontal: 12, vertical: 6),
                                    decoration: BoxDecoration(
                                        color: AppColors.terracottaSoft,
                                        borderRadius:
                                            BorderRadius.circular(20)),
                                    child: const Text('Buka Penilaian →',
                                        style: TextStyle(
                                            fontSize: 12,
                                            fontWeight: FontWeight.w800,
                                            color: AppColors.emeraldDark)),
                                  ),
                                ]),
                              ]),
                        ),
                      ),
                    ]),
              ),
            ),
          ),
        ),
      );
    }).toList();
  }
}

class _CapaianDistributionCard extends StatelessWidget {
  const _CapaianDistributionCard({required this.dist});

  final JsonMap dist;

  @override
  Widget build(BuildContext context) {
    final bb = jInt(dist['bb']);
    final mb = jInt(dist['mb']);
    final bsh = jInt(dist['bsh']);
    final bsb = jInt(dist['bsb']);
    final total = jInt(dist['total'], bb + mb + bsh + bsb);
    int pct(int n) => total == 0 ? 0 : ((n * 100) / total).round();

    final items = [
      ('BB', bb, pct(bb), const Color(0xFFFB7185), toneRose),
      ('MB', mb, pct(mb), const Color(0xFFFBBF24), toneAmber),
      ('BSH', bsh, pct(bsh), const Color(0xFF38BDF8), toneSky),
      ('BSB', bsb, pct(bsb), AppColors.emerald, toneEmerald),
    ];

    return SoftCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(children: [
            const Expanded(
              child: Text(
                'Distribusi Capaian (BB/MB/BSH/BSB)',
                style: TextStyle(
                    fontSize: 14,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900),
              ),
            ),
            Text('$total nilai',
                style: const TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w600,
                    color: AppColors.slate500)),
          ]),
          const SizedBox(height: 10),
          if (total > 0) ...[
            ClipRRect(
              borderRadius: BorderRadius.circular(8),
              child: SizedBox(
                height: 12,
                child: Row(
                  children: [
                    for (final item in items)
                      if (item.$2 > 0)
                        Expanded(
                          flex: item.$2,
                          child: Container(color: item.$4),
                        ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final item in items)
                  Pill('${item.$1}: ${item.$2} (${item.$3}%)', tone: item.$5),
              ],
            ),
          ] else
            const Text(
              'Belum ada data capaian BB/MB/BSH/BSB pada semester ini.',
              style: TextStyle(fontSize: 12.5, color: AppColors.slate500),
            ),
        ],
      ),
    );
  }
}

class _AdminProfileAndRemindersCard extends StatelessWidget {
  const _AdminProfileAndRemindersCard({
    required this.profile,
    required this.reminders,
    required this.onOpenProfile,
    required this.onAction,
  });

  final JsonMap profile;
  final List<JsonMap> reminders;
  final VoidCallback onOpenProfile;
  final ValueChanged<String> onAction;

  @override
  Widget build(BuildContext context) {
    final complete = jBool(profile['complete']);
    final filled = jInt(profile['filled_count']);
    final totalReq = jInt(profile['total_required']);
    final missing = (totalReq - filled).clamp(0, totalReq);

    final checks = [
      ('NPSN/NSM', jBool(profile['has_npsn_or_nsm'])),
      ('Kepsek', jBool(profile['has_principal_name'])),
      ('Tgl Rapor', jBool(profile['has_report_date'])),
      ('TTD', jBool(profile['has_headmaster_sign'])),
      ('Stempel', jBool(profile['has_school_stamp'])),
    ];

    return SoftCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (profile.isNotEmpty) ...[
            Row(children: [
              const Expanded(
                child: Text(
                  'Kelengkapan Profil Sekolah',
                  style: TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900),
                ),
              ),
              Pill(
                complete ? 'Lengkap' : '$missing Kurang',
                tone: complete ? toneEmerald : toneAmber,
              ),
              const SizedBox(width: 6),
              TextButton(
                style: TextButton.styleFrom(
                  minimumSize: const Size(44, 44),
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                ),
                onPressed: onOpenProfile,
                child: const Text('Buka',
                    style:
                        TextStyle(fontWeight: FontWeight.w800, fontSize: 12)),
              ),
            ]),
            const SizedBox(height: 8),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final c in checks)
                  Pill('${c.$2 ? '✓' : '!'} ${c.$1}',
                      tone: c.$2 ? toneEmerald : toneRose),
              ],
            ),
          ],
          if (reminders.isNotEmpty) ...[
            if (profile.isNotEmpty) const Divider(height: 22),
            const Text(
              'Pengingat Pra-Bagi Rapor',
              style: TextStyle(
                  fontSize: 14,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900),
            ),
            const SizedBox(height: 8),
            for (final r in reminders)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: AppColors.slate50,
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(color: AppColors.slate200),
                  ),
                  child: Row(children: [
                    Expanded(
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(jStr(r['title']),
                                style: const TextStyle(
                                    fontSize: 13,
                                    fontWeight: FontWeight.w800,
                                    color: AppColors.slate900)),
                            if (jStr(r['description']).isNotEmpty) ...[
                              const SizedBox(height: 2),
                              Text(jStr(r['description']),
                                  style: const TextStyle(
                                      fontSize: 11.5,
                                      color: AppColors.slate600)),
                            ],
                          ]),
                    ),
                    if (jStr(r['action_href']).isNotEmpty) ...[
                      const SizedBox(width: 8),
                      FilledButton.tonal(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(44, 44),
                          padding: const EdgeInsets.symmetric(horizontal: 12),
                        ),
                        onPressed: () => onAction(jStr(r['action_href'])),
                        child: Text(
                          jStr(r['action_label'], 'Lihat'),
                          style: const TextStyle(
                              fontSize: 11.5, fontWeight: FontWeight.w800),
                        ),
                      ),
                    ],
                  ]),
                ),
              ),
          ],
        ],
      ),
    );
  }
}

/// Kartu aksi cerdas: ajakan menyelesaikan rapor atau perayaan selesai.
class _ActionCard extends StatelessWidget {
  const _ActionCard({
    required this.emoji,
    required this.title,
    required this.subtitle,
    required this.button,
    required this.tone,
    required this.accent,
    required this.onTap,
  });

  final String emoji;
  final String title;
  final String subtitle;
  final String button;
  final ChipTone tone;
  final Color accent;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: tone.background,
        borderRadius: BorderRadius.circular(22),
        border: Border.all(color: tone.border),
        boxShadow: [
          BoxShadow(
              color: accent.withValues(alpha: 0.14),
              blurRadius: 18,
              offset: const Offset(0, 6))
        ],
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('$emoji $title',
            style: TextStyle(
                fontSize: 16,
                fontWeight: FontWeight.w800,
                color: tone.foreground)),
        const SizedBox(height: 4),
        Text(subtitle,
            style: const TextStyle(
                fontSize: 12.5, height: 1.4, color: AppColors.slate700)),
        const SizedBox(height: 12),
        FilledButton(
          style: FilledButton.styleFrom(
              backgroundColor: accent,
              foregroundColor: Colors.white,
              minimumSize: const Size.fromHeight(44)),
          onPressed: onTap,
          child: Text(button,
              style:
                  const TextStyle(fontWeight: FontWeight.w800, fontSize: 14)),
        ),
      ]),
    );
  }
}

class _StatCard extends StatelessWidget {
  const _StatCard(
      {required this.label,
      required this.value,
      required this.icon,
      required this.tone,
      this.progress});

  final String label;
  final String value;
  final IconData icon;
  final ChipTone tone;
  final double? progress;

  @override
  Widget build(BuildContext context) {
    return Expanded(
      child: Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: Colors.white,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: tone.border),
          boxShadow: const [
            BoxShadow(
                color: Color(0x0F0F172A), blurRadius: 12, offset: Offset(0, 4))
          ],
        ),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Container(
              width: 36,
              height: 36,
              decoration: BoxDecoration(
                  color: tone.background,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: tone.border)),
              child: Icon(icon, color: tone.foreground, size: 20),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Align(
                alignment: Alignment.centerRight,
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(value,
                      style: TextStyle(
                          fontSize: 24,
                          fontWeight: FontWeight.w800,
                          color: tone.foreground)),
                ),
              ),
            ),
          ]),
          const SizedBox(height: 8),
          Text(label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                  fontSize: 12.5,
                  fontWeight: FontWeight.w700,
                  color: AppColors.slate600)),
          if (progress != null) ...[
            const SizedBox(height: 6),
            ClipRRect(
              borderRadius: BorderRadius.circular(6),
              child: LinearProgressIndicator(
                  value: progress!.clamp(0.0, 1.0),
                  minHeight: 5,
                  backgroundColor: tone.background,
                  color: tone.foreground),
            ),
          ],
        ]),
      ),
    );
  }
}
