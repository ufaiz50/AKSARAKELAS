import 'package:flutter/material.dart';

import '../../core/json_utils.dart';
import '../../core/workspace_controller.dart';
import '../../widgets/common.dart';

/// Tab 4: Absensi & Catatan Wali Kelas.
class AbsensiCatatanView extends StatefulWidget {
  const AbsensiCatatanView({super.key, required this.ctrl, this.focusStudentId});

  final WorkspaceController ctrl;
  final String? focusStudentId;

  @override
  State<AbsensiCatatanView> createState() => _AbsensiCatatanViewState();
}

class _AbsensiCatatanViewState extends State<AbsensiCatatanView>
    with AutomaticKeepAliveClientMixin {
  @override
  bool get wantKeepAlive => true;

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final c = widget.ctrl;
    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 12, 12, 40),
      children: [
        for (var i = 0; i < c.rows.length; i++)
          _AbsensiCard(
              key: ValueKey('a-${c.rows[i].studentId}'),
              index: i,
              row: c.rows[i],
              ctrl: c,
              focused: c.rows[i].studentId == widget.focusStudentId),
      ],
    );
  }
}

class _AbsensiCard extends StatefulWidget {
  const _AbsensiCard(
      {super.key,
      required this.index,
      required this.row,
      required this.ctrl,
      this.focused = false});

  final int index;
  final StudentRow row;
  final WorkspaceController ctrl;
  final bool focused;

  @override
  State<_AbsensiCard> createState() => _AbsensiCardState();
}

class _AbsensiCardState extends State<_AbsensiCard> {
  late int _sick;
  late int _permission;
  late int _absent;
  late final TextEditingController _comment;
  bool _open = false;
  bool _dirty = false;
  SaveState _state = SaveState.idle;

  @override
  void initState() {
    super.initState();
    _open = widget.focused;
    final att = widget.ctrl.attendance[widget.row.studentId];
    _sick = jInt(att?['sick_days']);
    _permission = jInt(att?['permission_days']);
    _absent = jInt(att?['absent_days']);
    _comment = TextEditingController(
        text:
            jStr(widget.ctrl.notes[widget.row.studentId]?['homeroom_comment']));
    if (widget.focused) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _ensureVisible());
    }
  }

  @override
  void didUpdateWidget(covariant _AbsensiCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.focused && !oldWidget.focused) {
      setState(() => _open = true);
      WidgetsBinding.instance.addPostFrameCallback((_) => _ensureVisible());
    }
  }

  void _ensureVisible() {
    if (!mounted) return;
    Scrollable.ensureVisible(
      context,
      duration: const Duration(milliseconds: 300),
      alignment: 0.12,
    );
  }

  @override
  void dispose() {
    _comment.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    setState(() => _state = SaveState.saving);
    final ok = await widget.ctrl.saveAttendanceAndNote(
      widget.row,
      sick: _sick,
      permission: _permission,
      absent: _absent,
      comment: _comment.text.trim(),
    );
    if (!mounted) return;
    setState(() {
      _state = ok ? SaveState.saved : SaveState.error;
      if (ok) _dirty = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.ctrl;
    final readOnly = c.readOnly;
    final saving = c.busyKeys.contains('att:${widget.row.studentId}');
    final noteFilled = _comment.text.trim().isNotEmpty;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      decoration: widget.focused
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
          onTap: () => setState(() => _open = !_open),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: StudentTitle(
              index: widget.index,
              name: widget.row.name,
              subtitle: 'Sakit $_sick · Izin $_permission · Alpa $_absent',
              trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                Pill(noteFilled ? 'Catatan terisi' : 'Catatan kosong',
                    tone: noteFilled ? toneEmerald : toneNeutral),
                Icon(_open ? Icons.expand_less : Icons.expand_more,
                    color: AppColors.slate500),
              ]),
            ),
          ),
        ),
        if (_open)
          Container(
            decoration: const BoxDecoration(
                border: Border(top: BorderSide(color: AppColors.slate200))),
            padding: const EdgeInsets.fromLTRB(12, 12, 12, 12),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(
                    child: _counter(
                        'Sakit', _sick, toneSky, readOnly, (v) => _sick = v)),
                const SizedBox(width: 8),
                Expanded(
                    child: _counter('Izin', _permission, toneAmber, readOnly,
                        (v) => _permission = v)),
                const SizedBox(width: 8),
                Expanded(
                    child: _counter('Alpa', _absent, toneRose, readOnly,
                        (v) => _absent = v)),
              ]),
              const SizedBox(height: 14),
              const Text('Catatan Wali Kelas',
                  style:
                      TextStyle(fontWeight: FontWeight.w700, fontSize: 13.5)),
              const SizedBox(height: 6),
              TextField(
                controller: _comment,
                enabled: !readOnly,
                minLines: 4,
                maxLines: 8,
                keyboardType: TextInputType.multiline,
                onChanged: (_) => setState(() => _dirty = true),
                decoration: const InputDecoration(
                    hintText: 'Tulis catatan wali kelas...'),
              ),
              const SizedBox(height: 12),
              Row(children: [
                Expanded(
                  child: FilledButton.icon(
                    onPressed: readOnly || saving ? null : _save,
                    icon: saving
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(
                                strokeWidth: 2, color: Colors.white))
                        : const Icon(Icons.save_outlined),
                    label: const Text('Simpan'),
                  ),
                ),
                const SizedBox(width: 10),
                if (_state == SaveState.saved && !_dirty)
                  const SaveIndicator(state: SaveState.saved, showText: true)
                else if (_state == SaveState.error)
                  SaveIndicator(state: SaveState.error, onRetry: _save),
              ]),
            ]),
          ),
      ]),
    ),
    );
  }

  Widget _counter(String label, int value, ChipTone tone, bool readOnly,
      void Function(int) assign) {
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 4),
      decoration: BoxDecoration(
          color: tone.background,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: tone.border)),
      child: Column(children: [
        Text(label.toUpperCase(),
            style: TextStyle(
                fontSize: 11,
                fontWeight: FontWeight.w800,
                color: tone.foreground)),
        Row(mainAxisAlignment: MainAxisAlignment.center, children: [
          IconButton(
            visualDensity: VisualDensity.compact,
            constraints: const BoxConstraints(minWidth: 36, minHeight: 36),
            padding: EdgeInsets.zero,
            icon: Icon(Icons.remove_circle_outline, color: tone.foreground),
            onPressed: readOnly || value <= 0
                ? null
                : () => setState(() {
                      assign(value - 1);
                      _dirty = true;
                    }),
          ),
          Text('$value',
              style: TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w800,
                  color: tone.foreground)),
          IconButton(
            visualDensity: VisualDensity.compact,
            constraints: const BoxConstraints(minWidth: 36, minHeight: 36),
            padding: EdgeInsets.zero,
            icon: Icon(Icons.add_circle_outline, color: tone.foreground),
            onPressed: readOnly
                ? null
                : () => setState(() {
                      assign(value + 1);
                      _dirty = true;
                    }),
          ),
        ]),
      ]),
    );
  }
}
