import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/assessment_group_tree.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/resource_crud.dart';
import 'admin_menus_screen.dart';

ChipTone _nodeTone(String type) {
  switch (type) {
    case 'element':
      return toneEmerald;
    case 'learning_outcome':
      return toneSky;
    case 'learning_objective':
      return toneIndigo;
    case 'indicator':
      return toneAmber;
    case 'subject':
      return kAvatarTones[3];
    case 'program':
      return toneRose;
    default:
      return avatarToneFor(type);
  }
}

String _readOnlyMessage() {
  if (appSession.isSubscriptionLocked) {
    return 'Masa aktif langganan sekolah telah berakhir (Mode Baca Saja). Perubahan kelompok penilaian dinonaktifkan.';
  }
  return 'Tahun ajaran ini berstatus arsip (Mode Baca Saja). Perubahan kelompok penilaian dinonaktifkan.';
}

String _homeroomName(JsonMap cls) {
  final direct = jStr(cls['homeroom_teacher_name']).trim();
  if (direct.isNotEmpty) return direct;
  final teacher = jMap(cls['homeroom_teacher']);
  final full = jStr(teacher['nama_lengkap']).trim();
  if (full.isNotEmpty) return full;
  return jStr(teacher['name']).trim();
}

int _studentCountInClass(String classId) =>
    appSession.students.where((s) => jStr(s['class_id']) == classId).length;

String _truncate(String text, int maxLen) {
  if (text.length <= maxLen) return text;
  return text.substring(0, maxLen).trimRight();
}

// ===========================================================================
// 1. Layar Pemilih Kelas → Kelompok Penilaian (dibuka dari Menu Admin)
// ===========================================================================

class AssessmentGroupsClassPickerScreen extends StatefulWidget {
  const AssessmentGroupsClassPickerScreen({super.key});

  @override
  State<AssessmentGroupsClassPickerScreen> createState() =>
      _AssessmentGroupsClassPickerScreenState();
}

class _AssessmentGroupsClassPickerScreenState
    extends State<AssessmentGroupsClassPickerScreen> {
  final TextEditingController _searchCtrl = TextEditingController();
  final Map<String, int> _groupCounts = {};
  bool _loadingCounts = false;
  String _query = '';
  String _loadedSchoolKey = '';

  @override
  void initState() {
    super.initState();
    appSession.addListener(_onSessionChanged);
    WidgetsBinding.instance.addPostFrameCallback((_) => _syncCounts());
  }

  @override
  void dispose() {
    appSession.removeListener(_onSessionChanged);
    _searchCtrl.dispose();
    super.dispose();
  }

  String get _schoolKey =>
      '${appSession.selectedSchoolId}|${appSession.classes.map(entityId).join(',')}';

  void _onSessionChanged() {
    if (!mounted) return;
    setState(() {});
    if (_schoolKey != _loadedSchoolKey) {
      _syncCounts();
    }
  }

  Future<void> _syncCounts() async {
    final classes = List<JsonMap>.of(appSession.classes);
    final key = _schoolKey;
    _loadedSchoolKey = key;
    if (classes.isEmpty) {
      if (mounted) {
        setState(() {
          _groupCounts.clear();
          _loadingCounts = false;
        });
      }
      return;
    }
    if (mounted) setState(() => _loadingCounts = true);
    final nextCounts = <String, int>{};
    await Future.wait(classes.map((c) async {
      final cid = entityId(c);
      if (cid.isEmpty) return;
      try {
        final res = await apiClient.get(
          '/classes/$cid/assessment-groups',
          query: {'offset': 0, 'limit': 100, ...appSession.schoolQuery},
        );
        nextCounts[cid] = jList(res).length;
      } catch (_) {
        // Biarkan hitungan tidak tampil jika satu kelas gagal dimuat.
      }
    }));
    if (!mounted || key != _schoolKey) return;
    setState(() {
      _groupCounts
        ..clear()
        ..addAll(nextCounts);
      _loadingCounts = false;
    });
  }

  Future<void> _refresh() async {
    await appSession.refreshSchoolData();
    await _syncCounts();
  }

  Future<void> _openClass(JsonMap cls) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => ClassAssessmentGroupsScreen(cls: cls),
      ),
    );
    if (mounted) {
      await _syncCounts();
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    final q = _query.trim().toLowerCase();
    final filtered = s.classes.where((c) {
      if (q.isEmpty) return true;
      final hay =
          '${jStr(c['name'])} ${jStr(c['level'])} ${_homeroomName(c)}'.toLowerCase();
      return hay.contains(q);
    }).toList();

    Widget content;
    if (s.loading && s.classes.isEmpty) {
      content = const SkeletonList(rows: 5);
    } else if (s.error != null && s.classes.isEmpty) {
      content = ErrorState(message: s.error!, onRetry: _refresh);
    } else if (s.classes.isEmpty) {
      content = const EmptyState(
        title: 'Belum ada kelas',
        message:
            'Tambahkan kelas pada menu Kelas & Rombel terlebih dahulu sebelum mengatur kelompok penilaian.',
        icon: Icons.meeting_room_rounded,
      );
    } else if (filtered.isEmpty) {
      content = const EmptyState(
        title: 'Kelas tidak ditemukan',
        message: 'Coba kata kunci pencarian lain.',
        icon: Icons.search_off_rounded,
      );
    } else {
      content = RefreshIndicator(
        onRefresh: _refresh,
        child: ListView.builder(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(14, 4, 14, 24),
          itemCount: filtered.length,
          itemBuilder: (_, i) => _classCard(filtered[i]),
        ),
      );
    }

    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: emeraldAppBar('Kelompok Penilaian'),
      body: Column(children: [
        if (s.isReadOnly)
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 0),
            child: InfoBanner(
              message: _readOnlyMessage(),
              icon: s.isSubscriptionLocked
                  ? Icons.warning_amber_rounded
                  : Icons.lock_outline,
              tone: s.isSubscriptionLocked ? toneRose : toneAmber,
            ),
          ),
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 6),
          child: TextField(
            controller: _searchCtrl,
            onChanged: (v) => setState(() => _query = v),
            decoration: InputDecoration(
              hintText: 'Cari kelas untuk kelola kelompok penilaian...',
              isDense: true,
              prefixIcon: const Icon(Icons.search_rounded),
              suffixIcon: _query.isEmpty
                  ? null
                  : IconButton(
                      tooltip: 'Hapus pencarian',
                      icon: const Icon(Icons.close_rounded),
                      onPressed: () {
                        _searchCtrl.clear();
                        setState(() => _query = '');
                      },
                    ),
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
          child: Row(children: [
            const Icon(Icons.layers_rounded,
                size: 16, color: AppColors.emeraldDark),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                'Pilih kelas (${filtered.length} kelas)',
                style: const TextStyle(
                  fontSize: 12.5,
                  fontWeight: FontWeight.w700,
                  color: AppColors.slate600,
                ),
              ),
            ),
          ]),
        ),
        if (_loadingCounts && s.classes.isNotEmpty)
          const LinearProgressIndicator(minHeight: 2),
        Expanded(child: content),
      ]),
    );
  }

  Widget _classCard(JsonMap cls) {
    final cid = entityId(cls);
    final name = jStr(cls['name'], '-');
    final level = jStr(cls['level'], '-');
    final wali = _homeroomName(cls);
    final students = _studentCountInClass(cid);
    final count = _groupCounts[cid];
    final tone = avatarToneFor(name);

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Semantics(
        button: true,
        label: 'Buka kelompok penilaian $name',
        child: Material(
          color: Colors.transparent,
          child: InkWell(
            borderRadius: BorderRadius.circular(20),
            onTap: () => _openClass(cls),
            child: SoftCard(
              padding: const EdgeInsets.all(14),
              child: Row(children: [
                Container(
                  width: 46,
                  height: 46,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: tone.background,
                    borderRadius: BorderRadius.circular(15),
                    border: Border.all(color: tone.border),
                  ),
                  child: Icon(Icons.meeting_room_rounded,
                      size: 24, color: tone.foreground),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          name,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 15,
                            fontWeight: FontWeight.w800,
                            color: AppColors.slate900,
                          ),
                        ),
                        const SizedBox(height: 3),
                        Text(
                          'Tingkat $level · $students siswa'
                          '${wali.isEmpty ? '' : ' · Wali: $wali'}',
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500),
                        ),
                        if (count != null) ...[
                          const SizedBox(height: 6),
                          Wrap(spacing: 6, runSpacing: 4, children: [
                            Pill(
                              count == 0
                                  ? 'Belum ada kelompok'
                                  : '$count kelompok penilaian',
                              tone: count > 0 ? toneEmerald : toneAmber,
                              icon: Icons.layers_rounded,
                            ),
                          ]),
                        ],
                      ]),
                ),
                const SizedBox(width: 6),
                const Icon(Icons.chevron_right_rounded,
                    color: AppColors.slate400),
              ]),
            ),
          ),
        ),
      ),
    );
  }
}

// ===========================================================================
// 2. Daftar Kelompok Penilaian per Kelas (CRUD + Copy)
// ===========================================================================

class ClassAssessmentGroupsScreen extends StatefulWidget {
  const ClassAssessmentGroupsScreen({super.key, required this.cls});

  final JsonMap cls;

  @override
  State<ClassAssessmentGroupsScreen> createState() =>
      _ClassAssessmentGroupsScreenState();
}

class _ClassAssessmentGroupsScreenState
    extends State<ClassAssessmentGroupsScreen> {
  List<JsonMap> _groups = [];
  bool _loading = true;
  bool _busy = false;
  String? _error;

  String get _classId => entityId(widget.cls);
  String get _className => jStr(widget.cls['name'], 'Kelas');
  bool get _canWrite => apiClient.isAdminLike && !appSession.isReadOnly;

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
      final res = await apiClient.get(
        '/classes/$_classId/assessment-groups',
        query: {'offset': 0, 'limit': 100, ...appSession.schoolQuery},
      );
      if (!mounted) return;
      setState(() => _groups = jList(res));
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = formatAssessmentGroupError(
            e,
            fallback: 'Gagal memuat kelompok penilaian.',
          ));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _openCreateSheet() async {
    if (!_canWrite) return;
    final createdName = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _GroupNameSheet(
        title: 'Kelompok Penilaian Baru',
        subtitle: 'Kelas: $_className',
        submitLabel: 'Buat Kelompok',
        onSubmit: (name) async {
          final schoolId = appSession.schoolIdFor(widget.cls);
          final payload = apiClient.stripSchoolId({
            'name': name,
            'class_id': _classId,
            if (apiClient.isSuperAdmin &&
                schoolId != null &&
                schoolId.isNotEmpty)
              'school_id': schoolId,
          });
          await apiClient.post(
            '/assessment-groups',
            body: payload,
            query: appSession.schoolQuery,
          );
        },
      ),
    );
    if (createdName == null || !mounted) return;
    showSnack(context, 'Kelompok "$createdName" berhasil dibuat.');
    await _load();
  }

  Future<void> _openRenameSheet(JsonMap group) async {
    if (!_canWrite) return;
    final groupId = entityId(group);
    final currentName = jStr(group['name']);
    final updatedName = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _GroupNameSheet(
        title: 'Ubah Nama Kelompok',
        subtitle: 'Kelas: $_className',
        initialName: currentName,
        submitLabel: 'Simpan Nama',
        onSubmit: (name) async {
          if (name == currentName.trim()) return;
          await apiClient.put(
            '/assessment-groups/$groupId',
            body: {'name': name},
            query: appSession.schoolQuery,
          );
        },
      ),
    );
    if (updatedName == null || !mounted) return;
    if (updatedName == currentName.trim()) {
      showSnack(context, 'Nama kelompok tidak berubah.');
      return;
    }
    showSnack(context, 'Nama kelompok diubah menjadi "$updatedName".');
    await _load();
  }

  Future<void> _openCopySheet(JsonMap group) async {
    if (!_canWrite) return;
    final sourceSchoolId = jStr(
      group['school_id'],
      jStr(widget.cls['school_id']),
    ).trim();
    final classes = appSession.classes.where((c) {
      if (entityId(c).isEmpty) return false;
      final clsSchoolId = jStr(c['school_id']).trim();
      if (sourceSchoolId.isEmpty || clsSchoolId.isEmpty) return false;
      return clsSchoolId == sourceSchoolId;
    }).toList();
    if (classes.isEmpty) {
      showSnack(context, 'Tidak ada kelas lain di sekolah ini', error: true);
      return;
    }
    final result = await showModalBottomSheet<_CopyResult>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (_) => _CopyGroupSheet(
        sourceClass: widget.cls,
        group: group,
        classes: classes,
      ),
    );
    if (result == null || !mounted) return;
    showSnack(
      context,
      'Kelompok "${result.name}" disalin ke ${result.targetClassName} '
      '(${result.copiedSubjectsCount} item TP).',
    );
    if (result.targetClassId == _classId) {
      await _load();
    }
  }

  Future<void> _deleteGroup(JsonMap group) async {
    if (!_canWrite || _busy) return;
    final groupId = entityId(group);
    final name = jStr(group['name'], '-');
    final subjectCount = extractGroupSubjects(group).length;
    final ok = await confirmDialog(
      context,
      title: 'Hapus kelompok penilaian?',
      message: subjectCount > 0
          ? 'Kelompok "$name" beserta $subjectCount pemetaan TP di dalamnya akan dihapus. Tindakan ini tidak dapat dibatalkan.'
          : 'Kelompok "$name" akan dihapus. Tindakan ini tidak dapat dibatalkan.',
      confirmLabel: 'Hapus',
      danger: true,
    );
    if (!ok || !mounted) return;
    setState(() => _busy = true);
    try {
      await apiClient.delete(
        '/assessment-groups/$groupId',
        query: appSession.schoolQuery,
      );
      if (!mounted) return;
      showSnack(context, 'Kelompok "$name" berhasil dihapus.');
      await _load();
    } catch (e) {
      if (!mounted) return;
      showSnack(
        context,
        formatAssessmentGroupError(e, fallback: 'Gagal menghapus kelompok.'),
        error: true,
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openDetail(JsonMap group) async {
    final changed = await Navigator.of(context).push<bool>(
      MaterialPageRoute<bool>(
        builder: (_) => AssessmentGroupDetailScreen(
          cls: widget.cls,
          group: group,
        ),
      ),
    );
    if (changed == true && mounted) {
      await _load();
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([apiClient, appSession]),
      builder: (context, _) {
        final canWrite = _canWrite;
        final level = jStr(widget.cls['level'], '-');
        final students = _studentCountInClass(_classId);
        final wali = _homeroomName(widget.cls);

        Widget content;
        if (_loading && _groups.isEmpty) {
          content = const SkeletonList(rows: 4);
        } else if (_error != null && _groups.isEmpty) {
          content = ErrorState(message: _error!, onRetry: _load);
        } else if (_groups.isEmpty) {
          content = EmptyState(
            title: 'Belum ada kelompok penilaian',
            message: canWrite
                ? 'Buat kelompok penilaian untuk menentukan elemen dan TP rapor di $_className.'
                : 'Belum ada kelompok penilaian yang diatur untuk $_className.',
            icon: Icons.layers_rounded,
            actionLabel: canWrite ? 'Buat Kelompok' : null,
            onAction: canWrite ? _openCreateSheet : null,
          );
        } else {
          content = RefreshIndicator(
            onRefresh: _load,
            child: ListView.builder(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.fromLTRB(14, 4, 14, 96),
              itemCount: _groups.length,
              itemBuilder: (_, i) => _groupCard(_groups[i], canWrite),
            ),
          );
        }

        return Scaffold(
          backgroundColor: AppColors.slate50,
          appBar: emeraldAppBar('Kelompok Penilaian'),
          floatingActionButton: canWrite
              ? FloatingActionButton.extended(
                  heroTag: 'fab-assessment-groups-$_classId',
                  backgroundColor: AppColors.emerald,
                  foregroundColor: Colors.white,
                  onPressed: _busy ? null : _openCreateSheet,
                  icon: const Icon(Icons.add_rounded),
                  label: const Text(
                    'Kelompok Baru',
                    style: TextStyle(fontWeight: FontWeight.w800),
                  ),
                )
              : null,
          body: Column(children: [
            Container(
              width: double.infinity,
              margin: const EdgeInsets.fromLTRB(14, 12, 14, 8),
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.circular(18),
                border: Border.all(color: AppColors.slate200),
              ),
              child: Row(children: [
                Container(
                  width: 42,
                  height: 42,
                  decoration: BoxDecoration(
                    color: toneEmerald.background,
                    borderRadius: BorderRadius.circular(13),
                    border: Border.all(color: toneEmerald.border),
                  ),
                  child: const Icon(Icons.meeting_room_rounded,
                      size: 22, color: AppColors.emeraldDark),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          _className,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 15.5,
                            fontWeight: FontWeight.w800,
                            color: AppColors.slate900,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          'Tingkat $level · $students siswa'
                          '${wali.isEmpty ? '' : ' · Wali: $wali'}',
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500),
                        ),
                      ]),
                ),
                Pill('${_groups.length} grup', tone: toneIndigo),
              ]),
            ),
            if (appSession.isReadOnly)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 14),
                child: InfoBanner(
                  message: _readOnlyMessage(),
                  icon: appSession.isSubscriptionLocked
                      ? Icons.warning_amber_rounded
                      : Icons.lock_outline,
                  tone: appSession.isSubscriptionLocked ? toneRose : toneAmber,
                ),
              ),
            if ((_loading && _groups.isNotEmpty) || _busy)
              const LinearProgressIndicator(minHeight: 2),
            Expanded(child: content),
          ]),
        );
      },
    );
  }

  Widget _groupCard(JsonMap group, bool canWrite) {
    final name = jStr(group['name'], '-');
    final subjects = extractGroupSubjects(group);
    final rootCount = countGroupRootSubjects(group);
    final tone = avatarToneFor(name);

    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: SoftCard(
        padding: EdgeInsets.zero,
        child: ClipRRect(
          borderRadius: BorderRadius.circular(20),
          child: InkWell(
            onTap: () => _openDetail(group),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Container(
                        width: 42,
                        height: 42,
                        alignment: Alignment.center,
                        decoration: BoxDecoration(
                          color: tone.background,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: tone.border),
                        ),
                        child: Icon(Icons.layers_rounded,
                            size: 22, color: tone.foreground),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                name,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                  fontSize: 15,
                                  fontWeight: FontWeight.w800,
                                  color: AppColors.slate900,
                                ),
                              ),
                              const SizedBox(height: 6),
                              Wrap(spacing: 6, runSpacing: 4, children: [
                                if (subjects.isEmpty)
                                  const Pill(
                                    'Belum ada TP',
                                    tone: toneAmber,
                                    icon: Icons.info_outline_rounded,
                                  )
                                else ...[
                                  if (rootCount > 0)
                                    Pill(
                                      '$rootCount elemen',
                                      tone: toneEmerald,
                                      icon: Icons.account_tree_rounded,
                                    ),
                                  Pill(
                                    '${subjects.length} item TP',
                                    tone: toneSky,
                                    icon: Icons.checklist_rounded,
                                  ),
                                ],
                              ]),
                            ]),
                      ),
                      if (canWrite)
                        Semantics(
                          label: 'Menu aksi kelompok $name',
                          child: PopupMenuButton<String>(
                            tooltip: 'Aksi kelompok',
                            icon: const Icon(Icons.more_vert_rounded,
                                color: AppColors.slate600),
                            onSelected: (v) {
                              if (v == 'assign') _openDetail(group);
                              if (v == 'rename') _openRenameSheet(group);
                              if (v == 'copy') _openCopySheet(group);
                              if (v == 'delete') _deleteGroup(group);
                            },
                            itemBuilder: (_) => const [
                              PopupMenuItem(
                                value: 'assign',
                                child: ListTile(
                                  dense: true,
                                  leading: Icon(Icons.checklist_rounded,
                                      color: AppColors.emeraldDark),
                                  title: Text('Atur TP / Kurikulum'),
                                ),
                              ),
                              PopupMenuItem(
                                value: 'rename',
                                child: ListTile(
                                  dense: true,
                                  leading: Icon(Icons.edit_outlined),
                                  title: Text('Ubah Nama'),
                                ),
                              ),
                              PopupMenuItem(
                                value: 'copy',
                                child: ListTile(
                                  dense: true,
                                  leading: Icon(Icons.copy_all_rounded,
                                      color: AppColors.indigo),
                                  title: Text('Salin ke Kelas Lain'),
                                ),
                              ),
                              PopupMenuItem(
                                value: 'delete',
                                child: ListTile(
                                  dense: true,
                                  leading: Icon(Icons.delete_outline,
                                      color: Color(0xFFBE123C)),
                                  title: Text(
                                    'Hapus Kelompok',
                                    style: TextStyle(color: Color(0xFFBE123C)),
                                  ),
                                ),
                              ),
                            ],
                          ),
                        )
                      else
                        const Padding(
                          padding: EdgeInsets.all(10),
                          child: Icon(Icons.chevron_right_rounded,
                              color: AppColors.slate400),
                        ),
                    ]),
                    const SizedBox(height: 10),
                    const Divider(height: 1, color: AppColors.slate100),
                    const SizedBox(height: 6),
                    Row(children: [
                      Expanded(
                        child: Text(
                          canWrite
                              ? 'Ketuk untuk atur daftar TP & indikator'
                              : 'Ketuk untuk melihat daftar TP',
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500),
                        ),
                      ),
                      TextButton.icon(
                        style: TextButton.styleFrom(
                          minimumSize: const Size(48, 40),
                          foregroundColor: AppColors.emeraldDark,
                        ),
                        onPressed: () => _openDetail(group),
                        icon: Icon(
                          canWrite
                              ? Icons.checklist_rounded
                              : Icons.visibility_outlined,
                          size: 18,
                        ),
                        label: Text(
                          canWrite ? 'Atur TP' : 'Lihat TP',
                          style: const TextStyle(fontWeight: FontWeight.w800),
                        ),
                      ),
                    ]),
                  ]),
            ),
          ),
        ),
      ),
    );
  }
}

// ===========================================================================
// 3. Detail Kelompok Penilaian & Penetapan TP (Tree + Tri-State Checkbox)
// ===========================================================================

class AssessmentGroupDetailScreen extends StatefulWidget {
  const AssessmentGroupDetailScreen({
    super.key,
    required this.cls,
    required this.group,
  });

  final JsonMap cls;
  final JsonMap group;

  @override
  State<AssessmentGroupDetailScreen> createState() =>
      _AssessmentGroupDetailScreenState();
}

class _AssessmentGroupDetailScreenState
    extends State<AssessmentGroupDetailScreen> {
  final TextEditingController _searchCtrl = TextEditingController();

  SubjectTreeIndex _tree = SubjectTreeIndex.fromNodes(const []);
  Set<String> _selectedIds = {};
  Set<String> _initialIds = {};
  final Map<String, bool> _openState = {};

  bool _loading = true;
  bool _saving = false;
  bool _savedAtLeastOnce = false;
  String? _loadError;
  String? _saveError;
  String _query = '';
  String _category = 'all';

  String get _classId => entityId(widget.cls);
  String get _className => jStr(widget.cls['name'], 'Kelas');
  String get _groupId => entityId(widget.group);
  String get _groupName => jStr(widget.group['name'], 'Kelompok Penilaian');
  bool get _canWrite => apiClient.isAdminLike && !appSession.isReadOnly;

  bool get _hasUnsavedChanges {
    if (_selectedIds.length != _initialIds.length) return true;
    for (final id in _selectedIds) {
      if (!_initialIds.contains(id)) return true;
    }
    return false;
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      final results = await Future.wait([
        apiClient.get(
          '/subjects',
          query: {
            'offset': 0,
            'limit': 1000,
            'roots_only': 'true',
            ...appSession.schoolQuery,
          },
        ),
        apiClient.get(
          '/classes/$_classId/assessment-groups',
          query: {'offset': 0, 'limit': 100, ...appSession.schoolQuery},
        ),
      ]);

      var rawSubjects = jList(results[0]);
      if (rawSubjects.isEmpty) {
        final fallback = await apiClient.get(
          '/subjects',
          query: {'offset': 0, 'limit': 1000, ...appSession.schoolQuery},
        );
        rawSubjects = jList(fallback);
      }

      final freshGroups = jList(results[1]);
      JsonMap currentGroup = widget.group;
      for (final g in freshGroups) {
        if (entityId(g) == _groupId) {
          currentGroup = g;
          break;
        }
      }

      final tree = SubjectTreeIndex.fromNodes(rawSubjects);
      final assignedBookIds = extractGroupSubjects(currentGroup)
          .map((s) => jStr(s['book_id']))
          .where((id) => id.isNotEmpty);
      final normalized = tree.normalizeSelection(assignedBookIds);

      if (!mounted) return;
      setState(() {
        _tree = tree;
        _selectedIds = normalized;
        _initialIds = Set<String>.from(normalized);
        _saveError = null;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loadError = formatAssessmentGroupError(
          e,
          fallback: 'Gagal memuat katalog kurikulum.',
        );
      });
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  bool _isOpen(String id, String lowerQuery) {
    final explicit = _openState[id];
    if (explicit != null) return explicit;
    if (lowerQuery.isNotEmpty) {
      return _tree
          .directChildren(id)
          .any((cid) => _tree.subtreeMatches(cid, lowerQuery));
    }
    return false;
  }

  void _setAllOpen(bool open) {
    setState(() {
      for (final id in _tree.byId.keys) {
        if (_tree.directChildren(id).isNotEmpty) {
          _openState[id] = open;
        }
      }
    });
  }

  void _toggleSelect(String id) {
    if (!_canWrite || _saving) return;
    HapticFeedback.selectionClick();
    setState(() {
      _selectedIds = _tree.toggleNode(id, _selectedIds);
      _saveError = null;
    });
  }

  Future<void> _confirmAndSave() async {
    if (!_canWrite || _saving) return;
    final cleanSelection = _tree.normalizeSelection(_selectedIds);
    final totalSelected = cleanSelection.length;
    final leafCount = _tree.countSelectedLeaves(cleanSelection);

    final ok = await confirmDialog(
      context,
      title: totalSelected == 0
          ? 'Kosongkan daftar TP?'
          : 'Simpan penetapan TP?',
      message: totalSelected == 0
          ? 'Anda memilih 0 TP untuk kelompok "$_groupName". '
              'Seluruh TP yang sebelumnya terpasang pada kelompok ini akan dihapus. Lanjutkan?'
          : 'Simpan $leafCount TP/indikator ($totalSelected simpul kurikulum) '
              'ke kelompok "$_groupName"?\n\n'
              'Catatan: daftar TP sebelumnya akan diganti seluruhnya dengan pilihan ini.',
      confirmLabel: totalSelected == 0 ? 'Ya, Kosongkan' : 'Simpan TP',
      danger: totalSelected == 0,
    );
    if (!ok || !mounted) return;

    setState(() {
      _saving = true;
      _saveError = null;
    });
    try {
      await apiClient.put(
        '/assessment-groups/$_groupId/subjects',
        body: {'book_ids': cleanSelection.toList()},
        query: appSession.schoolQuery,
      );
      if (!mounted) return;
      setState(() {
        _selectedIds = Set<String>.from(cleanSelection);
        _initialIds = Set<String>.from(cleanSelection);
        _savedAtLeastOnce = true;
        _saving = false;
      });
      showSnack(
        context,
        totalSelected == 0
            ? 'Daftar TP pada "$_groupName" dikosongkan.'
            : 'Penetapan TP tersimpan ($leafCount TP/indikator).',
      );
      Navigator.of(context).pop(true);
    } catch (e) {
      if (!mounted) return;
      final msg = formatAssessmentGroupError(
        e,
        fallback: 'Gagal menyimpan penetapan TP.',
      );
      setState(() {
        _saving = false;
        _saveError = msg;
      });
      showSnack(
        context,
        'Gagal menyimpan TP. Periksa koneksi lalu simpan ulang.',
        error: true,
      );
    }
  }

  Future<void> _handleBack() async {
    if (_saving) return;
    if (_canWrite && _hasUnsavedChanges) {
      final leave = await confirmDialog(
        context,
        title: 'Perubahan belum disimpan',
        message:
            'Pilihan TP Anda belum disimpan ke server. Keluar tanpa menyimpan?',
        confirmLabel: 'Keluar',
        danger: true,
      );
      if (!leave || !mounted) return;
    }
    Navigator.of(context).pop(_savedAtLeastOnce);
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([apiClient, appSession]),
      builder: (context, _) => _buildScaffold(context),
    );
  }

  Widget _buildScaffold(BuildContext context) {
    final canWrite = _canWrite;
    final lowerQuery = _query.trim().toLowerCase();
    final categories = _tree.collectCategories();
    final selectedLeaves = _tree.countSelectedLeaves(_selectedIds);
    final totalLeaves = _tree.totalLeaves;

    final visibleRoots = _tree.roots.where((root) {
      final id = entityId(root);
      if (!_tree.hasCategory(id, _category)) return false;
      if (lowerQuery.isNotEmpty && !_tree.subtreeMatches(id, lowerQuery)) {
        return false;
      }
      return true;
    }).toList();

    Widget content;
    if (_loading && _tree.isEmpty) {
      content = const SkeletonList(rows: 6);
    } else if (_loadError != null && _tree.isEmpty) {
      content = ErrorState(message: _loadError!, onRetry: _load);
    } else if (_tree.isEmpty) {
      content = const EmptyState(
        title: 'Belum ada data kurikulum',
        message:
            'Tambahkan Elemen, CP, TP, dan Indikator pada menu Elemen & Capaian terlebih dahulu.',
        icon: Icons.account_tree_rounded,
      );
    } else if (visibleRoots.isEmpty) {
      content = const EmptyState(
        title: 'TP tidak ditemukan',
        message: 'Coba ubah kata kunci pencarian atau pilih kategori lain.',
        icon: Icons.search_off_rounded,
      );
    } else {
      content = RefreshIndicator(
        onRefresh: _load,
        child: ListView.builder(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(14, 4, 14, 24),
          itemCount: visibleRoots.length,
          itemBuilder: (_, i) => Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: _treeNode(entityId(visibleRoots[i]), 0, lowerQuery, canWrite),
          ),
        ),
      );
    }

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _handleBack();
      },
      child: Scaffold(
        backgroundColor: AppColors.slate50,
        appBar: emeraldAppBar(_groupName),
        body: Column(children: [
          Container(
            width: double.infinity,
            margin: const EdgeInsets.fromLTRB(14, 12, 14, 6),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: Colors.white,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: AppColors.slate200),
            ),
            child: Row(children: [
              const Icon(Icons.layers_rounded,
                  size: 18, color: AppColors.emeraldDark),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  '$_className · $selectedLeaves/$totalLeaves TP/indikator dipilih',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate700,
                  ),
                ),
              ),
              if (_hasUnsavedChanges && canWrite)
                const Pill('Belum disimpan', tone: toneAmber),
            ]),
          ),
          if (!canWrite)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14),
              child: InfoBanner(
                message: _readOnlyMessage(),
                icon: appSession.isSubscriptionLocked
                    ? Icons.warning_amber_rounded
                    : Icons.lock_outline,
                tone: appSession.isSubscriptionLocked ? toneRose : toneAmber,
              ),
            ),
          if (_saveError != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14),
              child: InfoBanner(
                message:
                    'Gagal menyimpan daftar TP: $_saveError\n'
                    'Karena penyimpanan mengganti seluruh daftar TP sebelumnya, '
                    'pilihan Anda tetap dipertahankan. Silakan simpan ulang.',
                icon: Icons.error_outline_rounded,
                tone: toneRose,
              ),
            ),
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 6, 14, 6),
            child: TextField(
              controller: _searchCtrl,
              onChanged: (v) => setState(() {
                _query = v;
                _openState.clear();
              }),
              decoration: InputDecoration(
                hintText: 'Cari elemen, CP, TP, indikator, atau kode...',
                isDense: true,
                prefixIcon: const Icon(Icons.search_rounded),
                suffixIcon: _query.isEmpty
                    ? null
                    : IconButton(
                        tooltip: 'Hapus pencarian',
                        icon: const Icon(Icons.close_rounded),
                        onPressed: () {
                          _searchCtrl.clear();
                          setState(() {
                            _query = '';
                            _openState.clear();
                          });
                        },
                      ),
              ),
            ),
          ),
          if (categories.length > 1) _categoryChips(categories),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 8, 2),
            child: Row(children: [
              Expanded(
                child: Text(
                  '${_selectedIds.length} simpul dipilih',
                  style: const TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: AppColors.slate500,
                  ),
                ),
              ),
              TextButton.icon(
                style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  foregroundColor: AppColors.emeraldDark,
                ),
                onPressed: () => _setAllOpen(true),
                icon: const Icon(Icons.unfold_more_rounded, size: 18),
                label: const Text(
                  'Buka semua',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800),
                ),
              ),
              TextButton.icon(
                style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  foregroundColor: AppColors.slate600,
                ),
                onPressed: () => _setAllOpen(false),
                icon: const Icon(Icons.unfold_less_rounded, size: 18),
                label: const Text(
                  'Tutup',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800),
                ),
              ),
            ]),
          ),
          if ((_loading && !_tree.isEmpty) || _saving)
            const LinearProgressIndicator(minHeight: 2),
          Expanded(child: content),
        ]),
        bottomNavigationBar: canWrite
            ? _SaveBar(
                selectedNodes: _selectedIds.length,
                selectedLeaves: selectedLeaves,
                saving: _saving,
                hasError: _saveError != null,
                disabled: _loading || _loadError != null || _tree.isEmpty,
                onSave: _confirmAndSave,
              )
            : null,
      ),
    );
  }

  Widget _categoryChips(List<String> cats) {
    Widget chip(String code, String label) {
      final selected = _category == code;
      return Padding(
        padding: const EdgeInsets.only(right: 8),
        child: ChoiceChip(
          label: Text(
            label,
            style: TextStyle(
              fontSize: 12.5,
              fontWeight: FontWeight.w800,
              color: selected ? Colors.white : AppColors.slate700,
            ),
          ),
          selected: selected,
          showCheckmark: false,
          selectedColor: AppColors.emerald,
          backgroundColor: Colors.white,
          side: BorderSide(
            color: selected ? AppColors.emerald : AppColors.slate200,
          ),
          shape: const StadiumBorder(),
          onSelected: (_) => setState(() => _category = code),
        ),
      );
    }

    return SizedBox(
      height: 42,
      child: ListView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 14),
        children: [
          chip('all', 'Semua'),
          for (final c in cats) chip(c, subjectCategoryLabel(c)),
        ],
      ),
    );
  }

  Widget _treeNode(String id, int depth, String lowerQuery, bool canWrite) {
    final node = _tree.byId[id];
    if (node == null) return const SizedBox.shrink();
    final kids = _tree.visibleChildren(id, lowerQuery);
    final open = _isOpen(id, lowerQuery);

    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _nodeCard(id, node, depth, open, canWrite),
      if (open && kids.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Column(children: [
            for (var i = 0; i < kids.length; i++)
              CustomPaint(
                painter: _TreeElbowPainter(
                  isLast: i == kids.length - 1,
                  tickY: 26,
                ),
                child: Padding(
                  padding: EdgeInsets.only(
                    left: 20,
                    bottom: i == kids.length - 1 ? 0 : 8,
                  ),
                  child: _treeNode(kids[i], depth + 1, lowerQuery, canWrite),
                ),
              ),
          ]),
        ),
    ]);
  }

  Widget _nodeCard(
    String id,
    JsonMap node,
    int depth,
    bool open,
    bool canWrite,
  ) {
    final type = jStr(node['node_type']);
    final tone = _nodeTone(type);
    final code = jStr(node['code']);
    final semester = jInt(node['semester']);
    final title = _tree.titleOf(id);
    final hasKids = _tree.directChildren(id).isNotEmpty;
    final isRoot = depth == 0;
    final state = _tree.selectionState(id, _selectedIds);
    final progress = _tree.leafProgress(id, _selectedIds);

    final bool? checkboxValue = switch (state) {
      NodeSelectionState.all => true,
      NodeSelectionState.partial => null,
      NodeSelectionState.none => false,
    };

    return Container(
      decoration: BoxDecoration(
        color: state == NodeSelectionState.none
            ? Colors.white
            : const Color(0xFFF0FDF4),
        borderRadius: BorderRadius.circular(isRoot ? 16 : 13),
        border: Border.all(
          color: state == NodeSelectionState.all
              ? AppColors.emerald
              : state == NodeSelectionState.partial
                  ? AppColors.emeraldLight
                  : (isRoot ? tone.border : AppColors.slate200),
        ),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(isRoot ? 16 : 13),
        child: InkWell(
          onTap: hasKids
              ? () => setState(() => _openState[id] = !open)
              : (canWrite ? () => _toggleSelect(id) : null),
          child: IntrinsicHeight(
            child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Container(width: isRoot ? 5 : 4, color: tone.foreground),
              Semantics(
                label: 'Pilih $title',
                checked: state == NodeSelectionState.all,
                child: SizedBox(
                  width: 48,
                  child: Center(
                    child: Checkbox(
                      tristate: true,
                      value: checkboxValue,
                      activeColor: AppColors.emerald,
                      materialTapTargetSize: MaterialTapTargetSize.padded,
                      onChanged: canWrite && !_saving
                          ? (_) => _toggleSelect(id)
                          : null,
                    ),
                  ),
                ),
              ),
              Expanded(
                child: Padding(
                  padding: EdgeInsets.fromLTRB(
                    2,
                    isRoot ? 11 : 9,
                    hasKids ? 2 : 12,
                    isRoot ? 11 : 9,
                  ),
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Wrap(spacing: 5, runSpacing: 4, children: [
                          Pill(subjectNodeTypeLabel(type), tone: tone),
                          if (code.isNotEmpty)
                            Pill(code,
                                tone: toneNeutral, icon: Icons.tag_rounded),
                          if (semester != 0)
                            Pill('Sem $semester',
                                tone: toneSky, icon: Icons.layers_rounded),
                          if (hasKids)
                            Pill(
                              '${progress.selected}/${progress.total} TP',
                              tone: progress.selected == progress.total
                                  ? toneEmerald
                                  : progress.selected > 0
                                      ? toneIndigo
                                      : toneNeutral,
                            ),
                        ]),
                        const SizedBox(height: 6),
                        Text(
                          title,
                          style: TextStyle(
                            fontSize: isRoot ? 14.5 : 13,
                            height: 1.35,
                            fontWeight:
                                isRoot ? FontWeight.w800 : FontWeight.w600,
                            color: AppColors.slate900,
                          ),
                        ),
                      ]),
                ),
              ),
              if (hasKids)
                Semantics(
                  button: true,
                  label: open ? 'Tutup turunan $title' : 'Buka turunan $title',
                  child: InkWell(
                    onTap: () => setState(() => _openState[id] = !open),
                    child: SizedBox(
                      width: 48,
                      child: Center(
                        child: AnimatedRotation(
                          turns: open ? 0.5 : 0,
                          duration: const Duration(milliseconds: 180),
                          child: const Icon(Icons.expand_more_rounded,
                              color: AppColors.slate500),
                        ),
                      ),
                    ),
                  ),
                ),
            ]),
          ),
        ),
      ),
    );
  }
}

class _SaveBar extends StatelessWidget {
  const _SaveBar({
    required this.selectedNodes,
    required this.selectedLeaves,
    required this.saving,
    required this.hasError,
    required this.disabled,
    required this.onSave,
  });

  final int selectedNodes;
  final int selectedLeaves;
  final bool saving;
  final bool hasError;
  final bool disabled;
  final VoidCallback onSave;

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: const BoxDecoration(
        color: Colors.white,
        border: Border(top: BorderSide(color: AppColors.slate200)),
        boxShadow: [
          BoxShadow(
            color: Color(0x140F172A),
            blurRadius: 12,
            offset: Offset(0, -3),
          ),
        ],
      ),
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
          child: Row(children: [
            Expanded(
              child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '$selectedLeaves TP/indikator dipilih',
                      style: const TextStyle(
                        fontSize: 13.5,
                        fontWeight: FontWeight.w800,
                        color: AppColors.slate900,
                      ),
                    ),
                    Text(
                      '$selectedNodes total item kurikulum',
                      style: const TextStyle(
                        fontSize: 11.5,
                        color: AppColors.slate500,
                      ),
                    ),
                  ]),
            ),
            const SizedBox(width: 12),
            FilledButton.icon(
              style: FilledButton.styleFrom(
                minimumSize: const Size(140, 48),
                backgroundColor: hasError
                    ? const Color(0xFFBE123C)
                    : AppColors.emerald,
              ),
              onPressed: (disabled || saving) ? null : onSave,
              icon: saving
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: Colors.white,
                      ),
                    )
                  : Icon(hasError ? Icons.refresh_rounded : Icons.save_rounded),
              label: Text(
                saving
                    ? 'Menyimpan...'
                    : (hasError ? 'Simpan Ulang' : 'Simpan TP'),
                style: const TextStyle(fontWeight: FontWeight.w800),
              ),
            ),
          ]),
        ),
      ),
    );
  }
}

class _TreeElbowPainter extends CustomPainter {
  const _TreeElbowPainter({required this.isLast, required this.tickY});

  final bool isLast;
  final double tickY;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = const Color(0xFFCBD5E1)
      ..strokeWidth = 2
      ..strokeCap = StrokeCap.round
      ..style = PaintingStyle.stroke;
    const x = 8.0;
    canvas.drawLine(
      const Offset(x, 0),
      Offset(x, isLast ? tickY : size.height),
      paint,
    );
    canvas.drawLine(Offset(x, tickY), Offset(x + 10, tickY), paint);
  }

  @override
  bool shouldRepaint(covariant _TreeElbowPainter old) =>
      old.isLast != isLast || old.tickY != tickY;
}

// ===========================================================================
// 4. Bottom Sheet Buat / Ubah Nama Kelompok
// ===========================================================================

class _GroupNameSheet extends StatefulWidget {
  const _GroupNameSheet({
    required this.title,
    required this.subtitle,
    required this.submitLabel,
    required this.onSubmit,
    this.initialName = '',
  });

  final String title;
  final String subtitle;
  final String submitLabel;
  final String initialName;
  final Future<void> Function(String name) onSubmit;

  @override
  State<_GroupNameSheet> createState() => _GroupNameSheetState();
}

class _GroupNameSheetState extends State<_GroupNameSheet> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _nameCtrl;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _nameCtrl = TextEditingController(text: widget.initialName);
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;
    final trimmed = _nameCtrl.text.trim();
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await widget.onSubmit(trimmed);
      if (!mounted) return;
      Navigator.of(context).pop(trimmed);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = formatAssessmentGroupError(
          e,
          fallback: 'Gagal menyimpan kelompok penilaian.',
        );
      });
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.of(context).viewInsets.bottom),
      child: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
          child: Form(
            key: _formKey,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    widget.title,
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    widget.subtitle,
                    style: const TextStyle(
                        fontSize: 13, color: AppColors.slate500),
                  ),
                  const SizedBox(height: 16),
                  TextFormField(
                    controller: _nameCtrl,
                    enabled: !_busy,
                    autofocus: true,
                    maxLength: 100,
                    textCapitalization: TextCapitalization.sentences,
                    decoration: const InputDecoration(
                      labelText: 'Nama Kelompok Penilaian *',
                      hintText: 'Mis. Intrakurikuler, Kokurikuler, PAI',
                    ),
                    validator: (v) {
                      final t = (v ?? '').trim();
                      if (t.isEmpty) return 'Nama kelompok wajib diisi.';
                      if (t.length > 100) {
                        return 'Nama kelompok maksimal 100 karakter.';
                      }
                      return null;
                    },
                    onFieldSubmitted: (_) => _busy ? null : _submit(),
                  ),
                  if (_error != null) ...[
                    const SizedBox(height: 10),
                    InfoBanner(
                      message: _error!,
                      icon: Icons.error_outline_rounded,
                      tone: toneRose,
                    ),
                  ],
                  const SizedBox(height: 14),
                  Row(children: [
                    Expanded(
                      child: OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(0, 48),
                        ),
                        onPressed:
                            _busy ? null : () => Navigator.of(context).pop(),
                        child: const Text('Batal'),
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      flex: 2,
                      child: FilledButton(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(0, 48),
                        ),
                        onPressed: _busy ? null : _submit,
                        child: _busy
                            ? const SizedBox(
                                width: 20,
                                height: 20,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                  color: Colors.white,
                                ),
                              )
                            : Text(
                                widget.submitLabel,
                                style: const TextStyle(
                                    fontWeight: FontWeight.w800),
                              ),
                      ),
                    ),
                  ]),
                ]),
          ),
        ),
      ),
    );
  }
}

// ===========================================================================
// 5. Bottom Sheet Salin Kelompok ke Kelas Lain
// ===========================================================================

class _CopyResult {
  const _CopyResult({
    required this.targetClassId,
    required this.targetClassName,
    required this.name,
    required this.copiedSubjectsCount,
  });

  final String targetClassId;
  final String targetClassName;
  final String name;
  final int copiedSubjectsCount;
}

class _CopyGroupSheet extends StatefulWidget {
  const _CopyGroupSheet({
    required this.sourceClass,
    required this.group,
    required this.classes,
  });

  final JsonMap sourceClass;
  final JsonMap group;
  final List<JsonMap> classes;

  @override
  State<_CopyGroupSheet> createState() => _CopyGroupSheetState();
}

class _CopyGroupSheetState extends State<_CopyGroupSheet> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _nameCtrl;
  late String _targetClassId;
  bool _nameTouched = false;
  bool _busy = false;
  String? _error;

  String get _sourceClassId => entityId(widget.sourceClass);
  String get _sourceGroupName => jStr(widget.group['name']);
  String get _sourceGroupId => entityId(widget.group);

  List<JsonMap> get _uniqueClasses {
    final seen = <String>{};
    final out = <JsonMap>[];
    for (final c in widget.classes) {
      final id = entityId(c);
      if (id.isNotEmpty && seen.add(id)) out.add(c);
    }
    return out;
  }

  String _suggestedNameFor(String classId) {
    if (classId == _sourceClassId) {
      return _truncate('$_sourceGroupName (Salinan)', 100);
    }
    return _truncate(_sourceGroupName, 100);
  }

  String _classNameOf(String id) {
    for (final c in _uniqueClasses) {
      if (entityId(c) == id) return jStr(c['name'], '-');
    }
    return '-';
  }

  @override
  void initState() {
    super.initState();
    final list = _uniqueClasses;
    JsonMap? other;
    for (final c in list) {
      if (entityId(c) != _sourceClassId) {
        other = c;
        break;
      }
    }
    _targetClassId =
        other != null ? entityId(other) : (list.isNotEmpty ? entityId(list.first) : '');
    _nameCtrl = TextEditingController(text: _suggestedNameFor(_targetClassId));
  }

  @override
  void dispose() {
    _nameCtrl.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_formKey.currentState!.validate()) return;
    if (_targetClassId.isEmpty) {
      setState(() => _error = 'Pilih kelas tujuan terlebih dahulu.');
      return;
    }
    final trimmed = _nameCtrl.text.trim();
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final res = await apiClient.post(
        '/assessment-groups/$_sourceGroupId/copy',
        body: {
          'name': trimmed,
          'class_id': _targetClassId,
        },
        query: appSession.schoolQuery,
      );
      if (!mounted) return;
      final created = jObject(res);
      final copiedSubjects = extractGroupSubjects(created);
      Navigator.of(context).pop(
        _CopyResult(
          targetClassId: _targetClassId,
          targetClassName: _classNameOf(_targetClassId),
          name: trimmed,
          copiedSubjectsCount: copiedSubjects.length,
        ),
      );
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = formatAssessmentGroupError(
          e,
          fallback: 'Gagal menyalin kelompok penilaian.',
        );
      });
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final classes = _uniqueClasses;
    final hasValidTarget =
        classes.any((c) => entityId(c) == _targetClassId);
    final initialClassId =
        hasValidTarget ? _targetClassId : (classes.isNotEmpty ? entityId(classes.first) : null);
    final sourceSubjectCount = extractGroupSubjects(widget.group).length;

    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.of(context).viewInsets.bottom),
      child: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
          child: Form(
            key: _formKey,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Text(
                    'Salin Kelompok Penilaian',
                    style: TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    'Sumber: $_sourceGroupName (${jStr(widget.sourceClass['name'])}, $sourceSubjectCount item TP)',
                    style: const TextStyle(
                        fontSize: 13, color: AppColors.slate600),
                  ),
                  const SizedBox(height: 12),
                  const InfoBanner(
                    message:
                        'Hanya struktur kelompok dan daftar TP/indikator yang disalin, bukan nilai siswa.',
                    icon: Icons.info_outline_rounded,
                    tone: toneSky,
                  ),
                  const SizedBox(height: 6),
                  if (classes.isEmpty)
                    const InfoBanner(
                      message: 'Belum ada kelas tujuan yang tersedia.',
                      icon: Icons.warning_amber_rounded,
                      tone: toneAmber,
                    )
                  else
                    DropdownButtonFormField<String>(
                      initialValue: initialClassId,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: 'Kelas Tujuan *',
                      ),
                      items: [
                        for (final c in classes)
                          DropdownMenuItem<String>(
                            value: entityId(c),
                            child: Text(
                              entityId(c) == _sourceClassId
                                  ? '${jStr(c['name'])} (kelas saat ini)'
                                  : jStr(c['name']),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                      ],
                      onChanged: _busy
                          ? null
                          : (v) {
                              if (v == null) return;
                              setState(() {
                                _targetClassId = v;
                                _error = null;
                                if (!_nameTouched) {
                                  _nameCtrl.text = _suggestedNameFor(v);
                                }
                              });
                            },
                      validator: (v) => (v == null || v.trim().isEmpty)
                          ? 'Kelas tujuan wajib dipilih.'
                          : null,
                    ),
                  const SizedBox(height: 12),
                  TextFormField(
                    controller: _nameCtrl,
                    enabled: !_busy,
                    maxLength: 100,
                    textCapitalization: TextCapitalization.sentences,
                    onChanged: (_) => _nameTouched = true,
                    decoration: const InputDecoration(
                      labelText: 'Nama Kelompok di Kelas Tujuan *',
                      hintText: 'Mis. Intrakurikuler',
                    ),
                    validator: (v) {
                      final t = (v ?? '').trim();
                      if (t.isEmpty) return 'Nama kelompok wajib diisi.';
                      if (t.length > 100) {
                        return 'Nama kelompok maksimal 100 karakter.';
                      }
                      return null;
                    },
                  ),
                  if (_error != null) ...[
                    const SizedBox(height: 10),
                    InfoBanner(
                      message: _error!,
                      icon: Icons.error_outline_rounded,
                      tone: toneRose,
                    ),
                  ],
                  const SizedBox(height: 14),
                  Row(children: [
                    Expanded(
                      child: OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(0, 48),
                        ),
                        onPressed:
                            _busy ? null : () => Navigator.of(context).pop(),
                        child: const Text('Batal'),
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      flex: 2,
                      child: FilledButton.icon(
                        style: FilledButton.styleFrom(
                          minimumSize: const Size(0, 48),
                        ),
                        onPressed: (_busy || classes.isEmpty) ? null : _submit,
                        icon: _busy
                            ? const SizedBox(
                                width: 18,
                                height: 18,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                  color: Colors.white,
                                ),
                              )
                            : const Icon(Icons.copy_all_rounded),
                        label: Text(
                          _busy ? 'Menyalin...' : 'Salin Kelompok',
                          style: const TextStyle(fontWeight: FontWeight.w800),
                        ),
                      ),
                    ),
                  ]),
                ]),
          ),
        ),
      ),
    );
  }
}
