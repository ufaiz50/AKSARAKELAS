import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';
import '../widgets/resource_crud.dart';

const List<(int, String)> _kDays = [
  (1, 'Senin'),
  (2, 'Selasa'),
  (3, 'Rabu'),
  (4, 'Kamis'),
  (5, 'Jumat'),
  (6, 'Sabtu'),
];

String _formatClock(String raw) {
  final parts = raw.trim().split(':');
  if (parts.length >= 2) {
    return '${parts[0].padLeft(2, '0')}:${parts[1].padLeft(2, '0')}';
  }
  return raw;
}

/// Layar penuh Jadwal Pelajaran (dapat dibuka dari Menu Admin atau Layanan).
class SchedulesScreen extends StatelessWidget {
  const SchedulesScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: emeraldAppBar('Jadwal Pelajaran'),
      body: const SchedulesTab(),
    );
  }
}

/// Tab Jadwal Pelajaran Mingguan (Senin–Sabtu) untuk semua peran.
/// Untuk `orang_tua`, menampilkan ringkasan anak tertaut dari `/parent-links/me`.
class SchedulesTab extends StatefulWidget {
  const SchedulesTab({super.key});

  @override
  State<SchedulesTab> createState() => _SchedulesTabState();
}

class _SchedulesTabState extends State<SchedulesTab> {
  List<JsonMap> _schedules = [];
  List<JsonMap> _parentLinks = [];
  bool _loading = true;
  String? _error;
  int _selectedDay = DateTime.now().weekday.clamp(1, 6);
  String _selectedClassId = '';
  String _loadedKey = '';

  @override
  void initState() {
    super.initState();
    appSession.addListener(_onSessionChanged);
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  @override
  void dispose() {
    appSession.removeListener(_onSessionChanged);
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
      final query = <String, dynamic>{
        ...appSession.schoolQuery,
        if (appSession.selectedYearId != null &&
            appSession.selectedYearId!.isNotEmpty)
          'academic_year_id': appSession.selectedYearId,
        if (appSession.selectedSemesterId != null &&
            appSession.selectedSemesterId!.isNotEmpty)
          'semester_id': appSession.selectedSemesterId,
      };
      final futures = <Future<dynamic>>[
        apiClient.getSchedules(query: query),
        if (apiClient.isOrangTua)
          apiClient.getMyParentLinks().catchError((_) => <JsonMap>[]),
      ];
      final results = await Future.wait(futures);
      if (!mounted) return;
      final scheds = results[0] as List<JsonMap>;
      scheds.sort((a, b) {
        final dayCmp = jInt(a['day_of_week']).compareTo(jInt(b['day_of_week']));
        if (dayCmp != 0) return dayCmp;
        return jStr(a['start_time']).compareTo(jStr(b['start_time']));
      });
      setState(() {
        _schedules = scheds;
        _parentLinks =
            results.length > 1 ? (results[1] as List<JsonMap>) : const [];
        _loadedKey = key;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat jadwal pelajaran.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  List<JsonMap> get _filteredSchedules {
    return _schedules.where((item) {
      if (jInt(item['day_of_week']) != _selectedDay) return false;
      if (_selectedClassId.isNotEmpty &&
          jStr(item['class_id']) != _selectedClassId) {
        return false;
      }
      return true;
    }).toList();
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _schedules.isEmpty) {
      return const SkeletonList(rows: 5);
    }
    if (_error != null && _schedules.isEmpty) {
      return ErrorState(message: _error!, onRetry: _load);
    }

    final items = _filteredSchedules;
    final classes = appSession.classes;

    return RefreshIndicator(
      color: AppColors.emerald,
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 110),
        children: [
          if (apiClient.isOrangTua && _parentLinks.isNotEmpty) ...[
            const SectionTitle('Anak Tertaut'),
            const SizedBox(height: 8),
            for (final link in _parentLinks) ...[
              _ParentChildTile(link: link),
              const SizedBox(height: 8),
            ],
            const SizedBox(height: 8),
          ],

          // Day selector chips (>= 48dp touch height for Material 3 ergonomics)
          SizedBox(
            height: 48,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: _kDays.length,
              separatorBuilder: (_, __) => const SizedBox(width: 8),
              itemBuilder: (context, idx) {
                final (dayNum, label) = _kDays[idx];
                final active = _selectedDay == dayNum;
                final count = _schedules
                    .where((s) =>
                        jInt(s['day_of_week']) == dayNum &&
                        (_selectedClassId.isEmpty ||
                            jStr(s['class_id']) == _selectedClassId))
                    .length;
                return ChoiceChip(
                  selected: active,
                  showCheckmark: false,
                  label: Text(
                    count > 0 ? '$label ($count)' : label,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w700,
                      fontFeatures: const [FontFeature.tabularFigures()],
                      color: active ? Colors.white : AppColors.slate700,
                    ),
                  ),
                  selectedColor: AppColors.indigo,
                  backgroundColor: Colors.white,
                  side: BorderSide(
                    color: active ? AppColors.indigo : AppColors.slate200,
                  ),
                  onSelected: (_) => setState(() => _selectedDay = dayNum),
                );
              },
            ),
          ),

          if (classes.length > 1) ...[
            const SizedBox(height: 10),
            DropdownButtonFormField<String>(
              initialValue: _selectedClassId,
              decoration: InputDecoration(
                labelText: 'Filter Rombel / Kelas',
                filled: true,
                fillColor: Colors.white,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(14),
                  borderSide: const BorderSide(color: AppColors.slate200),
                ),
              ),
              items: [
                const DropdownMenuItem(value: '', child: Text('Semua Rombel')),
                for (final c in classes)
                  DropdownMenuItem(
                    value: entityId(c),
                    child: Text(jStr(c['name'], '-')),
                  ),
              ],
              onChanged: (v) => setState(() => _selectedClassId = v ?? ''),
            ),
          ],

          const SizedBox(height: 14),

          if (items.isEmpty)
            EmptyState(
              title: 'Tidak ada jadwal',
              message:
                  'Belum ada sesi pelajaran terjadwal untuk hari ${_kDays.firstWhere((d) => d.$1 == _selectedDay).$2}.',
              icon: Icons.calendar_today_outlined,
              actionLabel: 'Muat Ulang',
              onAction: _load,
            )
          else
            for (final item in items)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: _ScheduleCard(item: item),
              ),
        ],
      ),
    );
  }
}

class _ScheduleCard extends StatelessWidget {
  const _ScheduleCard({required this.item});

  final JsonMap item;

  @override
  Widget build(BuildContext context) {
    final ta = jMap(item['teaching_assignment']);
    final subj = jMap(ta['subject']);
    final cls = jMap(item['class']);
    final teacher = jMap(item['teacher']);

    final subjectTitle =
        jStr(subj['title'], jStr(subj['name'], 'Mata Pelajaran'));
    final className = jStr(cls['name']);
    final teacherName = jStr(
      teacher['nama_lengkap'],
      jStr(teacher['username'], '-'),
    );
    final room = jStr(item['room']);
    final start = _formatClock(jStr(item['start_time']));
    final end = _formatClock(jStr(item['end_time']));

    return SoftCard(
      padding: const EdgeInsets.all(14),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
            decoration: BoxDecoration(
              color: const Color(0xFFEEF2FF),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: const Color(0xFFC7D2FE)),
            ),
            child: Column(
              children: [
                Text(
                  start,
                  style: const TextStyle(
                    fontSize: 13.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.indigo,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
                const Text(
                  's.d.',
                  style: TextStyle(fontSize: 10, color: AppColors.slate500),
                ),
                Text(
                  end,
                  style: const TextStyle(
                    fontSize: 12.5,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate700,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        subjectTitle,
                        style: const TextStyle(
                          fontSize: 15,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900,
                        ),
                      ),
                    ),
                    if (className.isNotEmpty)
                      Pill(className, tone: toneNeutral),
                  ],
                ),
                const SizedBox(height: 6),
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
                          fontSize: 13,
                          fontWeight: FontWeight.w600,
                          color: AppColors.slate700,
                        ),
                      ),
                    ),
                  ],
                ),
                if (room.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Row(
                    children: [
                      const Icon(Icons.meeting_room_outlined,
                          size: 14, color: AppColors.slate400),
                      const SizedBox(width: 5),
                      Text(
                        room,
                        style: const TextStyle(
                          fontSize: 12,
                          color: AppColors.slate500,
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ParentChildTile extends StatelessWidget {
  const _ParentChildTile({required this.link});

  final JsonMap link;

  @override
  Widget build(BuildContext context) {
    final stu = jMap(link['student']);
    final cls = jMap(stu['class']);
    final rel = jStr(link['relationship']).toUpperCase();
    final isPrimary = jBool(link['is_primary']);
    final name = jStr(stu['nama'], 'Siswa');
    final className = jStr(cls['name']);
    final nis = jStr(stu['nis']);

    return SoftCard(
      padding: const EdgeInsets.all(12),
      child: Row(
        children: [
          Container(
            width: 42,
            height: 42,
            decoration: BoxDecoration(
              color: AppColors.terracottaSoft,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: AppColors.terracottaBorder),
            ),
            child: const Icon(Icons.school_rounded,
                color: AppColors.emeraldDark, size: 22),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  name,
                  style: const TextStyle(
                    fontSize: 14.5,
                    fontWeight: FontWeight.w800,
                    color: AppColors.slate900,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  [
                    if (className.isNotEmpty) className,
                    if (nis.isNotEmpty) 'NIS $nis',
                  ].join(' · '),
                  style: const TextStyle(
                    fontSize: 12,
                    color: AppColors.slate500,
                    fontFeatures: [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
          ),
          if (rel.isNotEmpty)
            Pill(isPrimary ? '$rel · Utama' : rel, tone: toneEmerald),
        ],
      ),
    );
  }
}
