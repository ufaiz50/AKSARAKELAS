import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import '../widgets/common.dart';
import '../widgets/resource_crud.dart';
import 'admin_menus_screen.dart';

/// Warna lencana menurut tipe struktur (Elemen, CP, TP, Indikator, dst).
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

const Color _kHighlight = Color(0xFFFEF08A);

/// Teks dengan sorotan pada kata kunci pencarian.
class _Highlight extends StatelessWidget {
  const _Highlight(this.text, this.query, {required this.style});

  final String text;
  final String query;
  final TextStyle style;

  @override
  Widget build(BuildContext context) {
    final q = query.trim().toLowerCase();
    if (q.isEmpty) return Text(text, style: style);
    final lower = text.toLowerCase();
    if (lower.length != text.length || !lower.contains(q)) {
      return Text(text, style: style);
    }
    final spans = <TextSpan>[];
    var start = 0;
    while (true) {
      final i = lower.indexOf(q, start);
      if (i < 0) {
        spans.add(TextSpan(text: text.substring(start)));
        break;
      }
      if (i > start) spans.add(TextSpan(text: text.substring(start, i)));
      spans.add(TextSpan(
          text: text.substring(i, i + q.length),
          style: const TextStyle(backgroundColor: _kHighlight)));
      start = i + q.length;
    }
    return Text.rich(TextSpan(style: style, children: spans));
  }
}

/// Garis siku penghubung antar simpul pohon.
class _ElbowPainter extends CustomPainter {
  const _ElbowPainter({required this.isLast, required this.tickY});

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
        const Offset(x, 0), Offset(x, isLast ? tickY : size.height), paint);
    canvas.drawLine(Offset(x, tickY), Offset(x + 11, tickY), paint);
  }

  @override
  bool shouldRepaint(covariant _ElbowPainter old) =>
      old.isLast != isLast || old.tickY != tickY;
}

/// Layar pohon kurikulum: Elemen → CP → TP → Indikator.
class SubjectsScreen extends StatefulWidget {
  const SubjectsScreen({
    super.key,
    this.client,
    this.session,
  });

  final ApiClient? client;
  final AppSession? session;

  @override
  State<SubjectsScreen> createState() => _SubjectsScreenState();
}

class _SubjectsScreenState extends State<SubjectsScreen> {
  final ResourceConfig _cfg = subjectsConfig();
  List<JsonMap> _roots = [];
  bool _loading = true;
  bool _reordering = false;
  String? _error;
  String _query = '';
  String _category = 'all';
  final Map<String, bool> _openState = {};

  ApiClient get _client => widget.client ?? apiClient;
  AppSession get _session => widget.session ?? appSession;

  @override
  void initState() {
    super.initState();
    _load();
  }

  // ----------------------------------------------------------------- data --

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      List<JsonMap> roots;
      if (widget.client != null) {
        final res = await _client.get(
          '/subjects',
          query: {
            'offset': 0,
            'limit': 1000,
            'roots_only': 'true',
            ..._session.schoolQuery,
          },
        );
        roots = jList(res);
      } else {
        await _cfg.prepare?.call();
        final flat = await _cfg.loader!();
        roots = flat.where((n) => jInt(n['_depth']) == 0).toList();
      }
      if (!mounted) return;
      setState(() {
        _roots = roots;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat kurikulum.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  String _title(JsonMap n) => jStr(n['title'], jStr(n['name'], '-'));
  List<JsonMap> _kids(JsonMap n) => jChildren(n['children']);

  bool _selfMatch(JsonMap n, String q) =>
      '${_title(n)} ${jStr(n['code'])}'.toLowerCase().contains(q);

  bool _subtreeMatch(JsonMap n, String q) =>
      _selfMatch(n, q) || _kids(n).any((k) => _subtreeMatch(k, q));

  bool _hasCategory(JsonMap n, String cat) =>
      jStr(n['category']) == cat || _kids(n).any((k) => _hasCategory(k, cat));

  int _count(JsonMap n) =>
      1 + _kids(n).fold<int>(0, (sum, k) => sum + _count(k));

  void _collectCategories(JsonMap n, List<String> out) {
    final c = jStr(n['category']);
    if (c.isNotEmpty && !out.contains(c)) out.add(c);
    for (final k in _kids(n)) {
      _collectCategories(k, out);
    }
  }

  List<JsonMap> _visibleKids(JsonMap n, String q) {
    final kids = _kids(n);
    if (q.isEmpty || _selfMatch(n, q)) return kids;
    return kids.where((k) => _subtreeMatch(k, q)).toList();
  }

  bool _isOpen(JsonMap n, String q) {
    final id = entityId(n);
    final explicit = _openState[id];
    if (explicit != null) return explicit;
    return q.isNotEmpty && _kids(n).any((k) => _subtreeMatch(k, q));
  }

  void _setAll(bool open) {
    void walk(JsonMap n) {
      final kids = _kids(n);
      if (kids.isNotEmpty) _openState[entityId(n)] = open;
      for (final k in kids) {
        walk(k);
      }
    }

    setState(() {
      for (final r in _roots) {
        walk(r);
      }
    });
  }

  // ---------------------------------------------------------------- forms --

  Future<void> _openForm({JsonMap? item, JsonMap? parent}) async {
    final editing = item != null;
    try {
      await _cfg.prepare?.call();
    } catch (_) {}
    if (!mounted) return;
    final initial = _cfg.initialValues!(item);
    if (parent != null) {
      initial['parent_id'] = entityId(parent);
      initial['category'] = jStr(parent['category'], 'foundation_element');
      initial['node_type'] = 'indicator';
    }
    final saved = await showFormSheet(
      context,
      title: editing
          ? 'Ubah ${subjectNodeTypeLabel(jStr(item['node_type']))}'
          : parent != null
              ? 'Tambah Turunan'
              : 'Tambah Elemen',
      builder: (sheetCtx) => ResourceForm(
        fields: _cfg.fields,
        values: initial,
        editing: editing,
        onSubmit: (values) async {
          final payload = _cfg.buildPayload!(values, item);
          if (item != null) {
            for (final k in _cfg.preserveKeys) {
              if (!payload.containsKey(k) && item[k] != null) {
                payload[k] = item[k];
              }
            }
          }
          if (_client.isSuperAdmin && _session.selectedSchoolId != null) {
            payload['school_id'] = _session.selectedSchoolId;
          }
          if (editing) {
            await _client.put('/subjects/${entityId(item)}',
                body: payload, query: _session.schoolQuery);
          } else {
            await _client.post('/subjects',
                body: payload, query: _session.schoolQuery);
          }
          if (sheetCtx.mounted) Navigator.of(sheetCtx).pop(true);
        },
      ),
    );
    if (!saved || !mounted) return;
    if (parent != null) _openState[entityId(parent)] = true;
    showSnack(context, editing ? 'Perubahan tersimpan.' : 'Data ditambahkan.');
    await _load();
  }

  Future<void> _reorder(
    List<JsonMap> siblings,
    int index,
    int delta,
    String? parentId,
  ) async {
    if (_reordering || _session.isReadOnly) return;
    final targetIndex = index + delta;
    if (index < 0 ||
        index >= siblings.length ||
        targetIndex < 0 ||
        targetIndex >= siblings.length) {
      return;
    }
    final orderedIds =
        siblings.map(entityId).where((id) => id.isNotEmpty).toList();
    if (orderedIds.length != siblings.length) return;
    final tmp = orderedIds[index];
    orderedIds[index] = orderedIds[targetIndex];
    orderedIds[targetIndex] = tmp;

    final rawParentId = jStr(siblings[index]['parent_id']);
    final effectiveParentId = rawParentId.isNotEmpty
        ? rawParentId
        : ((parentId == null || parentId.isEmpty) ? null : parentId);

    setState(() => _reordering = true);
    try {
      await _client.put(
        '/subjects/reorder',
        body: _client.stripSchoolId({
          'school_id': _session.selectedSchoolId,
          'parent_id': effectiveParentId,
          'ordered_ids': orderedIds,
        }),
        query: _session.schoolQuery,
      );
      if (!mounted) return;
      showSnack(context, 'Urutan diperbarui.');
      await _load();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal mengubah urutan elemen kurikulum.',
            error: true);
      }
    } finally {
      if (mounted) setState(() => _reordering = false);
    }
  }

  Future<void> _delete(JsonMap n) async {
    final extra = _count(n) - 1;
    final ok = await confirmDialog(
      context,
      title: 'Hapus ${subjectNodeTypeLabel(jStr(n['node_type'])).toLowerCase()}?',
      message: extra > 0
          ? '"${_title(n)}" memiliki $extra turunan. Menghapus dapat memengaruhi struktur kurikulum. Lanjutkan?'
          : '"${_title(n)}" akan dihapus. Tindakan ini tidak dapat dibatalkan.',
      confirmLabel: 'Hapus',
      danger: true,
    );
    if (!ok) return;
    try {
      await _client.delete('/subjects/${entityId(n)}',
          query: _session.schoolQuery);
      if (!mounted) return;
      showSnack(context, 'Data dihapus.');
      await _load();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) {
        showSnack(context, 'Gagal menghapus elemen kurikulum.', error: true);
      }
    }
  }

  // ------------------------------------------------------------------ UI ---

  Widget _categoryChips(List<String> cats) {
    Widget chip(String code, String label) {
      final selected = _category == code;
      return Padding(
        padding: const EdgeInsets.only(right: 8),
        child: ChoiceChip(
          label: Text(label,
              style: TextStyle(
                  fontSize: 12.5,
                  fontWeight: FontWeight.w800,
                  color: selected ? Colors.white : AppColors.slate700)),
          selected: selected,
          showCheckmark: false,
          selectedColor: AppColors.emerald,
          backgroundColor: Colors.white,
          side: BorderSide(
              color: selected ? AppColors.emerald : AppColors.slate200),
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

  Widget _card(
    JsonMap n,
    int depth,
    int shownKids,
    bool open,
    String q, {
    required List<JsonMap> siblings,
    required int siblingIndex,
    required String? parentId,
  }) {
    final type = jStr(n['node_type']);
    final tone = _nodeTone(type);
    final code = jStr(n['code']);
    final hasKids = _kids(n).isNotEmpty;
    final semester = jInt(n['semester']);
    final visible = n['report_visible'] == null || jBool(n['report_visible']);
    final isRoot = depth == 0;
    final canReorder = !_session.isReadOnly;
    final canMoveUp =
        canReorder && siblingIndex > 0 && siblingIndex < siblings.length;
    final canMoveDown =
        canReorder && siblingIndex >= 0 && siblingIndex < siblings.length - 1;

    return Container(
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(isRoot ? 18 : 14),
        border: Border.all(color: isRoot ? tone.border : AppColors.slate200),
        boxShadow: isRoot
            ? const [
                BoxShadow(
                    color: Color(0x0F0F172A),
                    blurRadius: 12,
                    offset: Offset(0, 4))
              ]
            : null,
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(isRoot ? 18 : 14),
        child: InkWell(
          onTap: hasKids
              ? () => setState(() => _openState[entityId(n)] = !open)
              : () => _openForm(item: n),
          child: IntrinsicHeight(
            child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Container(width: isRoot ? 5 : 4, color: tone.foreground),
              Expanded(
                child: Padding(
                  padding: EdgeInsets.fromLTRB(12, isRoot ? 12 : 9, 2, isRoot ? 12 : 9),
                  child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Wrap(spacing: 5, runSpacing: 4, children: [
                                  Pill(subjectNodeTypeLabel(type), tone: tone),
                                  if (code.isNotEmpty)
                                    Pill(code, tone: toneNeutral, icon: Icons.tag_rounded),
                                  if (depth > 0)
                                    Pill('Lv ${depth + 1}', tone: toneNeutral),
                                  if (isRoot)
                                    Pill(
                                        subjectCategoryLabel(
                                            jStr(n['category'])),
                                        tone: toneIndigo),
                                  if (semester != 0)
                                    Pill('Semester $semester',
                                        tone: toneSky,
                                        icon: Icons.layers_rounded),
                                  if (!visible)
                                    const Pill('Tersembunyi',
                                        tone: toneRose,
                                        icon: Icons.visibility_off_outlined),
                                  if (hasKids)
                                    Pill('${_kids(n).length} turunan',
                                        tone: toneEmerald),
                                ]),
                                const SizedBox(height: 7),
                                _Highlight(
                                  _title(n),
                                  q,
                                  style: TextStyle(
                                      fontSize: isRoot ? 15.5 : 13.5,
                                      height: 1.35,
                                      fontWeight: isRoot
                                          ? FontWeight.w800
                                          : FontWeight.w700,
                                      color: AppColors.slate900),
                                ),
                              ]),
                        ),
                        Column(mainAxisSize: MainAxisSize.min, children: [
                          Row(mainAxisSize: MainAxisSize.min, children: [
                            _iconBtn(Icons.add_circle_outline_rounded,
                                'Tambah turunan', AppColors.emeraldDark,
                                () => _openForm(parent: n)),
                            PopupMenuButton<String>(
                              padding: EdgeInsets.zero,
                              icon: const Icon(Icons.more_vert_rounded,
                                  size: 20, color: AppColors.slate500),
                              onSelected: (v) {
                                if (v == 'up') {
                                  _reorder(siblings, siblingIndex, -1, parentId);
                                }
                                if (v == 'down') {
                                  _reorder(siblings, siblingIndex, 1, parentId);
                                }
                                if (v == 'edit') _openForm(item: n);
                                if (v == 'delete') _delete(n);
                              },
                              itemBuilder: (_) => [
                                if (canMoveUp)
                                  PopupMenuItem(
                                      value: 'up',
                                      enabled: !_reordering,
                                      child: const ListTile(
                                          dense: true,
                                          leading:
                                              Icon(Icons.arrow_upward_rounded),
                                          title: Text('Naik'))),
                                if (canMoveDown)
                                  PopupMenuItem(
                                      value: 'down',
                                      enabled: !_reordering,
                                      child: const ListTile(
                                          dense: true,
                                          leading: Icon(
                                              Icons.arrow_downward_rounded),
                                          title: Text('Turun'))),
                                const PopupMenuItem(
                                    value: 'edit',
                                    child: ListTile(
                                        dense: true,
                                        leading: Icon(Icons.edit_outlined),
                                        title: Text('Ubah'))),
                                const PopupMenuItem(
                                    value: 'delete',
                                    child: ListTile(
                                        dense: true,
                                        leading: Icon(Icons.delete_outline,
                                            color: Color(0xFFBE123C)),
                                        title: Text('Hapus',
                                            style: TextStyle(
                                                color: Color(0xFFBE123C))))),
                              ],
                            ),
                          ]),
                          if (hasKids)
                            AnimatedRotation(
                              turns: open ? 0.5 : 0,
                              duration: const Duration(milliseconds: 180),
                              child: const Icon(Icons.expand_more_rounded,
                                  color: AppColors.slate500),
                            ),
                        ]),
                      ]),
                ),
              ),
            ]),
          ),
        ),
      ),
    );
  }

  Widget _iconBtn(IconData icon, String tip, Color color, VoidCallback onTap) {
    return IconButton(
      tooltip: tip,
      visualDensity: VisualDensity.compact,
      padding: EdgeInsets.zero,
      constraints: const BoxConstraints(minWidth: 36, minHeight: 36),
      icon: Icon(icon, size: 22, color: color),
      onPressed: onTap,
    );
  }

  Widget _node(
    JsonMap n,
    int depth,
    String q, {
    required List<JsonMap> siblings,
    required int siblingIndex,
    required String? parentId,
  }) {
    final allKids = _kids(n);
    final kids = _visibleKids(n, q);
    final open = _isOpen(n, q);
    final nodeId = entityId(n);
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _card(
        n,
        depth,
        kids.length,
        open,
        q,
        siblings: siblings,
        siblingIndex: siblingIndex,
        parentId: parentId,
      ),
      if (open && kids.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Column(children: [
            for (var i = 0; i < kids.length; i++)
              CustomPaint(
                painter: _ElbowPainter(isLast: i == kids.length - 1, tickY: 24),
                child: Padding(
                  padding: EdgeInsets.only(
                      left: 22, bottom: i == kids.length - 1 ? 0 : 8),
                  child: _node(
                    kids[i],
                    depth + 1,
                    q,
                    siblings: allKids,
                    siblingIndex: allKids.indexWhere(
                        (k) => entityId(k) == entityId(kids[i])),
                    parentId: nodeId,
                  ),
                ),
              ),
          ]),
        ),
    ]);
  }

  @override
  Widget build(BuildContext context) {
    final q = _query.trim().toLowerCase();
    final cats = <String>[];
    for (final r in _roots) {
      _collectCategories(r, cats);
    }
    final totalNodes = _roots.fold<int>(0, (sum, r) => sum + _count(r));
    final visibleRoots = _roots.where((r) {
      if (_category != 'all' && !_hasCategory(r, _category)) return false;
      if (q.isNotEmpty && !_subtreeMatch(r, q)) return false;
      return true;
    }).toList();

    Widget content;
    if (_loading && _roots.isEmpty) {
      content = const SkeletonList(rows: 5);
    } else if (_error != null && _roots.isEmpty) {
      content = ErrorState(message: _error!, onRetry: _load);
    } else if (visibleRoots.isEmpty) {
      content = EmptyState(
        title: _roots.isEmpty ? 'Belum ada elemen kurikulum' : 'Tidak ditemukan',
        message: _roots.isEmpty
            ? 'Mulai dengan menambahkan elemen pertama.'
            : 'Coba kata kunci atau kategori lain.',
        icon: Icons.account_tree_rounded,
        actionLabel: _roots.isEmpty ? 'Tambah Elemen' : null,
        onAction: _roots.isEmpty ? () => _openForm() : null,
      );
    } else {
      content = RefreshIndicator(
        onRefresh: _load,
        child: ListView.builder(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(14, 4, 14, 100),
          itemCount: visibleRoots.length,
          itemBuilder: (_, i) {
            final root = visibleRoots[i];
            final rootId = entityId(root);
            final rootIdx = _roots.indexWhere((r) => entityId(r) == rootId);
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: _node(
                root,
                0,
                q,
                siblings: _roots,
                siblingIndex: rootIdx,
                parentId: null,
              ),
            );
          },
        ),
      );
    }

    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: emeraldAppBar('Elemen & Capaian'),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: 'fab-subjects-tree',
        backgroundColor: AppColors.emerald,
        foregroundColor: Colors.white,
        onPressed: () => _openForm(),
        icon: const Icon(Icons.add_rounded),
        label: const Text('Tambah Elemen',
            style: TextStyle(fontWeight: FontWeight.w800)),
      ),
      body: Column(children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 8),
          child: TextField(
            onChanged: (v) => setState(() {
              _query = v;
              _openState.clear();
            }),
            decoration: InputDecoration(
              hintText: 'Cari elemen, capaian, indikator, atau kode...',
              isDense: true,
              prefixIcon: const Icon(Icons.search_rounded),
              suffixIcon: _query.isEmpty
                  ? null
                  : IconButton(
                      icon: const Icon(Icons.close_rounded),
                      onPressed: () => setState(() {
                        _query = '';
                        _openState.clear();
                      }),
                    ),
            ),
          ),
        ),
        if (cats.length > 1) _categoryChips(cats),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 6, 6, 2),
          child: Row(children: [
            Expanded(
              child: Text(
                  '${visibleRoots.length} elemen · $totalNodes simpul',
                  style: const TextStyle(
                      fontSize: 12, color: AppColors.slate500)),
            ),
            TextButton.icon(
              style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  foregroundColor: AppColors.emeraldDark),
              onPressed: () => _setAll(true),
              icon: const Icon(Icons.unfold_more_rounded, size: 18),
              label: const Text('Buka semua',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800)),
            ),
            TextButton.icon(
              style: TextButton.styleFrom(
                  visualDensity: VisualDensity.compact,
                  foregroundColor: AppColors.slate600),
              onPressed: () => _setAll(false),
              icon: const Icon(Icons.unfold_less_rounded, size: 18),
              label: const Text('Tutup',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w800)),
            ),
          ]),
        ),
        if ((_loading || _reordering) && _roots.isNotEmpty)
          const LinearProgressIndicator(minHeight: 2),
        Expanded(child: content),
      ]),
    );
  }
}
