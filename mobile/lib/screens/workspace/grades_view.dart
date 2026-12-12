import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/json_utils.dart';
import '../../core/workspace_controller.dart';
import '../../widgets/common.dart';

/// Tab 1: Nilai Indikator.
class GradesView extends StatefulWidget {
  const GradesView({super.key, required this.ctrl, this.focusStudentId});

  final WorkspaceController ctrl;
  final String? focusStudentId;

  @override
  State<GradesView> createState() => _GradesViewState();
}

class _GradesViewState extends State<GradesView>
    with AutomaticKeepAliveClientMixin {
  String? _groupId;
  String? _bookId;
  final Set<String> _expanded = {};
  final GlobalKey _focusKey = GlobalKey();
  bool _quick = false;
  int _subIndex = 0;
  String? _scrolledFocusId;

  @override
  bool get wantKeepAlive => true;

  WorkspaceController get c => widget.ctrl;

  JsonMap? get _group {
    for (final g in c.groups) {
      if (entityId(g) == _groupId) return g;
    }
    return c.groups.isEmpty ? null : c.groups.first;
  }

  @override
  void initState() {
    super.initState();
    if (c.groups.isNotEmpty) {
      _groupId = entityId(c.groups.first);
      _pickFirstSubject();
    }
    _applyFocusStudent(widget.focusStudentId);
  }

  @override
  void didUpdateWidget(covariant GradesView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.focusStudentId != oldWidget.focusStudentId) {
      _scrolledFocusId = null;
      _applyFocusStudent(widget.focusStudentId);
    }
  }

  void _applyFocusStudent(String? id) {
    if (id == null || id.isEmpty) return;
    _expanded.add(id);
    _quick = false;
    WidgetsBinding.instance.addPostFrameCallback((_) => _scrollToFocus());
  }

  void _scrollToFocus() {
    final target = widget.focusStudentId;
    if (!mounted || target == null || target.isEmpty) return;
    if (_scrolledFocusId == target) return;
    final ctx = _focusKey.currentContext;
    if (ctx != null) {
      _scrolledFocusId = target;
      Scrollable.ensureVisible(
        ctx,
        duration: const Duration(milliseconds: 300),
        alignment: 0.15,
      );
    }
  }

  void _pickFirstSubject() {
    final g = _group;
    if (g == null) return;
    final parents = c.parentSubjects(g);
    _bookId = parents.isEmpty ? null : jStr(parents.first['book_id']);
    _expanded.clear();
    _subIndex = 0;
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final group = _group;
    if (group == null) {
      return const EmptyState(
        title: 'Belum ada kelompok penilaian',
        message:
            'Atur kelompok penilaian untuk kelas ini melalui aplikasi web.',
        icon: Icons.menu_book_outlined,
      );
    }
    final parents = c.parentSubjects(group);
    if (_bookId == null || !parents.any((p) => jStr(p['book_id']) == _bookId)) {
      _bookId = parents.isEmpty ? null : jStr(parents.first['book_id']);
    }
    final view = _bookId == null ? null : c.subjectView(group, _bookId!);

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 12, 12, 40),
      children: [
        if (c.groups.length > 1)
          SizedBox(
            height: 40,
            child: ListView(scrollDirection: Axis.horizontal, children: [
              for (final g in c.groups)
                Padding(
                  padding: const EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    label: Text(jStr(g['name']).toUpperCase(),
                        style: const TextStyle(
                            fontWeight: FontWeight.w700, fontSize: 12)),
                    selected: entityId(g) == entityId(group),
                    selectedColor: const Color(0xFFE0E7FF),
                    onSelected: (_) => setState(() {
                      _groupId = entityId(g);
                      _pickFirstSubject();
                    }),
                  ),
                ),
            ]),
          ),
        if (c.groups.length > 1) const SizedBox(height: 8),
        SoftCard(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
          child: DropdownButtonHideUnderline(
            child: DropdownButton<String>(
              isExpanded: true,
              value: _bookId,
              hint: const Text('Pilih mata pelajaran / elemen'),
              items: parents
                  .map((p) => DropdownMenuItem<String>(
                        value: jStr(p['book_id']),
                        child: Text(jStr(jMap(p['book'])['title'], '-'),
                            overflow: TextOverflow.ellipsis),
                      ))
                  .toList(),
              onChanged: (v) => setState(() {
                _bookId = v;
                _expanded.clear();
                _subIndex = 0;
              }),
            ),
          ),
        ),
        const SizedBox(height: 10),
        if (!c.hasGrades && !c.readOnly)
          SoftCard(
            margin: const EdgeInsets.only(bottom: 10),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('Formulir penilaian belum dibuat',
                  style: TextStyle(fontWeight: FontWeight.w800)),
              const SizedBox(height: 4),
              const Text(
                  'Buat draf baris penilaian untuk seluruh siswa aktif di kelas ini.',
                  style: TextStyle(color: AppColors.slate600, fontSize: 12.5)),
              const SizedBox(height: 10),
              FilledButton.icon(
                onPressed: c.generating ? null : c.generateGrades,
                icon: c.generating
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(
                            strokeWidth: 2, color: Colors.white))
                    : const Icon(Icons.auto_awesome),
                label: Text(c.generating ? 'Memproses...' : 'Buat Penilaian'),
              ),
            ]),
          ),
        if (view == null)
          const Padding(
            padding: EdgeInsets.only(top: 30),
            child: EmptyState(
                title: 'Pilih mata pelajaran',
                message: 'Pilih elemen untuk mulai mengisi capaian siswa.',
                icon: Icons.touch_app_outlined),
          )
        else ...[
          if (view.hasLeaves) _modeToggle(),
          if (view.hasLeaves && _quick)
            ..._quickMode(view)
          else ...[
            if (view.isSelect) _Legend(options: view.options),
            for (var i = 0; i < c.rows.length; i++)
              _studentCard(i, c.rows[i], view),
          ],
        ],
      ],
    );
  }

  // ------------------------------------------------------------ mode cepat --

  Widget _modeToggle() {
    Widget seg(String label, bool active, VoidCallback onTap) => Expanded(
          child: InkWell(
            borderRadius: BorderRadius.circular(14),
            onTap: onTap,
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 160),
              padding: const EdgeInsets.symmetric(vertical: 11),
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: active ? AppColors.emerald : Colors.transparent,
                borderRadius: BorderRadius.circular(14),
              ),
              child: Text(label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w800,
                      color: active ? Colors.white : AppColors.slate600)),
            ),
          ),
        );
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: AppColors.slate200),
      ),
      child: Row(children: [
        seg('Per Siswa', !_quick, () => setState(() => _quick = false)),
        seg('⚡ Mode Cepat (Per Indikator)', _quick,
            () => setState(() => _quick = true)),
      ]),
    );
  }

  /// Opsi positif untuk "Set Semua": BSH/Baik, bila tidak ada opsi ke-3.
  String? _positiveOption(SubjectView view) {
    if (!view.isSelect) return null;
    final opts = view.options;
    for (final o in opts) {
      final u = o.trim().toUpperCase();
      if (u == 'BSH' || u == 'BAIK') return o;
    }
    if (opts.length >= 3) return opts[2];
    return opts.isEmpty ? null : opts.last;
  }

  void _setAll(SubjectView view, JsonMap leaf, String option) {
    final id = entityId(leaf);
    var n = 0;
    for (final row in c.rows) {
      if (c.scoreOf(row.studentId, id).isEmpty) {
        c.setScore(row, id, option);
        n++;
      }
    }
    HapticFeedback.mediumImpact();
    ScaffoldMessenger.maybeOf(context)?.hideCurrentSnackBar();
    showSnack(
        context,
        n == 0
            ? 'Semua siswa sudah memiliki nilai pada indikator ini.'
            : '$n siswa diisi $option.');
  }

  List<Widget> _quickMode(SubjectView view) {
    final leaves = view.leaves;
    if (_subIndex >= leaves.length) _subIndex = leaves.length - 1;
    if (_subIndex < 0) _subIndex = 0;
    final leaf = leaves[_subIndex];
    final id = entityId(leaf);
    final title = jStr(leaf['title'], jStr(leaf['name'], '-'));
    final positive = _positiveOption(view);
    var filled = 0;
    for (final r in c.rows) {
      if (c.scoreOf(r.studentId, id).isNotEmpty) filled++;
    }
    final canPrev = _subIndex > 0;
    final canNext = _subIndex < leaves.length - 1;

    void go(int i) => setState(() => _subIndex = i);

    return [
      if (view.isSelect) _Legend(options: view.options),
      SoftCard(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        margin: const EdgeInsets.only(bottom: 10),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
              child: InkWell(
                borderRadius: BorderRadius.circular(12),
                onTap: () => _pickIndicator(view),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 2),
                  child: Row(children: [
                    Pill('${_subIndex + 1}/${leaves.length}',
                        tone: toneEmerald, icon: Icons.checklist_rounded),
                    const SizedBox(width: 6),
                    const Text('Pilih indikator',
                        style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w700,
                            color: AppColors.slate500)),
                    const Icon(Icons.keyboard_arrow_down_rounded,
                        color: AppColors.slate500),
                  ]),
                ),
              ),
            ),
            if (positive != null && !c.readOnly)
              FilledButton.icon(
                style: FilledButton.styleFrom(
                    minimumSize: const Size(0, 38),
                    padding: const EdgeInsets.symmetric(horizontal: 12),
                    backgroundColor: AppColors.emerald),
                onPressed: () => _setAll(view, leaf, positive),
                icon: const Icon(Icons.auto_awesome, size: 16),
                label: Text('✨ Set Semua $positive',
                    style: const TextStyle(
                        fontSize: 12.5, fontWeight: FontWeight.w800)),
              ),
          ]),
          const SizedBox(height: 8),
          Text('${_subIndex + 1}/${leaves.length}: $title',
              style: const TextStyle(
                  fontSize: 15,
                  height: 1.35,
                  fontWeight: FontWeight.w800,
                  color: AppColors.slate900)),
          const SizedBox(height: 8),
          ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: LinearProgressIndicator(
              value: c.rows.isEmpty ? 0 : filled / c.rows.length,
              minHeight: 6,
              backgroundColor: AppColors.slate100,
              color: AppColors.emerald,
            ),
          ),
          const SizedBox(height: 4),
          Text('$filled/${c.rows.length} siswa sudah dinilai',
              style:
                  const TextStyle(fontSize: 11.5, color: AppColors.slate500)),
          const SizedBox(height: 8),
          Row(children: [
            Expanded(
              child: OutlinedButton.icon(
                onPressed: canPrev ? () => go(_subIndex - 1) : null,
                icon: const Icon(Icons.chevron_left_rounded),
                label: const Text('Sebelumnya'),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FilledButton.icon(
                style: FilledButton.styleFrom(
                    backgroundColor: AppColors.emeraldDark),
                onPressed: canNext ? () => go(_subIndex + 1) : null,
                iconAlignment: IconAlignment.end,
                icon: const Icon(Icons.chevron_right_rounded),
                label: const Text('Berikutnya'),
              ),
            ),
          ]),
        ]),
      ),
      for (var i = 0; i < c.rows.length; i++)
        _quickRow(i, c.rows[i], view, leaf),
    ];
  }

  Widget _quickRow(int i, StudentRow row, SubjectView view, JsonMap leaf) {
    final id = entityId(leaf);
    final value = c.scoreOf(row.studentId, id);
    return SoftCard(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        StudentTitle(
          index: i,
          name: row.name,
          trailing: SaveIndicator(
              state: c.stateOf(row.studentId, id),
              onRetry: () => c.retryScore(row, id)),
        ),
        const SizedBox(height: 8),
        _ScoreInput(
          key: ValueKey('q-${row.studentId}:$id-$value'),
          view: view,
          value: value,
          enabled: !c.readOnly,
          onChanged: (v) => c.setScore(row, id, v),
        ),
      ]),
    );
  }

  Future<void> _pickIndicator(SubjectView view) async {
    final leaves = view.leaves;
    final picked = await showModalBottomSheet<int>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints:
              BoxConstraints(maxHeight: MediaQuery.of(ctx).size.height * 0.7),
          child: ListView.builder(
            shrinkWrap: true,
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
            itemCount: leaves.length,
            itemBuilder: (_, i) {
              final t = jStr(leaves[i]['title'], jStr(leaves[i]['name'], '-'));
              final sel = i == _subIndex;
              return Container(
                margin: const EdgeInsets.only(bottom: 6),
                decoration: BoxDecoration(
                  color: sel ? AppColors.terracottaSoft : AppColors.slate50,
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(
                      color: sel
                          ? AppColors.terracottaBorder
                          : AppColors.slate200),
                ),
                child: ListTile(
                  dense: true,
                  leading: Text('${i + 1}',
                      style: const TextStyle(
                          fontWeight: FontWeight.w800,
                          color: AppColors.emeraldDark)),
                  title: Text(t, style: const TextStyle(fontSize: 13.5)),
                  trailing: sel
                      ? const Icon(Icons.check_circle_rounded,
                          color: AppColors.emerald)
                      : null,
                  onTap: () => Navigator.of(ctx).pop(i),
                ),
              );
            },
          ),
        ),
      ),
    );
    if (picked != null && mounted) setState(() => _subIndex = picked);
  }

  Widget _studentCard(int i, StudentRow row, SubjectView view) {
    final key = '${row.studentId}:${view.bookId}';
    final open = _expanded.contains(row.studentId);
    final isFocused = row.studentId == widget.focusStudentId;
    if (isFocused) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _scrollToFocus());
    }
    final hasLeaves = view.hasLeaves;

    int filled = 0;
    if (hasLeaves) {
      for (final leaf in view.leaves) {
        if (c.scoreOf(row.studentId, entityId(leaf)).isNotEmpty) filled++;
      }
    }

    return Container(
      key: isFocused ? _focusKey : null,
      margin: const EdgeInsets.only(bottom: 10),
      decoration: isFocused
          ? BoxDecoration(
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: AppColors.indigo, width: 1.8),
            )
          : null,
      child: SoftCard(
      margin: EdgeInsets.zero,
      padding: EdgeInsets.zero,
      child: Column(children: [
        InkWell(
          borderRadius: BorderRadius.circular(16),
          onTap: hasLeaves
              ? () => setState(() {
                    if (open) {
                      _expanded.remove(row.studentId);
                    } else {
                      _expanded.add(row.studentId);
                    }
                  })
              : null,
          child: Padding(
            padding: const EdgeInsets.all(12),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              StudentTitle(
                index: i,
                name: row.name,
                subtitle: row.nisn.isEmpty ? null : 'NISN: ${row.nisn}',
                trailing: hasLeaves
                    ? Row(mainAxisSize: MainAxisSize.min, children: [
                        Pill('$filled/${view.leaves.length}',
                            tone: filled == view.leaves.length
                                ? toneEmerald
                                : toneAmber),
                        Icon(open ? Icons.expand_less : Icons.expand_more,
                            color: AppColors.slate500),
                      ])
                    : SaveIndicator(
                        state: c.stateOf(row.studentId, view.bookId),
                        onRetry: () => c.retryScore(row, view.bookId),
                      ),
              ),
              if (!hasLeaves) ...[
                const SizedBox(height: 10),
                _ScoreInput(
                  key: ValueKey(
                      'p-$key-${c.scoreOf(row.studentId, view.bookId)}'),
                  view: view,
                  value: c.scoreOf(row.studentId, view.bookId),
                  enabled: !c.readOnly,
                  onChanged: (v) => c.setScore(row, view.bookId, v),
                ),
              ],
            ]),
          ),
        ),
        if (hasLeaves && open)
          Container(
            decoration: const BoxDecoration(
              color: AppColors.slate50,
              border: Border(top: BorderSide(color: AppColors.slate200)),
              borderRadius: BorderRadius.vertical(bottom: Radius.circular(16)),
            ),
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
            child: Column(children: [
              for (final leaf in view.leaves) _leafRow(row, view, leaf),
            ]),
          ),
      ]),
    ),
    );
  }

  Widget _leafRow(StudentRow row, SubjectView view, JsonMap leaf) {
    final id = entityId(leaf);
    final value = c.scoreOf(row.studentId, id);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(
            child: Text(jStr(leaf['title'], jStr(leaf['name'], '-')),
                style: const TextStyle(
                    fontSize: 13.5, height: 1.35, color: AppColors.slate900)),
          ),
          const SizedBox(width: 8),
          SaveIndicator(
              state: c.stateOf(row.studentId, id),
              onRetry: () => c.retryScore(row, id)),
        ]),
        const SizedBox(height: 6),
        _ScoreInput(
          key: ValueKey('l-${row.studentId}:$id-$value'),
          view: view,
          value: value,
          enabled: !c.readOnly,
          onChanged: (v) => c.setScore(row, id, v),
        ),
        const Divider(height: 14, color: AppColors.slate200),
      ]),
    );
  }
}

class _Legend extends StatelessWidget {
  const _Legend({required this.options});

  final List<String> options;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Wrap(
          spacing: 6,
          runSpacing: 6,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            const Text('Panduan:',
                style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: AppColors.slate600)),
            for (var i = 0; i < options.length; i++)
              Pill(options[i],
                  tone: toneForScore(options[i],
                      index: i, total: options.length)),
          ]),
    );
  }
}

/// Input nilai: chip 1-ketuk untuk skala BB/MB/BSH/BSB, atau angka.
class _ScoreInput extends StatefulWidget {
  const _ScoreInput(
      {super.key,
      required this.view,
      required this.value,
      required this.enabled,
      required this.onChanged});

  final SubjectView view;
  final String value;
  final bool enabled;
  final ValueChanged<String> onChanged;

  @override
  State<_ScoreInput> createState() => _ScoreInputState();
}

class _ScoreInputState extends State<_ScoreInput> {
  late final TextEditingController _text;
  late final FocusNode _focus;
  String _lastSent = '';

  @override
  void initState() {
    super.initState();
    _text = TextEditingController(text: widget.value);
    _lastSent = widget.value;
    _focus = FocusNode()..addListener(_onFocus);
  }

  void _onFocus() {
    if (!_focus.hasFocus) _commit();
  }

  void _commit() {
    final v = _text.text.trim();
    if (v.isEmpty || v == _lastSent) return;
    final n = num.tryParse(v.replaceAll(',', '.'));
    if (n == null) return;
    final min = widget.view.minScore;
    final max = widget.view.maxScore;
    var clamped = n;
    if (min != null && clamped < min) clamped = min;
    if (max != null && max > 0 && clamped > max) clamped = max;
    if (clamped > 100) clamped = 100;
    if (clamped < 0) clamped = 0;
    final out = clamped == clamped.roundToDouble()
        ? clamped.toInt().toString()
        : clamped.toString();
    _text.text = out;
    _lastSent = out;
    widget.onChanged(out);
  }

  @override
  void dispose() {
    _focus.removeListener(_onFocus);
    _focus.dispose();
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final view = widget.view;
    if (view.isSelect) {
      return Wrap(spacing: 8, runSpacing: 8, children: [
        for (var i = 0; i < view.options.length; i++)
          _chip(view.options[i], i, view.options.length),
      ]);
    }
    return SizedBox(
      width: 150,
      child: TextField(
        controller: _text,
        focusNode: _focus,
        enabled: widget.enabled,
        keyboardType: const TextInputType.numberWithOptions(decimal: true),
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => _commit(),
        decoration:
            const InputDecoration(isDense: true, labelText: 'Nilai (0-100)'),
        style: const TextStyle(fontWeight: FontWeight.w800),
      ),
    );
  }

  Widget _chip(String option, int index, int total) {
    final tone = toneForScore(option, index: index, total: total);
    final selected = widget.value == option;
    return Material(
      color: selected ? tone.foreground : tone.background,
      shape: StadiumBorder(
          side: BorderSide(
              color: selected ? tone.foreground : tone.border,
              width: selected ? 1.5 : 1)),
      child: InkWell(
        customBorder: const StadiumBorder(),
        onTap: widget.enabled
            ? () {
                HapticFeedback.selectionClick();
                widget.onChanged(option);
              }
            : null,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minWidth: 58, minHeight: 48),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            child: Row(
                mainAxisSize: MainAxisSize.min,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  if (selected)
                    const Padding(
                        padding: EdgeInsets.only(right: 4),
                        child:
                            Icon(Icons.check, size: 16, color: Colors.white)),
                  Flexible(
                    child: Text(
                      option,
                      style: TextStyle(
                          fontWeight: FontWeight.w800,
                          fontSize: 14,
                          color: selected ? Colors.white : tone.foreground),
                    ),
                  ),
                ]),
          ),
        ),
      ),
    );
  }
}
