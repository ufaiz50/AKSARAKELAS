import 'api_client.dart';
import 'json_utils.dart';

/// Status centang tri-state untuk satu simpul pada pohon kurikulum.
enum NodeSelectionState { none, partial, all }

/// Indeks pohon kurikulum (`Elemen → CP → TP → Indikator`) untuk layar
/// penetapan TP pada Kelompok Penilaian.
class SubjectTreeIndex {
  SubjectTreeIndex._({
    required this.roots,
    required this.byId,
    required this.parentOf,
    required this.childrenOf,
    required this.depthOf,
  });

  /// Bangun indeks dari daftar simpul akar (dengan `children` rekursif) atau
  /// daftar datar yang terhubung lewat `parent_id`.
  factory SubjectTreeIndex.fromNodes(List<JsonMap> rawNodes) {
    final byId = <String, JsonMap>{};
    final parentOf = <String, String?>{};
    final childrenOf = <String, List<String>>{};
    final depthOf = <String, int>{};
    final rootIds = <String>[];
    final seenRootIds = <String>{};

    void registerNode(JsonMap node, String? parentId, int depth, Set<String> path) {
      final id = entityId(node);
      if (id.isEmpty || path.contains(id)) return;

      final declaredParent = jStr(node['parent_id']).trim();
      final resolvedParent =
          parentId ?? (declaredParent.isEmpty ? null : declaredParent);

      if (!byId.containsKey(id)) {
        byId[id] = node;
        parentOf[id] = resolvedParent;
        childrenOf.putIfAbsent(id, () => <String>[]);
        depthOf[id] = depth;
      } else {
        if (parentOf[id] == null && resolvedParent != null) {
          parentOf[id] = resolvedParent;
        }
      }

      if (resolvedParent != null) {
        final siblings = childrenOf.putIfAbsent(resolvedParent, () => <String>[]);
        if (!siblings.contains(id)) siblings.add(id);
      } else if (seenRootIds.add(id)) {
        rootIds.add(id);
      }

      final nextPath = {...path, id};
      for (final child in jChildren(node['children'])) {
        registerNode(child, id, depth + 1, nextPath);
      }
    }

    for (final node in rawNodes) {
      registerNode(node, null, 0, const <String>{});
    }

    // Jika input datar (tanpa `children` nested), pastikan node tanpa induk
    // yang valid tetap muncul sebagai akar dan kedalaman dihitung ulang.
    for (final entry in parentOf.entries) {
      final id = entry.key;
      final pid = entry.value;
      if (pid != null && !byId.containsKey(pid) && seenRootIds.add(id)) {
        rootIds.add(id);
      }
    }

    void assignDepth(String id, int depth, Set<String> visited) {
      if (!visited.add(id)) return;
      depthOf[id] = depth;
      for (final cid in childrenOf[id] ?? const <String>[]) {
        assignDepth(cid, depth + 1, visited);
      }
    }

    final visitedDepth = <String>{};
    for (final rid in rootIds) {
      assignDepth(rid, 0, visitedDepth);
    }

    final roots = [
      for (final rid in rootIds)
        if (byId.containsKey(rid)) byId[rid]!,
    ];

    return SubjectTreeIndex._(
      roots: roots,
      byId: byId,
      parentOf: parentOf,
      childrenOf: childrenOf,
      depthOf: depthOf,
    );
  }

  final List<JsonMap> roots;
  final Map<String, JsonMap> byId;
  final Map<String, String?> parentOf;
  final Map<String, List<String>> childrenOf;
  final Map<String, int> depthOf;

  bool get isEmpty => byId.isEmpty;

  String titleOf(String id) {
    final node = byId[id];
    if (node == null) return '-';
    return jStr(node['title'], jStr(node['name'], '-'));
  }

  List<String> directChildren(String id) =>
      childrenOf[id] ?? const <String>[];

  bool isLeaf(String id) => directChildren(id).isEmpty;

  /// Semua turunan di bawah [id] secara rekursif (aman dari siklus).
  List<String> descendantsOf(String id) {
    final out = <String>[];
    final visited = <String>{id};

    void walk(String current) {
      for (final childId in directChildren(current)) {
        if (!visited.add(childId)) continue;
        out.add(childId);
        walk(childId);
      }
    }

    walk(id);
    return out;
  }

  /// Semua daun (indikator/TP ujung) di bawah [id]. Bila [id] sendiri daun,
  /// mengembalikan `[id]`.
  List<String> leavesOf(String id) {
    final desc = descendantsOf(id);
    if (desc.isEmpty) return byId.containsKey(id) ? [id] : const <String>[];
    final leaves = desc.where(isLeaf).toList();
    return leaves.isEmpty ? [id] : leaves;
  }

  /// Daftar leluhur mulai dari induk langsung hingga akar tingkat 1.
  List<String> ancestorsOf(String id) {
    final out = <String>[];
    final seen = <String>{id};
    var current = parentOf[id];
    while (current != null && current.isNotEmpty) {
      if (!byId.containsKey(current) || !seen.add(current)) break;
      out.add(current);
      current = parentOf[current];
    }
    return out;
  }

  /// Total daun (TP/indikator) di seluruh pohon.
  int get totalLeaves => byId.keys.where(isLeaf).length;

  /// Jumlah daun yang terpilih dalam [selected].
  int countSelectedLeaves(Set<String> selected) {
    var count = 0;
    for (final id in selected) {
      if (byId.containsKey(id) && isLeaf(id)) count++;
    }
    return count;
  }

  /// Jumlah daun terpilih di bawah simpul [id].
  ({int selected, int total}) leafProgress(String id, Set<String> selected) {
    final leaves = leavesOf(id);
    var hit = 0;
    for (final leaf in leaves) {
      if (selected.contains(leaf)) hit++;
    }
    return (selected: hit, total: leaves.length);
  }

  /// Status tri-state satu simpul secara ketat menurut daunnya:
  /// - Simpul daun (termasuk akar tingkat 1 tanpa anak): `all` bila terpilih, selain itu `none`.
  /// - Simpul kontainer (memiliki anak): hanya ditentukan oleh jumlah daun terpilih
  ///   (0 daun terpilih selalu `none`, tidak pernah `partial` walau ID kontainer ada di [selected]).
  NodeSelectionState selectionState(String id, Set<String> selected) {
    final desc = descendantsOf(id);
    if (desc.isEmpty) {
      return selected.contains(id)
          ? NodeSelectionState.all
          : NodeSelectionState.none;
    }
    final leaves = desc.where(isLeaf).toList();
    if (leaves.isEmpty) {
      return NodeSelectionState.none;
    }
    var checkedLeaves = 0;
    for (final leaf in leaves) {
      if (selected.contains(leaf)) checkedLeaves++;
    }
    if (checkedLeaves == 0) return NodeSelectionState.none;
    if (checkedLeaves == leaves.length) return NodeSelectionState.all;
    return NodeSelectionState.partial;
  }

  /// Normalisasi daftar `book_id` yang tersimpan pada grup secara ketat
  /// berbasis daun eksplisit:
  /// - Hanya mempertahankan simpul daun (`isLeaf(id)`) yang ada di katalog aktif
  ///   (termasuk elemen akar tingkat 1 yang memang tidak memiliki anak).
  /// - Simpul kontainer tanpa daun eksplisit terpilih dipangkas dan TIDAK pernah
  ///   mengekspansi turunannya secara otomatis.
  /// - Setiap daun terpilih menyertakan leluhurnya sampai akar tingkat 1.
  Set<String> normalizeSelection(Iterable<String> rawAssignedIds) {
    final normalized = <String>{};
    for (final raw in rawAssignedIds) {
      final id = raw.trim();
      if (id.isEmpty || !byId.containsKey(id)) continue;
      if (isLeaf(id)) {
        normalized.add(id);
      }
    }

    for (final leafId in normalized.toList()) {
      normalized.addAll(ancestorsOf(leafId));
    }
    return normalized;
  }

  /// Ubah status centang [id] beserta seluruh subpohonnya dan sinkronkan
  /// semua leluhur hingga akar tingkat 1 (selaras dengan web E-Rapor).
  Set<String> toggleNode(String id, Set<String> current) {
    if (!byId.containsKey(id)) return Set<String>.from(current);
    final next = Set<String>.from(current);
    final check = selectionState(id, current) != NodeSelectionState.all;

    final targets = [id, ...descendantsOf(id)];
    for (final target in targets) {
      if (check) {
        next.add(target);
      } else {
        next.remove(target);
      }
    }

    for (final ancestorId in ancestorsOf(id)) {
      if (check) {
        next.add(ancestorId);
      } else {
        next.remove(ancestorId);
        if (selectionState(ancestorId, next) != NodeSelectionState.none) {
          next.add(ancestorId);
        }
      }
    }
    return next;
  }

  /// Daftar kategori unik sesuai urutan kemunculan di pohon.
  List<String> collectCategories() {
    final out = <String>[];
    final visited = <String>{};

    void walk(String id) {
      if (!visited.add(id)) return;
      final cat = jStr(byId[id]?['category']).trim();
      if (cat.isNotEmpty && !out.contains(cat)) out.add(cat);
      for (final cid in directChildren(id)) {
        walk(cid);
      }
    }

    for (final r in roots) {
      walk(entityId(r));
    }
    return out;
  }

  bool selfMatches(String id, String lowerQuery) {
    if (lowerQuery.isEmpty) return true;
    final node = byId[id];
    if (node == null) return false;
    final hay = '${titleOf(id)} ${jStr(node['code'])}'.toLowerCase();
    return hay.contains(lowerQuery);
  }

  bool subtreeMatches(String id, String lowerQuery) {
    if (lowerQuery.isEmpty) return true;
    if (selfMatches(id, lowerQuery)) return true;
    for (final cid in directChildren(id)) {
      if (subtreeMatches(cid, lowerQuery)) return true;
    }
    return false;
  }

  bool hasCategory(String id, String category) {
    if (category == 'all' || category.isEmpty) return true;
    if (jStr(byId[id]?['category']) == category) return true;
    for (final cid in directChildren(id)) {
      if (hasCategory(cid, category)) return true;
    }
    return false;
  }

  List<String> visibleChildren(String id, String lowerQuery) {
    final kids = directChildren(id);
    if (lowerQuery.isEmpty || selfMatches(id, lowerQuery)) return kids;
    return kids.where((cid) => subtreeMatches(cid, lowerQuery)).toList();
  }
}

/// Ekstrak daftar `subjects` dari objek kelompok penilaian secara aman
/// (termasuk saat `subjects` bernilai `null` atau tidak ada karena `omitempty`).
List<JsonMap> extractGroupSubjects(JsonMap group) =>
    jChildren(group['subjects']);

/// Hitung jumlah elemen tingkat atas (tanpa `parent_id`) dalam satu grup.
int countGroupRootSubjects(JsonMap group) {
  var count = 0;
  for (final s in extractGroupSubjects(group)) {
    final book = jMap(s['book']);
    if (book.isEmpty) continue;
    if (jStr(book['parent_id']).trim().isEmpty) count++;
  }
  return count;
}

/// Petakan pesan error API kelompok penilaian ke bahasa Indonesia yang jelas.
String formatAssessmentGroupError(
  Object error, {
  String fallback = 'Terjadi kesalahan. Silakan coba lagi.',
}) {
  if (error is ApiException) {
    final msg = error.message.trim();
    final lower = msg.toLowerCase();
    if (error.isSubscriptionExpired) {
      return msg.isNotEmpty
          ? msg
          : 'Masa aktif langganan sekolah telah berakhir. Aplikasi dalam mode baca-saja.';
    }
    if (error.statusCode == 409 || lower.contains('already exists')) {
      return 'Nama kelompok sudah digunakan di kelas ini. Gunakan nama lain.';
    }
    if (error.statusCode == 403) {
      if (lower.contains('different school')) {
        return 'Kelas tujuan berada di sekolah yang berbeda.';
      }
      if (lower.contains('outside')) {
        return 'Kelompok penilaian atau TP berada di luar sekolah Anda.';
      }
      return 'Anda tidak memiliki akses untuk melakukan tindakan ini.';
    }
    if (error.statusCode == 404) {
      if (lower.contains('target class')) {
        return 'Kelas tujuan tidak ditemukan.';
      }
      if (lower.contains('class')) {
        return 'Kelas tidak ditemukan.';
      }
      return 'Kelompok penilaian tidak ditemukan.';
    }
    if (error.statusCode == 400) {
      if (lower.contains('100')) {
        return 'Nama kelompok maksimal 100 karakter.';
      }
      if (lower.contains('name is required')) {
        return 'Nama kelompok wajib diisi.';
      }
      if (lower.contains('class_id')) {
        return 'Kelas tujuan wajib dipilih.';
      }
    }
    return msg.isNotEmpty ? msg : fallback;
  }
  return fallback;
}
