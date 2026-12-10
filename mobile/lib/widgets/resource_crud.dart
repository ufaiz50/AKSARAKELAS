import 'dart:async';

import 'package:flutter/material.dart';

import '../core/api_client.dart';
import '../core/app_session.dart';
import '../core/json_utils.dart';
import 'common.dart';
import 'term_widgets.dart';

enum FieldType { text, multiline, number, date, select, toggle, password }

typedef Payload = Map<String, dynamic>;

/// Definisi satu kolom isian pada form CRUD.
class FieldSpec {
  const FieldSpec(
    this.key,
    this.label, {
    this.type = FieldType.text,
    this.required = false,
    this.options,
    this.hint,
    this.createOnly = false,
    this.editOnly = false,
    this.initial,
  });

  final String key;
  final String label;
  final FieldType type;
  final bool required;
  final List<Opt> Function()? options;
  final String? hint;
  final bool createOnly;
  final bool editOnly;
  final dynamic initial;
}

/// Aksi tambahan pada setiap baris (mis. "Masuk Sebagai").
class RowAction {
  const RowAction(this.label, this.icon, this.run, {this.visible});

  final String label;
  final IconData icon;
  final Future<void> Function(BuildContext context, JsonMap item) run;
  final bool Function(JsonMap item)? visible;
}

/// Konfigurasi generik layar CRUD yang terhubung ke endpoint backend.
class ResourceConfig {
  ResourceConfig({
    required this.title,
    required this.icon,
    required this.path,
    required this.fields,
    required this.titleOf,
    this.subtitleOf,
    this.badgeOf,
    this.listQuery = const {},
    this.loader,
    this.prepare,
    this.createPath,
    this.canCreate = true,
    this.canEdit = true,
    this.canDelete = true,
    this.initialValues,
    this.buildPayload,
    this.rowActions = const [],
    this.onChanged,
    this.emptyMessage = 'Belum ada data.',
    this.preserveKeys = const [],
    this.searchText,
    this.indentOf,
    this.deleteMessage,
    this.scoped = true,
    this.pageSize = 20,
    this.serverKeyword = false,
  });

  final String title;
  final IconData icon;
  final String path;
  final List<FieldSpec> fields;
  final String Function(JsonMap) titleOf;
  final String? Function(JsonMap)? subtitleOf;
  final String? Function(JsonMap)? badgeOf;
  final Map<String, dynamic> listQuery;
  final Future<List<JsonMap>> Function()? loader;
  final Future<void> Function()? prepare;
  final String? createPath;
  final bool canCreate;
  final bool canEdit;
  final bool canDelete;
  final Payload Function(JsonMap? item)? initialValues;
  final Payload Function(Payload values, JsonMap? item)? buildPayload;
  final List<RowAction> rowActions;
  final Future<void> Function()? onChanged;
  final String emptyMessage;
  final List<String> preserveKeys;
  final String Function(JsonMap)? searchText;
  final int Function(JsonMap)? indentOf;
  final String? Function(JsonMap)? deleteMessage;

  /// Kirim `school_id` (super_admin) pada query/payload. Matikan untuk `/schools`.
  final bool scoped;

  /// Jumlah baris per halaman saat memuat bertahap (infinite scroll).
  /// Hanya berlaku bila `loader == null` (daftar langsung dari `path`).
  final int pageSize;

  /// `true` bila endpoint mendukung query `keyword` di server (mis. `/students`).
  /// Bila `false`, pencarian memuat semua halaman lalu menyaring di klien.
  final bool serverKeyword;

  bool get readOnly => !canCreate && !canEdit && !canDelete;
}

String _dateOnly(dynamic raw) {
  final s = jStr(raw);
  if (s.length >= 10 && RegExp(r'^\d{4}-\d{2}-\d{2}').hasMatch(s)) {
    return s.substring(0, 10);
  }
  return '';
}

/// Nilai awal form dari item (atau default saat tambah).
Payload defaultInitialValues(List<FieldSpec> fields, JsonMap? item) {
  final out = <String, dynamic>{};
  for (final f in fields) {
    final raw = item?[f.key];
    switch (f.type) {
      case FieldType.toggle:
        out[f.key] = item == null ? (f.initial == true) : jBool(raw);
      case FieldType.date:
        out[f.key] = item == null ? jStr(f.initial) : _dateOnly(raw);
      case FieldType.password:
        out[f.key] = '';
      default:
        out[f.key] = item == null ? jStr(f.initial) : jStr(raw);
    }
  }
  return out;
}

/// Payload standar: kosong pada select/tanggal/angka dihilangkan.
Payload defaultPayload(List<FieldSpec> fields, Payload values, bool editing) {
  final out = <String, dynamic>{};
  for (final f in fields) {
    if (f.createOnly && editing) continue;
    if (f.editOnly && !editing) continue;
    final v = values[f.key];
    switch (f.type) {
      case FieldType.toggle:
        out[f.key] = v == true;
      case FieldType.number:
        final s = jStr(v).trim();
        if (s.isEmpty) break;
        final n = int.tryParse(s) ?? double.tryParse(s.replaceAll(',', '.'));
        if (n != null) out[f.key] = n;
      case FieldType.date:
      case FieldType.select:
        final s = jStr(v).trim();
        if (s.isNotEmpty) out[f.key] = s;
      case FieldType.password:
        final s = jStr(v);
        if (s.isNotEmpty) out[f.key] = s;
      default:
        out[f.key] = jStr(v).trim();
    }
  }
  return out;
}

Map<String, dynamic> _writeQuery(ResourceConfig c) =>
    c.scoped ? appSession.schoolQuery : const {};

Map<String, dynamic> _withSchool(ResourceConfig c, Payload payload) {
  if (c.scoped &&
      apiClient.isSuperAdmin &&
      appSession.selectedSchoolId != null) {
    payload['school_id'] = appSession.selectedSchoolId;
  }
  return payload;
}

// --------------------------------------------------------------- form ------

/// Form generik (dipakai di bottom-sheet maupun layar penuh).
class ResourceForm extends StatefulWidget {
  const ResourceForm({
    super.key,
    required this.fields,
    required this.values,
    required this.editing,
    required this.onSubmit,
    this.submitLabel = 'Simpan',
    this.onValuesChanged,
    this.beforeSubmit,
  });

  final List<FieldSpec> fields;
  final Payload values;
  final bool editing;
  final Future<void> Function(Payload values) onSubmit;
  final String submitLabel;
  final ValueChanged<Payload>? onValuesChanged;
  final Widget? beforeSubmit;

  @override
  State<ResourceForm> createState() => _ResourceFormState();
}

class _ResourceFormState extends State<ResourceForm> {
  final _formKey = GlobalKey<FormState>();
  final Map<String, TextEditingController> _ctrl = {};
  late Payload _values;
  bool _busy = false;
  String? _error;

  List<FieldSpec> get _visible => widget.fields
      .where((f) =>
          !(f.createOnly && widget.editing) && !(f.editOnly && !widget.editing))
      .toList();

  @override
  void initState() {
    super.initState();
    _values = Map<String, dynamic>.from(widget.values);
    for (final f in widget.fields) {
      if (f.type == FieldType.toggle || f.type == FieldType.select) continue;
      _ctrl[f.key] = TextEditingController(text: jStr(_values[f.key]));
    }
  }

  @override
  void dispose() {
    for (final c in _ctrl.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _pickDate(FieldSpec f) async {
    final c = _ctrl[f.key]!;
    final current = DateTime.tryParse(c.text);
    final picked = await showDatePicker(
      context: context,
      initialDate: current ?? DateTime(2021, 1, 1),
      firstDate: DateTime(1990),
      lastDate: DateTime(2100),
    );
    if (picked != null) {
      final m = picked.month.toString().padLeft(2, '0');
      final d = picked.day.toString().padLeft(2, '0');
      setState(() => c.text = '${picked.year}-$m-$d');
    }
  }

  Future<void> _submit() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    FocusScope.of(context).unfocus();
    final out = <String, dynamic>{};
    for (final f in widget.fields) {
      if (f.type == FieldType.toggle || f.type == FieldType.select) {
        out[f.key] = _values[f.key];
      } else {
        out[f.key] = _ctrl[f.key]!.text;
      }
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await widget.onSubmit(out);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal menyimpan. Coba lagi.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _field(FieldSpec f) {
    final label = f.required ? '${f.label} *' : f.label;
    String? required(String? v) =>
        f.required && (v == null || v.trim().isEmpty)
            ? '${f.label} wajib diisi'
            : null;
    switch (f.type) {
      case FieldType.toggle:
        return SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(f.label,
              style: const TextStyle(
                  fontWeight: FontWeight.w700, fontSize: 14.5)),
          subtitle: f.hint == null ? null : Text(f.hint!),
          value: _values[f.key] == true,
          activeThumbColor: AppColors.emerald,
          onChanged:
              _busy ? null : (v) => setState(() => _values[f.key] = v),
        );
      case FieldType.select:
        final rawOpts = f.options?.call() ?? const <Opt>[];
        final seenIds = <String>{};
        final opts = <Opt>[
          for (final o in rawOpts)
            if (o.id.isNotEmpty && seenIds.add(o.id)) o,
        ];
        final current = jStr(_values[f.key]);
        final hasCurrent = current.isEmpty || opts.any((o) => o.id == current);
        return DropdownButtonFormField<String>(
          initialValue: current,
          isExpanded: true,
          decoration: InputDecoration(labelText: label, helperText: f.hint),
          items: [
            const DropdownMenuItem(value: '', child: Text('— Pilih —')),
            if (!hasCurrent)
              DropdownMenuItem(value: current, child: Text(current)),
            for (final o in opts)
              DropdownMenuItem(
                  value: o.id,
                  child: Text(o.label, overflow: TextOverflow.ellipsis)),
          ],
          validator: (v) => required(v),
          onChanged: _busy
              ? null
              : (v) {
                  setState(() => _values[f.key] = v ?? '');
                  widget.onValuesChanged?.call(Map<String, dynamic>.from(_values));
                },
        );
      case FieldType.date:
        return TextFormField(
          controller: _ctrl[f.key],
          readOnly: true,
          enabled: !_busy,
          onTap: () => _pickDate(f),
          decoration: InputDecoration(
            labelText: label,
            helperText: f.hint,
            suffixIcon: const Icon(Icons.calendar_month_rounded),
          ),
          validator: required,
        );
      case FieldType.password:
        return TextFormField(
          controller: _ctrl[f.key],
          enabled: !_busy,
          obscureText: true,
          decoration: InputDecoration(labelText: label, helperText: f.hint),
          validator: required,
        );
      case FieldType.number:
        return TextFormField(
          controller: _ctrl[f.key],
          enabled: !_busy,
          keyboardType:
              const TextInputType.numberWithOptions(decimal: true, signed: true),
          decoration: InputDecoration(labelText: label, helperText: f.hint),
          validator: required,
        );
      case FieldType.multiline:
        return TextFormField(
          controller: _ctrl[f.key],
          enabled: !_busy,
          minLines: 3,
          maxLines: 6,
          decoration: InputDecoration(labelText: label, helperText: f.hint),
          validator: required,
        );
      case FieldType.text:
        return TextFormField(
          controller: _ctrl[f.key],
          enabled: !_busy,
          textCapitalization: TextCapitalization.sentences,
          decoration: InputDecoration(labelText: label, helperText: f.hint),
          validator: required,
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    return Form(
      key: _formKey,
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        for (final f in _visible) ...[
          _field(f),
          const SizedBox(height: 12),
        ],
        if (widget.beforeSubmit != null) ...[
          widget.beforeSubmit!,
          const SizedBox(height: 12),
        ],
        if (_error != null) ...[
          InfoBanner(
              message: _error!, icon: Icons.error_outline, tone: toneRose),
          const SizedBox(height: 12),
        ],
        FilledButton(
          onPressed: _busy ? null : _submit,
          child: _busy
              ? const SizedBox(
                  width: 20,
                  height: 20,
                  child: CircularProgressIndicator(
                      strokeWidth: 2, color: Colors.white))
              : Text(widget.submitLabel,
                  style: const TextStyle(
                      fontSize: 15.5, fontWeight: FontWeight.w800)),
        ),
      ]),
    );
  }
}

Future<bool> showFormSheet(
  BuildContext context, {
  required String title,
  required Widget Function(BuildContext sheetContext) builder,
}) async {
  final res = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    backgroundColor: Colors.white,
    shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
    builder: (ctx) => Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.of(ctx).viewInsets.bottom),
      child: ConstrainedBox(
        constraints:
            BoxConstraints(maxHeight: MediaQuery.of(ctx).size.height * 0.9),
        child: SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(title,
                      style: const TextStyle(
                          fontSize: 18,
                          fontWeight: FontWeight.w800,
                          color: AppColors.slate900)),
                  const SizedBox(height: 14),
                  builder(ctx),
                ]),
          ),
        ),
      ),
    ),
  );
  return res ?? false;
}

// --------------------------------------------------------------- list ------

/// Layar penuh dengan AppBar bertema emerald.
class ResourceScreen extends StatelessWidget {
  const ResourceScreen({super.key, required this.config});

  final ResourceConfig config;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: emeraldAppBar(config.title),
      body: ResourceBody(config: config),
    );
  }
}

AppBar emeraldAppBar(String title, {PreferredSizeWidget? bottom}) => AppBar(
      title: Text(title,
          style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 18)),
      foregroundColor: Colors.white,
      backgroundColor: AppColors.emerald,
      flexibleSpace: Container(
          decoration: const BoxDecoration(gradient: heroGradient)),
      bottom: bottom,
    );

class ResourceBody extends StatefulWidget {
  const ResourceBody({super.key, required this.config});

  final ResourceConfig config;

  @override
  State<ResourceBody> createState() => _ResourceBodyState();
}

class _ResourceBodyState extends State<ResourceBody> {
  final ScrollController _scrollCtrl = ScrollController();
  Timer? _debounce;
  List<JsonMap> _items = [];
  bool _loading = true;
  bool _loadingMore = false;
  bool _hasMore = false;
  int _total = 0;
  int _gen = 0;
  String? _error;
  String _query = '';

  ResourceConfig get c => widget.config;
  bool get _paged => c.loader == null;
  String get _keyword => _query.trim();

  @override
  void initState() {
    super.initState();
    _scrollCtrl.addListener(_onScroll);
    _load();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _scrollCtrl.removeListener(_onScroll);
    _scrollCtrl.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollCtrl.hasClients) return;
    final pos = _scrollCtrl.position;
    if (pos.pixels >= pos.maxScrollExtent - 160 &&
        !_loading &&
        !_loadingMore &&
        _hasMore) {
      _loadMore();
    }
  }

  Map<String, dynamic> _pageQuery(int offset) => {
        'offset': offset,
        'limit': c.pageSize,
        if (c.scoped) ...appSession.schoolQuery,
        ...c.listQuery,
        if (c.serverKeyword && _keyword.isNotEmpty) 'keyword': _keyword,
      };

  /// Ambil satu halaman: daftar, total, dan penanda masih ada data.
  Future<(List<JsonMap>, int)> _fetchPage(int offset) async {
    final raw = await apiClient.get(c.path, query: _pageQuery(offset));
    final list = jList(raw);
    final meta = jMap(raw is Map ? raw['meta'] : null);
    return (list, jInt(meta['total'], offset + list.length));
  }

  void _applyFirstPage(List<JsonMap> list, int total) {
    _items = list;
    _total = total;
    _hasMore = list.length >= c.pageSize && _items.length < _total;
  }

  /// Bila isi belum memenuhi layar padahal masih ada data, muat lagi.
  void _fillViewportIfNeeded() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_hasMore || _loading || _loadingMore) return;
      if (_scrollCtrl.hasClients &&
          _scrollCtrl.position.maxScrollExtent <= 0) {
        _loadMore();
      }
    });
  }

  Future<void> _load() async {
    final gen = ++_gen;
    setState(() {
      _loading = true;
      _loadingMore = false;
      _error = null;
    });
    try {
      if (c.prepare != null) await c.prepare!();
      if (_paged) {
        final (list, total) = await _fetchPage(0);
        if (!mounted || gen != _gen) return;
        setState(() => _applyFirstPage(list, total));
      } else {
        final list = await c.loader!();
        if (!mounted || gen != _gen) return;
        setState(() {
          _items = list;
          _total = list.length;
          _hasMore = false;
        });
      }
    } on ApiException catch (e) {
      if (mounted && gen == _gen) setState(() => _error = e.message);
    } catch (_) {
      if (mounted && gen == _gen) {
        setState(() => _error = 'Gagal memuat data.');
      }
    } finally {
      if (mounted && gen == _gen) {
        setState(() => _loading = false);
        _fillViewportIfNeeded();
      }
    }
  }

  Future<void> _loadMore() async {
    if (!_paged || _loading || _loadingMore || !_hasMore) return;
    final gen = _gen;
    final keyword = _keyword;
    setState(() => _loadingMore = true);
    try {
      final (list, total) = await _fetchPage(_items.length);
      if (!mounted || gen != _gen || keyword != _keyword) return;
      final seen = _items.map(entityId).toSet();
      final fresh = list.where((e) => !seen.contains(entityId(e))).toList();
      setState(() {
        _items = [..._items, ...fresh];
        _total = total;
        _hasMore = list.length >= c.pageSize &&
            fresh.isNotEmpty &&
            _items.length < _total;
      });
    } on ApiException catch (e) {
      if (mounted && gen == _gen) {
        setState(() => _hasMore = false);
        showSnack(context, e.message, error: true);
      }
    } catch (_) {
      if (mounted && gen == _gen) setState(() => _hasMore = false);
    } finally {
      if (mounted && gen == _gen) {
        setState(() => _loadingMore = false);
        _fillViewportIfNeeded();
      }
    }
  }

  /// Muat semua halaman tersisa (untuk pencarian sisi klien).
  Future<void> _loadAll() async {
    final keyword = _keyword;
    while (mounted && _hasMore && keyword == _keyword) {
      if (_loadingMore || _loading) {
        await Future<void>.delayed(const Duration(milliseconds: 80));
        continue;
      }
      await _loadMore();
    }
  }

  /// Muat ulang halaman pertama dengan kata kunci server (tanpa `prepare`).
  Future<void> _reloadFirstPage() async {
    final gen = ++_gen;
    setState(() {
      _loading = true;
      _loadingMore = false;
      _error = null;
    });
    try {
      final (list, total) = await _fetchPage(0);
      if (!mounted || gen != _gen) return;
      setState(() => _applyFirstPage(list, total));
      if (_scrollCtrl.hasClients) _scrollCtrl.jumpTo(0);
    } on ApiException catch (e) {
      if (mounted && gen == _gen) setState(() => _error = e.message);
    } catch (_) {
      if (mounted && gen == _gen) {
        setState(() => _error = 'Gagal memuat data.');
      }
    } finally {
      if (mounted && gen == _gen) {
        setState(() => _loading = false);
        _fillViewportIfNeeded();
      }
    }
  }

  void _onQueryChanged(String v) {
    setState(() => _query = v);
    _debounce?.cancel();
    if (!_paged) return;
    if (c.serverKeyword) {
      _debounce = Timer(const Duration(milliseconds: 350), _reloadFirstPage);
    } else if (_keyword.isNotEmpty && _hasMore) {
      _debounce = Timer(const Duration(milliseconds: 250), _loadAll);
    }
  }

  Future<void> _afterChange() async {
    await c.onChanged?.call();
    if (!mounted) return;
    await _load();
  }

  Future<void> _openForm(JsonMap? item, {Payload? preset}) async {
    final editing = item != null;
    if (c.prepare != null) {
      try {
        await c.prepare!();
      } catch (_) {}
    }
    if (!mounted) return;
    final initial = c.initialValues != null
        ? c.initialValues!(item)
        : defaultInitialValues(c.fields, item);
    String? createdUsername;
    final saved = await showFormSheet(
      context,
      title: editing ? 'Ubah ${c.title}' : 'Tambah ${c.title}',
      builder: (sheetCtx) => ResourceForm(
        fields: c.fields,
        values: initial,
        editing: editing,
        onSubmit: (values) async {
          var payload = c.buildPayload != null
              ? c.buildPayload!(values, item)
              : defaultPayload(c.fields, values, editing);
          if (item != null) {
            for (final k in c.preserveKeys) {
              if (!payload.containsKey(k) && item[k] != null) {
                payload[k] = item[k];
              }
            }
          }
          if (preset != null) payload = {...payload, ...preset};
          payload = _withSchool(c, payload);
          if (editing) {
            await apiClient.put('${c.path}/${entityId(item)}',
                body: payload, query: _writeQuery(c));
          } else {
            final res = await apiClient.post(c.createPath ?? c.path,
                body: payload, query: _writeQuery(c));
            final obj = jObject(res);
            final topMap = jMap(res);
            final uname = jStr(obj['username']).trim().isNotEmpty
                ? jStr(obj['username']).trim()
                : jStr(topMap['username']).trim();
            if (uname.isNotEmpty) createdUsername = uname;
          }
          if (sheetCtx.mounted) Navigator.of(sheetCtx).pop(true);
        },
      ),
    );
    if (saved) {
      if (mounted) {
        final msg = editing
            ? 'Perubahan tersimpan.'
            : (createdUsername != null && createdUsername!.isNotEmpty
                ? 'Berhasil ditambahkan (Username: $createdUsername)'
                : 'Data ditambahkan.');
        showSnack(context, msg);
      }
      await _afterChange();
    }
  }

  Future<void> _delete(JsonMap item) async {
    final name = c.titleOf(item);
    final extra = c.deleteMessage?.call(item);
    final ok = await confirmDialog(context,
        title: 'Hapus data?',
        message: extra ?? '"$name" akan dihapus. Tindakan ini tidak dapat dibatalkan.',
        confirmLabel: 'Hapus',
        danger: true);
    if (!ok) return;
    try {
      await apiClient.delete('${c.path}/${entityId(item)}',
          query: _writeQuery(c));
      if (mounted) showSnack(context, 'Data dihapus.');
      await _afterChange();
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    }
  }

  void _showDetail(JsonMap item) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints:
              BoxConstraints(maxHeight: MediaQuery.of(ctx).size.height * 0.8),
          child: ListView(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
            shrinkWrap: true,
            children: [
              Text(c.titleOf(item),
                  style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                      color: AppColors.slate900)),
              const SizedBox(height: 12),
              for (final f in c.fields)
                if (f.type != FieldType.password)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 10),
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(f.label.toUpperCase(),
                              style: const TextStyle(
                                  fontSize: 10.5,
                                  fontWeight: FontWeight.w800,
                                  letterSpacing: 0.4,
                                  color: AppColors.slate500)),
                          Text(
                              f.type == FieldType.toggle
                                  ? (jBool(item[f.key]) ? 'Ya' : 'Tidak')
                                  : (jStr(item[f.key]).isEmpty
                                      ? '-'
                                      : jStr(item[f.key])),
                              style: const TextStyle(
                                  fontSize: 14.5,
                                  fontWeight: FontWeight.w600,
                                  color: AppColors.slate900)),
                        ]),
                  ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final q = _query.trim().toLowerCase();
    final shown = (q.isEmpty || (_paged && c.serverKeyword))
        ? _items
        : _items.where((it) {
            final hay = c.searchText != null
                ? c.searchText!(it)
                : '${c.titleOf(it)} ${c.subtitleOf?.call(it) ?? ''}';
            return hay.toLowerCase().contains(q);
          }).toList();

    Widget content;
    if (_loading && _items.isEmpty) {
      content = const SkeletonList(rows: 6);
    } else if (_error != null && _items.isEmpty) {
      content = ErrorState(message: _error!, onRetry: _load);
    } else if (shown.isEmpty) {
      content = EmptyState(
        title: q.isEmpty ? c.emptyMessage : 'Tidak ditemukan',
        message: q.isEmpty && c.canCreate
            ? 'Ketuk tombol Tambah untuk membuat data baru.'
            : null,
        icon: c.icon,
        actionLabel: q.isEmpty && c.canCreate ? 'Tambah' : null,
        onAction: q.isEmpty && c.canCreate ? () => _openForm(null) : null,
      );
    } else {
      content = RefreshIndicator(
        onRefresh: _load,
        child: ListView.builder(
          controller: _scrollCtrl,
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(14, 4, 14, 96),
          itemCount: shown.length + 1,
          itemBuilder: (_, i) =>
              i < shown.length ? _row(shown[i]) : _footer(shown.length),
        ),
      );
    }

    return Stack(children: [
      Column(children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 8),
          child: TextField(
            onChanged: _onQueryChanged,
            decoration: InputDecoration(
              hintText: 'Cari ${c.title.toLowerCase()}...',
              isDense: true,
              prefixIcon: const Icon(Icons.search_rounded),
              suffixText:
                  '${shown.length}/${_total > _items.length ? _total : _items.length}',
            ),
          ),
        ),
        if (_loading && _items.isNotEmpty)
          const LinearProgressIndicator(minHeight: 2),
        Expanded(child: content),
      ]),
      if (c.canCreate)
        Positioned(
          right: 16,
          bottom: 16,
          child: FloatingActionButton.extended(
            heroTag: 'fab-${c.title}',
            backgroundColor: AppColors.emerald,
            foregroundColor: Colors.white,
            onPressed: () => _openForm(null),
            icon: const Icon(Icons.add_rounded),
            label: const Text('Tambah',
                style: TextStyle(fontWeight: FontWeight.w800)),
          ),
        ),
    ]);
  }

  Widget _footer(int shownCount) {
    if (_loadingMore) {
      return const Padding(
        padding: EdgeInsets.symmetric(vertical: 16),
        child: Row(mainAxisAlignment: MainAxisAlignment.center, children: [
          SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(
                  strokeWidth: 2, color: AppColors.emerald)),
          SizedBox(width: 10),
          Text('Memuat data berikutnya...',
              style: TextStyle(fontSize: 12.5, color: AppColors.slate500)),
        ]),
      );
    }
    if (!_hasMore && shownCount >= 10) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 16),
        child: Center(
          child: Text('Semua $shownCount data telah ditampilkan',
              style:
                  const TextStyle(fontSize: 12, color: AppColors.slate400)),
        ),
      );
    }
    return const SizedBox.shrink();
  }

  Widget _row(JsonMap item) {
    final title = c.titleOf(item);
    final sub = c.subtitleOf?.call(item);
    final badge = c.badgeOf?.call(item);
    final indent = (c.indentOf?.call(item) ?? 0).clamp(0, 4) * 14.0;
    final actions = c.rowActions
        .where((a) => a.visible == null || a.visible!(item))
        .toList();
    final hasMenu = c.canEdit || c.canDelete || actions.isNotEmpty;
    return Padding(
      padding: EdgeInsets.only(bottom: 8, left: indent),
      child: InkWell(
        borderRadius: BorderRadius.circular(18),
        onTap: () => c.canEdit ? _openForm(item) : _showDetail(item),
        child: SoftCard(
          padding: const EdgeInsets.fromLTRB(12, 10, 4, 10),
          child: Row(children: [
            Builder(builder: (_) {
              final tone = avatarToneFor(title);
              return Container(
                width: 40,
                height: 40,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                    color: tone.background,
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(color: tone.border)),
                child: Text(
                  title.trim().isEmpty ? '?' : title.trim()[0].toUpperCase(),
                  style: TextStyle(
                      fontWeight: FontWeight.w800,
                      fontSize: 16,
                      color: tone.foreground),
                ),
              );
            }),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(title,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                            fontWeight: FontWeight.w800,
                            fontSize: 14.5,
                            color: AppColors.slate900)),
                    if (sub != null && sub.isNotEmpty)
                      Text(sub,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                              fontSize: 12, color: AppColors.slate500)),
                    if (badge != null && badge.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Pill(badge, tone: toneEmerald),
                      ),
                  ]),
            ),
            if (hasMenu)
              PopupMenuButton<String>(
                icon: const Icon(Icons.more_vert_rounded,
                    color: AppColors.slate500),
                onSelected: (v) async {
                  if (v == 'detail') {
                    _showDetail(item);
                  } else if (v == 'edit') {
                    await _openForm(item);
                  } else if (v == 'delete') {
                    await _delete(item);
                  } else if (v.startsWith('act:')) {
                    final i = int.parse(v.substring(4));
                    try {
                      await actions[i].run(context, item);
                    } on ApiException catch (e) {
                      if (mounted) showSnack(context, e.message, error: true);
                    }
                    if (!mounted) return;
                    await _afterChange();
                  }
                },
                itemBuilder: (_) => [
                  const PopupMenuItem(
                      value: 'detail',
                      child: ListTile(
                          dense: true,
                          leading: Icon(Icons.visibility_outlined),
                          title: Text('Lihat detail'))),
                  for (var i = 0; i < actions.length; i++)
                    PopupMenuItem(
                        value: 'act:$i',
                        child: ListTile(
                            dense: true,
                            leading: Icon(actions[i].icon),
                            title: Text(actions[i].label))),
                  if (c.canEdit)
                    const PopupMenuItem(
                        value: 'edit',
                        child: ListTile(
                            dense: true,
                            leading: Icon(Icons.edit_outlined),
                            title: Text('Ubah'))),
                  if (c.canDelete)
                    const PopupMenuItem(
                        value: 'delete',
                        child: ListTile(
                            dense: true,
                            leading: Icon(Icons.delete_outline,
                                color: Color(0xFFBE123C)),
                            title: Text('Hapus',
                                style: TextStyle(color: Color(0xFFBE123C))))),
                ],
              ),
          ]),
        ),
      ),
    );
  }
}
