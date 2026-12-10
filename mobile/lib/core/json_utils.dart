/// Helper kecil untuk membaca JSON dinamis dari API dengan aman (null-safe).
library;

import 'dart:convert' show json;

typedef JsonMap = Map<String, dynamic>;

/// Ekstrak list dari respons `{data: [...]}` atau array langsung.
List<JsonMap> jList(dynamic raw) {
  dynamic source = raw;
  if (source is Map && source['data'] != null) source = source['data'];
  if (source is List) {
    return source
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
  }
  return <JsonMap>[];
}

/// Ekstrak objek tunggal dari `{data: {...}}` atau map langsung.
JsonMap jObject(dynamic raw) {
  dynamic source = raw;
  if (source is Map && source['data'] is Map) source = source['data'];
  if (source is Map) return Map<String, dynamic>.from(source);
  return <String, dynamic>{};
}

JsonMap jMap(dynamic raw) {
  if (raw is Map) return Map<String, dynamic>.from(raw);
  return <String, dynamic>{};
}

List<JsonMap> jChildren(dynamic raw) {
  if (raw is List) {
    return raw
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
  }
  return <JsonMap>[];
}

String jStr(dynamic value, [String fallback = '']) {
  if (value == null) return fallback;
  final text = value.toString();
  return text == 'null' ? fallback : text;
}

int jInt(dynamic value, [int fallback = 0]) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value.trim()) ?? fallback;
  return fallback;
}

double? jDouble(dynamic value) {
  if (value is num) return value.toDouble();
  if (value is String) {
    return double.tryParse(value.trim().replaceAll(',', '.'));
  }
  return null;
}

bool jBool(dynamic value, [bool fallback = false]) {
  if (value is bool) return value;
  if (value is String) return value.toLowerCase() == 'true';
  if (value is num) return value != 0;
  return fallback;
}

/// ID entitas: `uuid` lebih diutamakan, lalu `id`.
String entityId(JsonMap? item) {
  if (item == null) return '';
  final uuid = jStr(item['uuid']);
  if (uuid.isNotEmpty) return uuid;
  return jStr(item['id']);
}

String formatNumber(double? value) {
  if (value == null) return '';
  if (value == value.roundToDouble()) return value.toStringAsFixed(0);
  return value.toString();
}

dynamic jsonDecodeSafe(String raw) {
  try {
    return json.decode(raw);
  } catch (_) {
    return null;
  }
}

const List<String> _kIndoMonthsShort = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'Mei',
  'Jun',
  'Jul',
  'Agt',
  'Sep',
  'Okt',
  'Nov',
  'Des',
];

String formatIndoShortDate(DateTime date) {
  final local = date.toLocal();
  return '${local.day} ${_kIndoMonthsShort[local.month - 1]} ${local.year}';
}
