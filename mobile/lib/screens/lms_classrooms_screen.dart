import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import 'lms_classroom_detail_screen.dart';

/// Daftar Kelas Virtual (LMS) untuk seluruh 7 peran + sesi token siswa.
class LmsClassroomsTab extends StatefulWidget {
  const LmsClassroomsTab({
    super.key,
    this.initialClassrooms,
    this.loadClassroomsFn,
    this.client,
  });

  final List<JsonMap>? initialClassrooms;
  final Future<List<JsonMap>> Function()? loadClassroomsFn;
  final ApiClient? client;

  @override
  State<LmsClassroomsTab> createState() => _LmsClassroomsTabState();
}

class _LmsClassroomsTabState extends State<LmsClassroomsTab> {
  List<JsonMap> _classrooms = [];
  bool _loading = true;
  String? _error;
  String _search = '';
  String _selectedClassId = '';
  String _loadedKey = '';

  ApiClient get _client => widget.client ?? apiClient;

  @override
  void initState() {
    super.initState();
    if (widget.initialClassrooms != null) {
      _classrooms = List<JsonMap>.of(widget.initialClassrooms!);
      _loading = false;
    } else {
      appSession.addListener(_onSessionChanged);
      WidgetsBinding.instance.addPostFrameCallback((_) => _load());
    }
  }

  @override
  void dispose() {
    if (widget.initialClassrooms == null) {
      appSession.removeListener(_onSessionChanged);
    }
    super.dispose();
  }

  void _onSessionChanged() {
    if (!mounted) return;
    if (appSession.termKey != _loadedKey && !_loading) {
      _load();
    }
  }

  Future<void> _load() async {
    final key = appSession.termKey;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final list = widget.loadClassroomsFn != null
          ? await widget.loadClassroomsFn!()
          : await _client.getLmsClassrooms(query: {
              ...appSession.schoolQuery,
            });
      if (!mounted) return;
      setState(() {
        _classrooms = list;
        _loadedKey = key;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) {
        setState(() => _error = 'Gagal memuat daftar Kelas Virtual.');
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  List<JsonMap> get _filtered {
    final q = _search.trim().toLowerCase();
    return _classrooms.where((c) {
      if (_selectedClassId.isNotEmpty &&
          jStr(c['class_id']) != _selectedClassId) {
        return false;
      }
      if (q.isEmpty) return true;
      return jStr(c['subject_title']).toLowerCase().contains(q) ||
          jStr(c['class_name']).toLowerCase().contains(q) ||
          jStr(c['teacher_name']).toLowerCase().contains(q);
    }).toList();
  }

  Map<String, String> get _classOptions {
    final out = <String, String>{};
    for (final c in _classrooms) {
      final cid = jStr(c['class_id']);
      final cname = jStr(c['class_name']);
      if (cid.isNotEmpty && cname.isNotEmpty) {
        out[cid] = cname;
      }
    }
    return out;
  }

  void _openClassroom(JsonMap item) {
    final taId = entityId(item);
    if (taId.isEmpty) return;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => LmsClassroomDetailScreen(
          taId: taId,
          subjectTitle: jStr(item['subject_title'], 'Mata Pelajaran'),
          className: jStr(item['class_name']),
          client: _client,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _classrooms.isEmpty) {
      return const SkeletonList(rows: 5);
    }
    if (_error != null && _classrooms.isEmpty) {
      return ErrorState(message: _error!, onRetry: _load);
    }

    final filtered = _filtered;
    final classOpts = _classOptions;

    return RefreshIndicator(
      color: AppColors.emerald,
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 110),
        children: [
          // Search & optional class filter
          TextField(
            decoration: InputDecoration(
              hintText: 'Cari mapel, rombel, atau guru...',
              prefixIcon:
                  const Icon(Icons.search_rounded, color: AppColors.slate400),
              filled: true,
              fillColor: Colors.white,
              contentPadding:
                  const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(14),
                borderSide: const BorderSide(color: AppColors.slate200),
              ),
              enabledBorder: OutlineInputBorder(
                borderRadius: BorderRadius.circular(14),
                borderSide: const BorderSide(color: AppColors.slate200),
              ),
            ),
            onChanged: (v) => setState(() => _search = v),
          ),

          if (classOpts.length > 1) ...[
            const SizedBox(height: 10),
            SizedBox(
              height: 48,
              child: ListView(
                scrollDirection: Axis.horizontal,
                children: [
                  ChoiceChip(
                    selected: _selectedClassId.isEmpty,
                    showCheckmark: false,
                    label: Text('Semua (${_classrooms.length})'),
                    onSelected: (_) => setState(() => _selectedClassId = ''),
                  ),
                  const SizedBox(width: 8),
                  for (final entry in classOpts.entries) ...[
                    ChoiceChip(
                      selected: _selectedClassId == entry.key,
                      showCheckmark: false,
                      label: Text(entry.value),
                      onSelected: (_) =>
                          setState(() => _selectedClassId = entry.key),
                    ),
                    const SizedBox(width: 8),
                  ],
                ],
              ),
            ),
          ],

          const SizedBox(height: 12),

          if (filtered.isEmpty)
            EmptyState(
              title: _classrooms.isEmpty
                  ? 'Belum ada Kelas Virtual aktif'
                  : 'Kelas tidak ditemukan',
              message: _classrooms.isEmpty
                  ? 'Kelas Virtual muncul otomatis setelah penugasan guru mapel ditetapkan.'
                  : 'Coba ubah kata kunci pencarian atau pilih rombel lain.',
              icon: Icons.menu_book_rounded,
              actionLabel: 'Muat Ulang',
              onAction: _load,
            )
          else
            for (final item in filtered)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: _ClassroomCard(
                  item: item,
                  onTap: () => _openClassroom(item),
                ),
              ),
        ],
      ),
    );
  }
}

class _ClassroomCard extends StatelessWidget {
  const _ClassroomCard({required this.item, required this.onTap});

  final JsonMap item;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final subjectTitle = jStr(item['subject_title'], 'Mata Pelajaran');
    final className = jStr(item['class_name'], 'Rombel');
    final teacherName = jStr(item['teacher_name'], 'Guru Pengampu');
    final moduleCount = jInt(item['module_count']);
    final materialCount = jInt(item['material_count']);
    final assignmentCount = jInt(item['assignment_count']);

    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(20),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(20),
        child: Container(
          padding: const EdgeInsets.all(15),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: AppColors.slate200),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Pill(className, tone: toneEmerald),
                  const Spacer(),
                  const Icon(
                    Icons.chevron_right_rounded,
                    color: AppColors.slate400,
                    size: 22,
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                subjectTitle,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900,
                ),
              ),
              const SizedBox(height: 4),
              Row(
                children: [
                  const Icon(Icons.person_outline_rounded,
                      size: 15, color: AppColors.slate500),
                  const SizedBox(width: 5),
                  Expanded(
                    child: Text(
                      teacherName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                        color: AppColors.slate600,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              const Divider(height: 1, color: AppColors.slate100),
              const SizedBox(height: 10),
              Row(
                children: [
                  _StatChip(
                    icon: Icons.folder_outlined,
                    label: '$moduleCount Modul',
                  ),
                  const SizedBox(width: 12),
                  _StatChip(
                    icon: Icons.description_outlined,
                    label: '$materialCount Materi',
                  ),
                  const SizedBox(width: 12),
                  _StatChip(
                    icon: Icons.assignment_outlined,
                    label: '$assignmentCount Tugas',
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _StatChip extends StatelessWidget {
  const _StatChip({required this.icon, required this.label});

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, size: 14, color: AppColors.slate500),
        const SizedBox(width: 4),
        Text(
          label,
          style: const TextStyle(
            fontSize: 12,
            fontWeight: FontWeight.w700,
            color: AppColors.slate700,
            fontFeatures: [FontFeature.tabularFigures()],
          ),
        ),
      ],
    );
  }
}
