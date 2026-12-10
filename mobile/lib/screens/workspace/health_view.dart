import 'package:flutter/material.dart';

import '../../core/json_utils.dart';
import '../../core/workspace_controller.dart';
import '../../widgets/common.dart';

const List<MapEntry<String, String>> _healthFields = [
  MapEntry('nutrition_status', 'Status Gizi'),
  MapEntry('hair_head', 'Kepala / Rambut'),
  MapEntry('vision_eyes', 'Mata / Penglihatan'),
  MapEntry('hearing_ears', 'Pendengaran / Telinga'),
  MapEntry('nose', 'Hidung'),
  MapEntry('mouth_teeth', 'Mulut / Gigi'),
  MapEntry('skin', 'Kulit'),
  MapEntry('nails', 'Kuku'),
  MapEntry('body_hygiene', 'Kebersihan Badan'),
  MapEntry('clothing_hygiene', 'Kebersihan Pakaian'),
];

const List<String> _ratingLabels = ['KURANG', 'CUKUP', 'BAIK'];

/// Tab 3: Kesehatan Fisik.
class HealthView extends StatefulWidget {
  const HealthView({super.key, required this.ctrl, this.focusStudentId});

  final WorkspaceController ctrl;
  final String? focusStudentId;

  @override
  State<HealthView> createState() => _HealthViewState();
}

class _HealthViewState extends State<HealthView>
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
        const Padding(
          padding: EdgeInsets.only(bottom: 8),
          child: Text(
              'Satu kali pemeriksaan per semester. Pilih KURANG, CUKUP, atau BAIK untuk tiap indikator.',
              style: TextStyle(fontSize: 12, color: AppColors.slate500)),
        ),
        for (var i = 0; i < c.rows.length; i++)
          _HealthCard(
            key: ValueKey('h-${c.rows[i].studentId}'),
            index: i,
            row: c.rows[i],
            ctrl: c,
            focused: c.rows[i].studentId == widget.focusStudentId,
          ),
      ],
    );
  }
}

class _HealthCard extends StatefulWidget {
  const _HealthCard(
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
  State<_HealthCard> createState() => _HealthCardState();
}

class _HealthCardState extends State<_HealthCard> {
  late Map<String, int> _ratings;
  late final TextEditingController _weight;
  late final TextEditingController _height;
  late final TextEditingController _head;
  bool _open = false;
  bool _dirty = false;
  SaveState _state = SaveState.idle;

  @override
  void initState() {
    super.initState();
    _open = widget.focused;
    final existing = widget.ctrl.health[widget.row.studentId];
    _ratings = {for (final e in _healthFields) e.key: jInt(existing?[e.key])};
    _weight = TextEditingController(
        text: formatNumber(jDouble(existing?['weight_kg'])));
    _height = TextEditingController(
        text: formatNumber(jDouble(existing?['height_cm'])));
    _head = TextEditingController(
        text: formatNumber(jDouble(existing?['head_circumference_cm'])));
    if (widget.focused) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _ensureVisible());
    }
  }

  @override
  void didUpdateWidget(covariant _HealthCard oldWidget) {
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
    _weight.dispose();
    _height.dispose();
    _head.dispose();
    super.dispose();
  }

  bool get _complete =>
      _ratings.values.every((v) => v > 0) &&
      _weight.text.trim().isNotEmpty &&
      _height.text.trim().isNotEmpty;

  Future<void> _save() async {
    final c = widget.ctrl;
    setState(() => _state = SaveState.saving);
    final ok = await c.saveHealth(
      widget.row,
      _ratings,
      jDouble(_weight.text),
      jDouble(_height.text),
      jDouble(_head.text),
    );
    if (!mounted) return;
    setState(() {
      _state = ok ? SaveState.saved : SaveState.error;
      if (ok) _dirty = false;
    });
  }

  ChipTone _tone(int value) =>
      value == 1 ? toneRose : (value == 2 ? toneAmber : toneEmerald);

  @override
  Widget build(BuildContext context) {
    final c = widget.ctrl;
    final readOnly = c.readOnly;
    final saving = c.busyKeys.contains('health:${widget.row.studentId}');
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
              subtitle:
                  'BB: ${_weight.text.isEmpty ? '-' : _weight.text} kg · TB: ${_height.text.isEmpty ? '-' : _height.text} cm',
              trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                Pill(_complete ? 'Lengkap' : 'Belum diisi',
                    tone: _complete ? toneEmerald : toneAmber),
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
            padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Align(
                alignment: Alignment.centerRight,
                child: TextButton.icon(
                  onPressed: readOnly
                      ? null
                      : () => setState(() {
                            for (final e in _healthFields) {
                              _ratings[e.key] = 3;
                            }
                            _dirty = true;
                          }),
                  icon: const Icon(Icons.done_all, size: 18),
                  label: const Text('Set Semua Baik'),
                ),
              ),
              for (var i = 0; i < _healthFields.length; i++)
                _ratingRow(i, _healthFields[i], readOnly),
              const SizedBox(height: 8),
              Row(children: [
                Expanded(
                    child: _numField(_weight, 'Berat Badan (KG)', readOnly)),
                const SizedBox(width: 8),
                Expanded(
                    child: _numField(_height, 'Tinggi Badan (cm)', readOnly)),
              ]),
              const SizedBox(height: 8),
              _numField(_head, 'Lingkar Kepala (cm)', readOnly),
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
                    label: const Text('Simpan Pemeriksaan'),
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

  Widget _numField(TextEditingController ctrl, String label, bool readOnly) {
    return TextField(
      controller: ctrl,
      enabled: !readOnly,
      keyboardType: const TextInputType.numberWithOptions(decimal: true),
      decoration: InputDecoration(isDense: true, labelText: label),
      onChanged: (_) => setState(() => _dirty = true),
    );
  }

  Widget _ratingRow(int i, MapEntry<String, String> field, bool readOnly) {
    final current = _ratings[field.key] ?? 0;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('${i + 1}. ${field.value}',
            style: const TextStyle(
                fontSize: 13,
                fontWeight: FontWeight.w600,
                color: AppColors.slate700)),
        const SizedBox(height: 5),
        Row(children: [
          for (var v = 1; v <= 3; v++)
            Expanded(
              child: Padding(
                padding: EdgeInsets.only(right: v < 3 ? 6 : 0),
                child: _segment(
                  label: _ratingLabels[v - 1],
                  selected: current == v,
                  tone: _tone(v),
                  onTap: readOnly
                      ? null
                      : () => setState(() {
                            _ratings[field.key] = v;
                            _dirty = true;
                          }),
                ),
              ),
            ),
        ]),
      ]),
    );
  }

  Widget _segment(
      {required String label,
      required bool selected,
      required ChipTone tone,
      VoidCallback? onTap}) {
    return Material(
      color: selected ? tone.background : Colors.white,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(10),
        side: BorderSide(
            color: selected ? tone.foreground : AppColors.slate200,
            width: selected ? 1.6 : 1),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onTap,
        child: SizedBox(
          height: 40,
          child: Center(
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              if (selected)
                Padding(
                    padding: const EdgeInsets.only(right: 3),
                    child: Icon(Icons.check, size: 15, color: tone.foreground)),
              Text(label,
                  style: TextStyle(
                      fontSize: 11.5,
                      fontWeight: FontWeight.w800,
                      color: selected ? tone.foreground : AppColors.slate400)),
            ]),
          ),
        ),
      ),
    );
  }
}
