import 'package:flutter/material.dart';

import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../core/workspace_controller.dart';
import '../widgets/common.dart';
import 'workspace/absensi_catatan_view.dart';
import 'workspace/evidence_view.dart';
import 'workspace/grades_view.dart';
import 'workspace/health_view.dart';
import 'workspace/narrative_view.dart';

enum _WorkspaceSection { grades, evidence, health, notes, narratives }

class _WorkspaceTabSpec {
  const _WorkspaceTabSpec(this.section, this.title, this.icon);

  final _WorkspaceSection section;
  final String title;
  final IconData icon;
}

/// Tab "Penilaian": daftar kelas, atau ruang penilaian bila kelas sudah dipilih.
class ClassPickerOrWorkspace extends StatelessWidget {
  const ClassPickerOrWorkspace({super.key});

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: appSession,
      builder: (context, _) {
        final cls = appSession.openClass;
        if (cls == null) return const _ClassPicker();
        return ClassWorkspaceScreen(
          key: ValueKey(
              '${entityId(cls)}|${appSession.termKey}|${appSession.isSdSmpSma}'),
          cls: cls,
        );
      },
    );
  }
}

class _ClassPicker extends StatelessWidget {
  const _ClassPicker();

  @override
  Widget build(BuildContext context) {
    final s = appSession;
    if (s.loading && s.classes.isEmpty) return const SkeletonList(rows: 4);
    if (s.classes.isEmpty) {
      return const EmptyState(
        title: 'Belum ada kelas',
        message: 'Kelas yang Anda ampu akan tampil di sini.',
        icon: Icons.class_outlined,
      );
    }
    return ListView(
      padding: const EdgeInsets.all(14),
      children: [
        const Text('Pilih Kelas untuk Dinilai',
            style: TextStyle(
                fontSize: 17,
                fontWeight: FontWeight.w800,
                color: AppColors.slate900)),
        const SizedBox(height: 4),
        Text(
            s.isSdSmpSma
                ? 'Buka ruang penilaian: nilai mata pelajaran, absensi & catatan wali kelas, serta deskripsi capaian.'
                : 'Buka ruang penilaian: indikator, foto bukti, kesehatan, absensi, dan narasi.',
            style: const TextStyle(color: AppColors.slate500, fontSize: 12.5)),
        const SizedBox(height: 12),
        ...s.classes.map((c) {
          final count = s.students
              .where((x) => jStr(x['class_id']) == entityId(c))
              .length;
          final fase = jStr(c['fase']);
          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: InkWell(
              borderRadius: BorderRadius.circular(20),
              onTap: s.termReady ? () => s.openWorkspace(c) : null,
              child: SoftCard(
                child: Row(children: [
                  Container(
                    width: 48,
                    height: 48,
                    decoration: BoxDecoration(
                        gradient: heroGradient,
                        borderRadius: BorderRadius.circular(15)),
                    child: const Icon(Icons.edit_note_rounded,
                        color: Colors.white),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(jStr(c['name']),
                              style: const TextStyle(
                                  fontWeight: FontWeight.w800, fontSize: 16.5)),
                          const SizedBox(height: 4),
                          Wrap(spacing: 6, runSpacing: 4, children: [
                            Pill('$count siswa',
                                tone: toneSky, icon: Icons.groups_2_rounded),
                            if (fase.isNotEmpty)
                              Pill('Fase $fase', tone: toneIndigo),
                          ]),
                        ]),
                  ),
                  Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                    decoration: BoxDecoration(
                        color: const Color(0xFFEEF2FF),
                        borderRadius: BorderRadius.circular(20)),
                    child: const Text('Buka →',
                        style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w800,
                            color: AppColors.indigo)),
                  ),
                ]),
              ),
            ),
          );
        }),
      ],
    );
  }
}

class ClassWorkspaceScreen extends StatefulWidget {
  const ClassWorkspaceScreen({super.key, required this.cls});

  final JsonMap cls;

  @override
  State<ClassWorkspaceScreen> createState() => _ClassWorkspaceScreenState();
}

class _ClassWorkspaceScreenState extends State<ClassWorkspaceScreen>
    with SingleTickerProviderStateMixin {
  late final WorkspaceController _ctrl;
  late final TabController _tabs;
  late final List<_WorkspaceTabSpec> _specs;
  String? _focusStudentId;

  List<_WorkspaceTabSpec> _buildSpecs() {
    final isSdSmpSma = appSession.isSdSmpSma;
    if (isSdSmpSma) {
      return const [
        _WorkspaceTabSpec(_WorkspaceSection.grades, 'Nilai Mapel',
            Icons.menu_book_outlined),
        _WorkspaceTabSpec(_WorkspaceSection.notes, 'Catatan & Absensi',
            Icons.event_note_outlined),
        _WorkspaceTabSpec(_WorkspaceSection.narratives, 'Deskripsi Capaian',
            Icons.auto_awesome_outlined),
      ];
    }
    return const [
      _WorkspaceTabSpec(_WorkspaceSection.grades, 'Nilai Indikator',
          Icons.menu_book_outlined),
      _WorkspaceTabSpec(_WorkspaceSection.evidence, 'Foto Bukti',
          Icons.photo_camera_outlined),
      _WorkspaceTabSpec(_WorkspaceSection.health, 'Kesehatan Fisik',
          Icons.favorite_border),
      _WorkspaceTabSpec(_WorkspaceSection.notes, 'Catatan & Absensi',
          Icons.event_note_outlined),
      _WorkspaceTabSpec(
          _WorkspaceSection.narratives, 'Narasi', Icons.auto_awesome_outlined),
    ];
  }

  /// Petakan indeks tab global (0=grades, 1=evidence, 2=health, 3=notes, 4=narratives)
  /// ke indeks tab aktif (untuk SD/SMP/SMA tab evidence & health disembunyikan).
  int _resolveTabIndex(int? legacyIndex) {
    if (legacyIndex == null) return 0;
    _WorkspaceSection wanted;
    switch (legacyIndex) {
      case 1:
        wanted = _WorkspaceSection.evidence;
      case 2:
        wanted = _WorkspaceSection.health;
      case 3:
        wanted = _WorkspaceSection.notes;
      case 4:
        wanted = _WorkspaceSection.narratives;
      default:
        wanted = _WorkspaceSection.grades;
    }
    final found = _specs.indexWhere((s) => s.section == wanted);
    return found >= 0 ? found : 0;
  }

  void _ensureCurrentSectionLoaded({bool force = false}) {
    final sec = _specs[_tabs.index].section;
    if (sec == _WorkspaceSection.evidence) {
      _ctrl.ensureEvidences(force: force);
    } else if (sec == _WorkspaceSection.narratives) {
      _ctrl.ensureNarratives(force: force);
    }
  }

  @override
  void initState() {
    super.initState();
    _specs = _buildSpecs();
    final target = appSession.consumePendingWorkspaceTarget();
    final initialIndex = _resolveTabIndex(target.tab);
    _focusStudentId = target.studentId;
    _ctrl = WorkspaceController(widget.cls);
    _ctrl.onMessage = (message, {bool error = false}) {
      if (mounted) showSnack(context, message, error: error);
    };
    _tabs = TabController(
        length: _specs.length, vsync: this, initialIndex: initialIndex);
    _tabs.addListener(_onTab);
    appSession.addListener(_onSessionTarget);
    _ctrl.load().then((_) {
      if (!mounted) return;
      _ensureCurrentSectionLoaded();
    });
  }

  void _onSessionTarget() {
    if (!mounted) return;
    if (entityId(appSession.openClass) != entityId(widget.cls)) return;
    if (appSession.pendingWorkspaceTab == null &&
        appSession.pendingFocusStudentId == null) {
      return;
    }
    final target = appSession.consumePendingWorkspaceTarget();
    setState(() {
      if (target.studentId != null && target.studentId!.isNotEmpty) {
        _focusStudentId = target.studentId;
      }
    });
    if (target.tab != null) {
      final idx = _resolveTabIndex(target.tab);
      if (_tabs.index != idx) {
        _tabs.animateTo(idx);
      } else {
        _ensureCurrentSectionLoaded();
      }
    }
  }

  void _onTab() {
    if (_tabs.indexIsChanging) return;
    _ensureCurrentSectionLoaded();
  }

  @override
  void dispose() {
    appSession.removeListener(_onSessionTarget);
    _tabs.removeListener(_onTab);
    _tabs.dispose();
    _ctrl.dispose();
    super.dispose();
  }

  Widget _buildView(_WorkspaceSection section) {
    switch (section) {
      case _WorkspaceSection.grades:
        return GradesView(ctrl: _ctrl, focusStudentId: _focusStudentId);
      case _WorkspaceSection.evidence:
        return EvidenceView(ctrl: _ctrl, focusStudentId: _focusStudentId);
      case _WorkspaceSection.health:
        return HealthView(ctrl: _ctrl, focusStudentId: _focusStudentId);
      case _WorkspaceSection.notes:
        return AbsensiCatatanView(ctrl: _ctrl, focusStudentId: _focusStudentId);
      case _WorkspaceSection.narratives:
        return NarrativeView(ctrl: _ctrl, focusStudentId: _focusStudentId);
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: _ctrl,
      builder: (context, _) {
        return Column(children: [
          Container(
            color: Colors.white,
            padding: const EdgeInsets.fromLTRB(4, 4, 12, 0),
            child: Row(children: [
              IconButton(
                tooltip: 'Kembali ke daftar kelas',
                icon: const Icon(Icons.arrow_back),
                onPressed: appSession.closeWorkspace,
              ),
              Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(jStr(widget.cls['name']),
                          style: const TextStyle(
                              fontSize: 17, fontWeight: FontWeight.w800)),
                      Text(
                          '${_ctrl.yearLabel} · Semester ${_ctrl.semesterNo} · ${_ctrl.rows.length} siswa',
                          style: const TextStyle(
                              fontSize: 11.5, color: AppColors.slate500)),
                    ]),
              ),
              if (_ctrl.savingCount > 0)
                const SaveIndicator(state: SaveState.saving, showText: true)
              else if (_ctrl.errorCount > 0)
                Pill('${_ctrl.errorCount} gagal',
                    tone: toneRose, icon: Icons.error_outline)
              else
                IconButton(
                  tooltip: 'Muat ulang',
                  icon: const Icon(Icons.refresh),
                  onPressed: () async {
                    await _ctrl.load();
                    _ensureCurrentSectionLoaded(force: true);
                  },
                ),
            ]),
          ),
          Container(
            color: Colors.white,
            padding: const EdgeInsets.only(bottom: 10),
            child: AnimatedBuilder(
              animation: _tabs.animation!,
              builder: (context, _) {
                final cur = _tabs.animation!.value.round();
                return SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: Row(children: [
                    for (var i = 0; i < _specs.length; i++)
                      Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: Material(
                          color: cur == i ? null : AppColors.slate100,
                          borderRadius: BorderRadius.circular(22),
                          child: Ink(
                            decoration: BoxDecoration(
                              gradient: cur == i ? heroGradient : null,
                              borderRadius: BorderRadius.circular(22),
                            ),
                            child: InkWell(
                              borderRadius: BorderRadius.circular(22),
                              onTap: () => _tabs.animateTo(i),
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                    horizontal: 14, vertical: 12),
                                child: Row(children: [
                                  Icon(_specs[i].icon,
                                      size: 17,
                                      color: cur == i
                                          ? Colors.white
                                          : AppColors.slate600),
                                  const SizedBox(width: 6),
                                  Text(_specs[i].title,
                                      style: TextStyle(
                                          fontSize: 13,
                                          fontWeight: FontWeight.w800,
                                          color: cur == i
                                              ? Colors.white
                                              : AppColors.slate700)),
                                ]),
                              ),
                            ),
                          ),
                        ),
                      ),
                  ]),
                );
              },
            ),
          ),
          const Divider(height: 1, color: AppColors.slate200),
          if (_ctrl.readOnly)
            const Padding(
              padding: EdgeInsets.fromLTRB(12, 10, 12, 0),
              child: InfoBanner(
                  message:
                      'Mode baca saja (arsip). Tahun ajaran ini tidak aktif sehingga data tidak dapat diubah.'),
            ),
          Expanded(
            child: _ctrl.loading
                ? const SkeletonList(rows: 6)
                : _ctrl.error != null
                    ? ErrorState(message: _ctrl.error!, onRetry: _ctrl.load)
                    : _ctrl.rows.isEmpty
                        ? EmptyState(
                            title: 'Belum ada siswa aktif',
                            message:
                                'Belum ada siswa terdaftar pada kelas ini untuk semester terpilih.',
                            icon: Icons.groups_2_outlined,
                            actionLabel: 'Muat Ulang',
                            onAction: _ctrl.load,
                          )
                        : TabBarView(
                            controller: _tabs,
                            physics: const NeverScrollableScrollPhysics(),
                            children: [
                              for (final spec in _specs)
                                _buildView(spec.section),
                            ],
                          ),
          ),
        ]);
      },
    );
  }
}
