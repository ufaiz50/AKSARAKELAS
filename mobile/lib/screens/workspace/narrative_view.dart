import 'package:flutter/material.dart';

import '../../core/json_utils.dart';
import '../../core/workspace_controller.dart';
import '../../widgets/common.dart';

/// Tab 5: Narasi Perkembangan (Narasi Standar, AI Co-Pilot, edit manual).
class NarrativeView extends StatefulWidget {
  const NarrativeView({super.key, required this.ctrl, this.focusStudentId});

  final WorkspaceController ctrl;
  final String? focusStudentId;

  @override
  State<NarrativeView> createState() => _NarrativeViewState();
}

class _NarrativeViewState extends State<NarrativeView>
    with AutomaticKeepAliveClientMixin {
  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) widget.ctrl.ensureNarratives();
    });
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final c = widget.ctrl;
    return ListenableBuilder(
      listenable: c,
      builder: (context, _) {
        if (c.narrativesLoading && !c.narrativesLoaded) {
          return const SkeletonList(rows: 5);
        }
        if (c.narrativesError != null && !c.narrativesLoaded) {
          return ErrorState(
            message: c.narrativesError!,
            onRetry: () => c.ensureNarratives(force: true),
          );
        }
        return ListView(
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 40),
          children: [
            const Padding(
              padding: EdgeInsets.only(bottom: 8),
              child: Text(
                  'Tulis narasi langsung pada tiap elemen, buat otomatis dari capaian indikator, atau gunakan AI Co-Pilot.',
                  style: TextStyle(fontSize: 12, color: AppColors.slate500)),
            ),
            for (var i = 0; i < c.rows.length; i++)
              _NarrativeCard(
                  key: ValueKey('n-${c.rows[i].studentId}'),
                  index: i,
                  row: c.rows[i],
                  ctrl: c,
                  focused: c.rows[i].studentId == widget.focusStudentId),
          ],
        );
      },
    );
  }
}

class _NarrativeCardItem {
  const _NarrativeCardItem({
    required this.bookId,
    required this.title,
    required this.narrative,
    required this.defaultText,
  });

  final String bookId;
  final String title;
  final JsonMap? narrative;
  final String defaultText;
}

class _NarrativeCard extends StatefulWidget {
  const _NarrativeCard(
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
  State<_NarrativeCard> createState() => _NarrativeCardState();
}

class _NarrativeCardState extends State<_NarrativeCard> {
  bool _open = false;
  bool _showAi = false;
  final TextEditingController _anecdote = TextEditingController();

  @override
  void initState() {
    super.initState();
    _open = widget.focused;
    if (widget.focused) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _ensureVisible());
    }
  }

  @override
  void didUpdateWidget(covariant _NarrativeCard oldWidget) {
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
    _anecdote.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.ctrl;
    final row = widget.row;
    final readOnly = c.readOnly;
    final busy = c.busyKeys.contains('nar:${row.studentId}');
    final activeElements = c.narrativeElements;
    final studentNarratives = c.narrativesFor(row.studentId);
    final activeBookIds =
        activeElements.map((e) => jStr(e['book_id'], entityId(e))).toSet();
    final cards = <_NarrativeCardItem>[
      for (final el in activeElements)
        () {
          final bookId = jStr(el['book_id'], entityId(el));
          return _NarrativeCardItem(
            bookId: bookId,
            title: jStr(el['title'], 'Elemen'),
            narrative: c.narrativeEntryFor(row.studentId, bookId),
            defaultText: c.defaultNarrativeFor(row.studentId, bookId),
          );
        }(),
      for (final n in studentNarratives)
        if (!activeBookIds
            .contains(jStr(n['book_id'], entityId(jMap(n['book'])))))
          _NarrativeCardItem(
            bookId: jStr(n['book_id'], entityId(jMap(n['book']))),
            title: jStr(jMap(n['book'])['title'], 'Elemen'),
            narrative: n,
            defaultText: c.defaultNarrativeFor(
              row.studentId,
              jStr(n['book_id'], entityId(jMap(n['book']))),
            ),
          ),
    ];
    final filled = cards
        .where((item) =>
            item.narrative != null &&
            jStr(item.narrative!['final_text']).trim().isNotEmpty)
        .length;
    final syncVersion = c.narrativeSyncVersionFor(row.studentId);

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
              name: row.name,
              trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                if (busy)
                  const Padding(
                      padding: EdgeInsets.only(right: 8),
                      child: SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(strokeWidth: 2))),
                Pill(
                    cards.isNotEmpty
                        ? '$filled/${cards.length} narasi'
                        : '$filled narasi',
                    tone: filled > 0 ? toneEmerald : toneNeutral),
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
            padding: const EdgeInsets.all(12),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: readOnly || busy
                        ? null
                        : () => c.generateNarrative(row),
                    icon: const Icon(Icons.auto_fix_high, size: 18),
                    label: const Text('Narasi Standar'),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: FilledButton.icon(
                    style: FilledButton.styleFrom(
                        backgroundColor: AppColors.indigo),
                    onPressed: readOnly || busy
                        ? null
                        : () => setState(() => _showAi = !_showAi),
                    icon: const Icon(Icons.smart_toy_outlined, size: 18),
                    label: const Text('AI Co-Pilot'),
                  ),
                ),
              ]),
              if (_showAi) ...[
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: const Color(0xFFEEF2FF),
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(color: const Color(0xFFC7D2FE)),
                  ),
                  child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text('Catatan observasi anekdot guru (opsional)',
                            style: TextStyle(
                                fontWeight: FontWeight.w700, fontSize: 13)),
                        const SizedBox(height: 6),
                        TextField(
                          controller: _anecdote,
                          minLines: 3,
                          maxLines: 6,
                          decoration: const InputDecoration(
                              hintText:
                                  'Contoh: Ananda senang bermain air dan terbiasa berbagi mainan...'),
                        ),
                        const SizedBox(height: 8),
                        Align(
                          alignment: Alignment.centerRight,
                          child: FilledButton.icon(
                            style: FilledButton.styleFrom(
                                backgroundColor: AppColors.indigo),
                            onPressed: busy
                                ? null
                                : () => c.generateNarrative(row,
                                    useAi: true,
                                    notesText: _anecdote.text.trim()),
                            icon: const Icon(Icons.auto_awesome, size: 18),
                            label: const Text('Buat Narasi dengan AI'),
                          ),
                        ),
                      ]),
                ),
              ],
              const SizedBox(height: 12),
              if (cards.isEmpty)
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                      color: AppColors.slate50,
                      borderRadius: BorderRadius.circular(12)),
                  child: const Text(
                    'Belum ada elemen narasi aktif untuk kelas dan semester ini. Pastikan kelompok penilaian kelas sudah diatur.',
                    style: TextStyle(
                        color: AppColors.slate600, fontSize: 12.5, height: 1.4),
                  ),
                )
              else
                for (final card in cards)
                  _NarrativeEditor(
                    key: ValueKey('ne-${row.studentId}-${card.bookId}'),
                    bookId: card.bookId,
                    title: card.title,
                    narrative: card.narrative,
                    defaultText: card.defaultText,
                    syncVersion: syncVersion,
                    readOnly: readOnly,
                    busy: busy,
                    onSave: (text) => card.narrative != null
                        ? c.saveNarrative(row, card.narrative!, text)
                        : c.saveManualNarrative(row, card.bookId, text),
                    onReset: () async {
                      if (card.narrative == null) return false;
                      return c.saveNarrative(row, card.narrative!, '',
                          reset: true);
                    },
                  ),
            ]),
          ),
      ]),
    ),
    );
  }
}

class _NarrativeEditor extends StatefulWidget {
  const _NarrativeEditor(
      {super.key,
      required this.bookId,
      required this.title,
      required this.narrative,
      required this.defaultText,
      required this.syncVersion,
      required this.readOnly,
      required this.busy,
      required this.onSave,
      required this.onReset});

  final String bookId;
  final String title;
  final JsonMap? narrative;
  final String defaultText;
  final int syncVersion;
  final bool readOnly;
  final bool busy;
  final Future<bool> Function(String text) onSave;
  final Future<bool> Function() onReset;

  @override
  State<_NarrativeEditor> createState() => _NarrativeEditorState();
}

class _NarrativeEditorState extends State<_NarrativeEditor> {
  late final TextEditingController _text;
  bool _dirty = false;

  String _serverText(JsonMap? n) {
    if (n == null) return '';
    final finalText = jStr(n['final_text']);
    return finalText.isNotEmpty ? finalText : jStr(n['generated_text']);
  }

  @override
  void initState() {
    super.initState();
    _text = TextEditingController(text: _serverText(widget.narrative));
  }

  @override
  void didUpdateWidget(covariant _NarrativeEditor oldWidget) {
    super.didUpdateWidget(oldWidget);
    final oldServer = _serverText(oldWidget.narrative);
    final newServer = _serverText(widget.narrative);
    final oldId = entityId(oldWidget.narrative ?? const {});
    final newId = entityId(widget.narrative ?? const {});
    final oldEdited = jBool(oldWidget.narrative?['manually_edited']);
    final newEdited = jBool(widget.narrative?['manually_edited']);

    if (widget.syncVersion != oldWidget.syncVersion) {
      _dirty = false;
      _text.text = newServer;
    } else if (!_dirty &&
        (oldServer != newServer || oldId != newId || oldEdited != newEdited)) {
      _text.text = newServer;
    }
  }

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final n = widget.narrative;
    final edited = n != null && jBool(n['manually_edited']);
    final hasSavedText = n != null && jStr(n['final_text']).trim().isNotEmpty;
    final needs = n != null && jStr(n['status']) == 'needs_narrative';
    final unmapped = (n != null && n['unmapped_items'] is List)
        ? (n['unmapped_items'] as List).map((e) => e.toString()).toList()
        : <String>[];
    final generated = jStr(n?['generated_text']).trim();
    final autoPreviewText =
        generated.isNotEmpty ? generated : widget.defaultText.trim();

    return Padding(
      padding: const EdgeInsets.only(bottom: 14),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(
              child: Text(widget.title.toUpperCase(),
                  style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate700))),
          if (needs) const Pill('Perlu narasi', tone: toneAmber),
          if (edited)
            const Padding(
                padding: EdgeInsets.only(left: 6),
                child: Pill('Diedit guru', tone: toneAmber)),
          if (_dirty)
            const Padding(
                padding: EdgeInsets.only(left: 6),
                child: Pill('Belum disimpan', tone: toneIndigo)),
        ]),
        if (needs && unmapped.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text('Indikator belum terpetakan: ${unmapped.join(', ')}',
                style: const TextStyle(fontSize: 12, color: Color(0xFF92400E))),
          ),
        const SizedBox(height: 6),
        TextField(
          controller: _text,
          enabled: !widget.readOnly,
          onChanged: (val) {
            final server = _serverText(widget.narrative);
            final nextDirty = val != server;
            if (nextDirty != _dirty) {
              setState(() => _dirty = nextDirty);
            }
          },
          minLines: 5,
          maxLines: 14,
          keyboardType: TextInputType.multiline,
          style: const TextStyle(height: 1.45, fontSize: 14),
          decoration: const InputDecoration(
            hintText:
                'Tulis narasi perkembangan elemen ini secara langsung, atau tekan Narasi Standar...',
          ),
        ),
        const SizedBox(height: 8),
        Wrap(spacing: 8, runSpacing: 8, children: [
          FilledButton.tonalIcon(
            onPressed: widget.readOnly || widget.busy
                ? null
                : () async {
                    final ok = await widget.onSave(_text.text);
                    if (ok && mounted) {
                      setState(() {
                        _dirty = false;
                        _text.text = _serverText(widget.narrative);
                      });
                    }
                  },
            icon: const Icon(Icons.save_outlined, size: 18),
            label: const Text('Simpan Narasi'),
          ),
          if (n != null && (edited || hasSavedText))
            OutlinedButton.icon(
              onPressed: widget.readOnly || widget.busy
                  ? null
                  : () async {
                      final ok = await confirmDialog(
                        context,
                        title: 'Kembalikan ke default?',
                        message:
                            'Edit manual akan dihapus dan rapor memakai narasi otomatis dari indikator.',
                        confirmLabel: 'Kembalikan',
                      );
                      if (!ok || !mounted) return;
                      final resetOk = await widget.onReset();
                      if (resetOk && mounted) {
                        setState(() {
                          _dirty = false;
                          _text.text = _serverText(widget.narrative);
                        });
                      }
                    },
              icon: const Icon(Icons.restart_alt, size: 18),
              label: const Text('Kembalikan ke Default'),
            ),
        ]),
        Material(
          type: MaterialType.transparency,
          child: Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: const EdgeInsets.only(bottom: 8),
              title: const Text('Lihat teks otomatis awal',
                  style: TextStyle(fontSize: 12.5, color: AppColors.slate600)),
              children: [
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                      color: AppColors.slate50,
                      borderRadius: BorderRadius.circular(10)),
                  child: Text(
                    autoPreviewText.isNotEmpty
                        ? autoPreviewText
                        : 'Belum ada teks otomatis (nilai indikator belum diisi). Anda tetap dapat menulis narasi manual di atas.',
                    style: TextStyle(
                      fontSize: 12.5,
                      height: 1.4,
                      fontStyle: autoPreviewText.isEmpty
                          ? FontStyle.italic
                          : FontStyle.normal,
                      color: autoPreviewText.isEmpty
                          ? AppColors.slate500
                          : AppColors.slate700,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
        const Divider(height: 10, color: AppColors.slate200),
      ]),
    );
  }
}
