import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../core/api_client.dart';
import '../widgets/common.dart';
import '../widgets/kai_widgets.dart';

class EditProfileScreen extends StatefulWidget {
  const EditProfileScreen({super.key});

  @override
  State<EditProfileScreen> createState() => _EditProfileScreenState();
}

class _EditProfileScreenState extends State<EditProfileScreen> {
  final _formKey = GlobalKey<FormState>();
  late TextEditingController _nama;
  late TextEditingController _email;
  late TextEditingController _nip;
  late TextEditingController _noHp;
  late TextEditingController _tempatLahir;
  late TextEditingController _tanggalLahir;
  late TextEditingController _alamat;
  String _jenisKelamin = '';
  String _avatarBase64 = '';
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    final u = apiClient.user;
    _nama = TextEditingController(text: u?.namaLengkap ?? '');
    _email = TextEditingController(text: u?.email ?? '');
    _nip = TextEditingController(text: u?.nip ?? '');
    _noHp = TextEditingController(text: u?.noHp ?? '');
    _tempatLahir = TextEditingController(text: u?.tempatLahir ?? '');
    _tanggalLahir = TextEditingController(
      text: (u?.tanggalLahir.length ?? 0) >= 10
          ? u!.tanggalLahir.substring(0, 10)
          : (u?.tanggalLahir ?? ''),
    );
    _alamat = TextEditingController(text: u?.alamat ?? '');
    _jenisKelamin = u?.jenisKelamin ?? '';
    _avatarBase64 = u?.avatar ?? '';
  }

  @override
  void dispose() {
    _nama.dispose();
    _email.dispose();
    _nip.dispose();
    _noHp.dispose();
    _tempatLahir.dispose();
    _tanggalLahir.dispose();
    _alamat.dispose();
    super.dispose();
  }

  Future<void> _pickImage() async {
    final picker = ImagePicker();
    final photo = await picker.pickImage(
      source: ImageSource.gallery,
      maxWidth: 600,
      maxHeight: 600,
      imageQuality: 80,
    );
    if (photo == null) return;
    final bytes = await photo.readAsBytes();
    final b64 = 'data:image/jpeg;base64,${base64Encode(bytes)}';
    setState(() => _avatarBase64 = b64);
  }

  Future<void> _pickDate() async {
    final cur = DateTime.tryParse(_tanggalLahir.text);
    final picked = await showDatePicker(
      context: context,
      initialDate: cur ?? DateTime(1990, 1, 1),
      firstDate: DateTime(1950),
      lastDate: DateTime.now(),
    );
    if (picked != null) {
      final m = picked.month.toString().padLeft(2, '0');
      final d = picked.day.toString().padLeft(2, '0');
      setState(() => _tanggalLahir.text = '${picked.year}-$m-$d');
    }
  }

  Future<void> _save() async {
    if (!(_formKey.currentState?.validate() ?? false)) return;
    setState(() => _busy = true);
    try {
      final payload = <String, dynamic>{
        'nama_lengkap': _nama.text.trim(),
        'email': _email.text.trim(),
        'nip': _nip.text.trim(),
        'no_hp': _noHp.text.trim(),
        'tempat_lahir': _tempatLahir.text.trim(),
        'alamat': _alamat.text.trim(),
        'jenis_kelamin': _jenisKelamin,
      };
      if (_tanggalLahir.text.trim().isNotEmpty) {
        payload['tanggal_lahir'] = _tanggalLahir.text.trim();
      }
      if (_avatarBase64.isNotEmpty) {
        payload['avatar'] = _avatarBase64;
      }
      await apiClient.put('/me', body: payload);
      await apiClient.loadMe();
      if (mounted) {
        showSnack(context, 'Profil berhasil diperbarui');
        Navigator.of(context).pop(true);
      }
    } on ApiException catch (e) {
      if (mounted) showSnack(context, e.message, error: true);
    } catch (_) {
      if (mounted) showSnack(context, 'Gagal menyimpan profil', error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppColors.slate50,
      appBar: AppBar(title: const Text('Edit Profil & Biodata', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 18)), foregroundColor: Colors.white, backgroundColor: AppColors.emerald, flexibleSpace: Container(decoration: const BoxDecoration(gradient: heroGradient))),
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Form(
          key: _formKey,
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Center(
              child: Stack(children: [
                CircleAvatar(
                  radius: 46,
                  backgroundColor: AppColors.terracottaContainer,
                  backgroundImage: _avatarBase64.isNotEmpty
                      ? MemoryImage(base64Decode(_avatarBase64.split(',').last))
                      : null,
                  child: _avatarBase64.isEmpty
                      ? Text(
                          initialsOf(_nama.text),
                          style: const TextStyle(
                              fontSize: 28,
                              fontWeight: FontWeight.w800,
                              color: AppColors.emeraldDeep),
                        )
                      : null,
                ),
                Positioned(
                  bottom: 0,
                  right: 0,
                  child: InkWell(
                    onTap: _pickImage,
                    child: Container(
                      padding: const EdgeInsets.all(7),
                      decoration: const BoxDecoration(
                        color: AppColors.emerald,
                        shape: BoxShape.circle,
                      ),
                      child: const Icon(Icons.camera_alt_rounded,
                          size: 18, color: Colors.white),
                    ),
                  ),
                ),
              ]),
            ),
            const SizedBox(height: 6),
            const Center(
              child: Text('Ketuk ikon kamera untuk ganti foto',
                  style: TextStyle(fontSize: 11.5, color: AppColors.slate500)),
            ),
            const SizedBox(height: 20),
            SoftCard(
              padding: const EdgeInsets.all(16),
              child: Column(children: [
                TextFormField(
                  controller: _nama,
                  decoration: const InputDecoration(
                    labelText: 'Nama Lengkap *',
                    prefixIcon: Icon(Icons.person_outline_rounded),
                  ),
                  validator: (v) =>
                      v == null || v.trim().isEmpty ? 'Nama wajib diisi' : null,
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _nip,
                  decoration: const InputDecoration(
                    labelText: 'NIP / NUPTK',
                    prefixIcon: Icon(Icons.badge_outlined),
                  ),
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _email,
                  keyboardType: TextInputType.emailAddress,
                  decoration: const InputDecoration(
                    labelText: 'Email',
                    prefixIcon: Icon(Icons.email_outlined),
                  ),
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _noHp,
                  keyboardType: TextInputType.phone,
                  decoration: const InputDecoration(
                    labelText: 'No. WhatsApp / HP',
                    prefixIcon: Icon(Icons.phone_outlined),
                  ),
                ),
                const SizedBox(height: 12),
                DropdownButtonFormField<String>(
                  value: _jenisKelamin.isNotEmpty ? _jenisKelamin : null,
                  decoration: const InputDecoration(
                    labelText: 'Jenis Kelamin',
                    prefixIcon: Icon(Icons.wc_outlined),
                  ),
                  items: const [
                    DropdownMenuItem(value: 'Laki-laki', child: Text('Laki-laki')),
                    DropdownMenuItem(value: 'Perempuan', child: Text('Perempuan')),
                  ],
                  onChanged: (v) => setState(() => _jenisKelamin = v ?? ''),
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _tempatLahir,
                  decoration: const InputDecoration(
                    labelText: 'Tempat Lahir',
                    prefixIcon: Icon(Icons.location_on_outlined),
                  ),
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _tanggalLahir,
                  readOnly: true,
                  onTap: _pickDate,
                  decoration: const InputDecoration(
                    labelText: 'Tanggal Lahir',
                    prefixIcon: Icon(Icons.calendar_today_outlined),
                  ),
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: _alamat,
                  minLines: 2,
                  maxLines: 4,
                  decoration: const InputDecoration(
                    labelText: 'Alamat Tempat Tinggal',
                    prefixIcon: Icon(Icons.home_outlined),
                  ),
                ),
              ]),
            ),
            const SizedBox(height: 20),
            FilledButton.icon(
              style: FilledButton.styleFrom(minimumSize: const Size(0, 50)),
              onPressed: _busy ? null : _save,
              icon: _busy
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white))
                  : const Icon(Icons.save_rounded),
              label: const Text('Simpan Perubahan',
                  style: TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
            ),
          ]),
        ),
      ),
    );
  }
}
