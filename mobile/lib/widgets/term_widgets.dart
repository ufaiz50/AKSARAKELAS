import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import 'common.dart';

/// Opsi untuk pemilih bottom-sheet.
class Opt {
  const Opt(this.id, this.label, {this.badge});
  final String id;
  final String label;
  final String? badge;
}

/// Label semester, mis. `Semester 1 (Ganjil)`.
String semesterLabel(JsonMap x) {
  final n = jInt(x['order_no']);
  final kind = n == 1
      ? 'Ganjil'
      : n == 2
          ? 'Genap'
          : jStr(x['name']);
  return 'Semester $n ($kind)';
}

List<Opt> schoolOptions() => appSession.schools
    .map((x) => Opt(entityId(x), jStr(x['name'])))
    .toList();

List<Opt> yearOptions() => appSession.years
    .map((x) => Opt(entityId(x), jStr(x['year']),
        badge: jBool(x['is_active'])
            ? 'Tahun ajaran aktif'
            : 'Arsip (baca saja)'))
    .toList();

List<Opt> semesterOptions() => appSession.semestersForYear
    .map((x) => Opt(entityId(x), semesterLabel(x),
        badge: jBool(x['is_active']) ? 'Semester aktif' : null))
    .toList();

bool get canSwitchSchool =>
    apiClient.isSuperAdmin && appSession.schools.isNotEmpty;

void pickSchool(BuildContext context) {
  if (!canSwitchSchool) return;
  showOptionSheet(
    context: context,
    title: 'Pilih Sekolah',
    options: schoolOptions(),
    selectedId: appSession.selectedSchoolId,
    searchable: true,
    onSelected: (v) => appSession.selectSchool(v),
  );
}

void pickYear(BuildContext context) => showOptionSheet(
      context: context,
      title: 'Tahun Ajaran',
      options: yearOptions(),
      selectedId: appSession.selectedYearId,
      onSelected: appSession.selectYear,
    );

void pickSemester(BuildContext context) => showOptionSheet(
      context: context,
      title: 'Semester',
      options: semesterOptions(),
      selectedId: appSession.selectedSemesterId,
      onSelected: appSession.selectSemester,
    );

/// Bottom-sheet pemilih satu opsi (dengan pencarian opsional).
Future<void> showOptionSheet({
  required BuildContext context,
  required String title,
  required List<Opt> options,
  required String? selectedId,
  required ValueChanged<String> onSelected,
  bool searchable = false,
}) {
  return showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    backgroundColor: Colors.white,
    isScrollControlled: true,
    shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
    builder: (ctx) => _OptionSheet(
      title: title,
      options: options,
      selectedId: selectedId,
      searchable: searchable,
      onSelected: (v) {
        Navigator.of(ctx).pop();
        onSelected(v);
      },
    ),
  );
}

class _OptionSheet extends StatefulWidget {
  const _OptionSheet({
    required this.title,
    required this.options,
    required this.selectedId,
    required this.onSelected,
    required this.searchable,
  });

  final String title;
  final List<Opt> options;
  final String? selectedId;
  final ValueChanged<String> onSelected;
  final bool searchable;

  @override
  State<_OptionSheet> createState() => _OptionSheetState();
}

class _OptionSheetState extends State<_OptionSheet> {
  String _q = '';

  @override
  Widget build(BuildContext context) {
    final q = _q.trim().toLowerCase();
    final shown = q.isEmpty
        ? widget.options
        : widget.options
            .where((o) => o.label.toLowerCase().contains(q))
            .toList();
    final inset = MediaQuery.of(context).viewInsets.bottom;
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(bottom: inset),
        child: ConstrainedBox(
          constraints: BoxConstraints(
              maxHeight: MediaQuery.of(context).size.height * 0.7),
          child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
                  child: Text(widget.title,
                      style: const TextStyle(
                          fontSize: 17,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900)),
                ),
                if (widget.searchable)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                    child: TextField(
                      onChanged: (v) => setState(() => _q = v),
                      decoration: const InputDecoration(
                          hintText: 'Cari...',
                          isDense: true,
                          prefixIcon: Icon(Icons.search_rounded)),
                    ),
                  ),
                if (shown.isEmpty)
                  const Padding(
                    padding: EdgeInsets.fromLTRB(20, 8, 20, 24),
                    child: Text('Belum ada data tersedia.',
                        style: TextStyle(color: AppColors.slate500)),
                  )
                else
                  Flexible(
                    child: ListView(
                      shrinkWrap: true,
                      padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
                      children: [
                        for (final o in shown)
                          Container(
                            margin: const EdgeInsets.only(bottom: 6),
                            decoration: BoxDecoration(
                              color: o.id == widget.selectedId
                                  ? AppColors.terracottaSoft
                                  : AppColors.slate50,
                              borderRadius: BorderRadius.circular(14),
                              border: Border.all(
                                  color: o.id == widget.selectedId
                                      ? AppColors.terracottaBorder
                                      : AppColors.slate200),
                            ),
                            child: ListTile(
                              minVerticalPadding: 12,
                              shape: RoundedRectangleBorder(
                                  borderRadius: BorderRadius.circular(14)),
                              title: Text(o.label,
                                  style: const TextStyle(
                                      fontWeight: FontWeight.w700,
                                      fontSize: 15)),
                              subtitle: o.badge == null
                                  ? null
                                  : Text(o.badge!,
                                      style: const TextStyle(
                                          fontSize: 12,
                                          color: AppColors.emeraldDark)),
                              trailing: o.id == widget.selectedId
                                  ? const Icon(Icons.check_circle_rounded,
                                      color: AppColors.emerald)
                                  : const Icon(Icons.radio_button_unchecked,
                                      color: AppColors.slate400),
                              onTap: () => widget.onSelected(o.id),
                            ),
                          ),
                      ],
                    ),
                  ),
              ]),
        ),
      ),
    );
  }
}
