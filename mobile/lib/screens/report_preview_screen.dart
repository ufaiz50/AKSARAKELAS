import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:printing/printing.dart';

import '../widgets/common.dart';

/// Pratinjau PDF di dalam aplikasi (zoom, geser halaman) dengan aksi unduh.
class ReportPreviewScreen extends StatelessWidget {
  const ReportPreviewScreen({
    super.key,
    required this.title,
    required this.bytes,
    required this.onDownload,
  });

  final String title;
  final Uint8List bytes;
  final Future<void> Function() onDownload;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.slate100,
      appBar: AppBar(
        title: Text(title,
            style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
        actions: [
          IconButton(
              tooltip: 'Unduh PDF',
              onPressed: onDownload,
              icon: const Icon(Icons.download_rounded)),
        ],
      ),
      body: PdfPreview(
        build: (_) async => bytes,
        useActions: false,
        canChangePageFormat: false,
        canChangeOrientation: false,
        canDebug: false,
        allowPrinting: false,
        allowSharing: false,
        maxPageWidth: 700,
        scrollViewDecoration: const BoxDecoration(color: AppColors.slate100),
        loadingWidget: const CircularProgressIndicator(),
        onError: (context, error) => const EmptyState(
          title: 'Pratinjau gagal dimuat',
          message: 'Coba unduh PDF lalu buka dengan aplikasi PDF.',
          icon: Icons.picture_as_pdf_outlined,
        ),
      ),
    );
  }
}
