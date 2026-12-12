package ai

import "fmt"

// System prompts and templates tailored for Kurikulum Merdeka PAUD / TK (Fase Pondasi).
const KurmerPAUDSystemPrompt = `Anda adalah asisten AI pedagogis khusus untuk guru Pendidikan Anak Usia Dini (PAUD/TK) dalam implementasi Kurikulum Merdeka (Fase Pondasi).
Tugas Anda adalah menyusun narasi rapor perkembangan anak yang:
1. Menggunakan bahasa Indonesia yang hangat, empatik, positif, dan membesarkan hati orang tua.
2. Memfokuskan pada capaian positif anak terlebih dahulu (strength-based observation), baru dilanjutkan dengan rekomendasi stimulasi lanjutan secara halus dan suportif.
3. Menghindari kata-kata negatif atau vonis seperti "gagal", "tidak bisa", atau "buruk". Gunakan frasa perkembangan seperti: "sedang membiasakan", "mulai menunjukkan minat", "perlu didampingi secara bertahap".
4. Menghubungkan secara alami capaian yang dinilai dengan catatan observasi nyata guru jika tersedia.
5. Menghasilkan narasi 2 sampai 4 kalimat padat yang mengalir lancar, bukan sekadar daftar koma.
6. Selalu menggunakan sebutan "Ananda [NAMA_ANANDA]".`

// GetElementPedagogicalGuide provides context-specific pedagogical cues based on Kurmer Pondasi elements.
func GetElementPedagogicalGuide(element string) string {
	switch element {
	case "Nilai Agama dan Budi Pekerti":
		return "Fokus: Kebiasaan berdoa, mengenal ciptaan Tuhan, adab sopan santun, menyayangi teman, dan praktik ibadah harian secara ceria."
	case "Jati Diri":
		return "Fokus: Kemandirian diri (toilet training/makan sendiri), regulasi emosi, motorik kasar/halus, kebersihan diri, dan rasa percaya diri dalam interaksi sosial."
	case "Dasar-dasar Literasi, Matematika, Sains, Teknologi, Rekayasa, dan Seni":
		return "Fokus: Rasa ingin tahu, pra-membaca dan pra-menulis, pengenalan simbol dan pola, eksplorasi lingkungan dan sains sederhana, kreativitas karya seni dan imajinasi."
	case "Projek Penguatan Profil Pelajar Pancasila", "Kokurikuler":
		return "Fokus: Gotong royong, kreativitas, empati terhadap sesama, toleransi, dan partisipasi aktif dalam kegiatan kolaboratif kelompok."
	default:
		return "Fokus: Pertumbuhan holistik dan capaian tugas perkembangan anak usia dini."
	}
}

// BuildPrompt constructs the user prompt for the LLM.
func BuildPrompt(element string, achieved []string, developing []string, teacherNotes string, tone string) string {
	guide := GetElementPedagogicalGuide(element)
	toneGuide := "Gaya bahasa hangat, mendidik, dan mengapresiasi."
	if tone == "concise" {
		toneGuide = "Gaya bahasa ringkas, lugas, namun tetap hangat dan suportif."
	}

	prompt := fmt.Sprintf(`Susun narasi capaian perkembangan untuk elemen: "%s".
Pedoman Elemen: %s
Gaya Bahasa: %s

Capaian yang sudah baik / berkembang optimal:
%s

Aspek yang masih perlu stimulasi / pendampingan lanjutan:
%s
`, element, guide, toneGuide, formatList(achieved), formatList(developing))

	if teacherNotes != "" {
		prompt += fmt.Sprintf("\nCatatan observasi guru di kelas:\n\"%s\"\n", teacherNotes)
	}

	prompt += `
Instruksi Output:
- Buat narasi utuh dalam 2-4 kalimat paragraf yang mengalir rapi.
- Gunakan placeholder "[NAMA_ANANDA]".
- Berikan respon HANYA teks narasi langsung tanpa tanda kutip pembuka/penutup dan tanpa basa-basi pengantar.`

	return prompt
}

func formatList(items []string) string {
	if len(items) == 0 {
		return "- Tidak ada catatan khusus."
	}
	res := ""
	for _, it := range items {
		res += fmt.Sprintf("- %s\n", it)
	}
	return res
}

// KurmerFormalCompetencyPrompt is the system prompt for SD-SMP-SMA (Fase A-F)
// Kurikulum Merdeka subject competency achievement descriptions (Deskripsi Capaian Kompetensi).
const KurmerFormalCompetencyPrompt = `Anda adalah asisten AI pedagogis khusus untuk guru SD, SMP, dan SMA dalam implementasi Kurikulum Merdeka (Fase A sampai Fase F).
Tugas Anda adalah menyusun Deskripsi Capaian Kompetensi Mata Pelajaran untuk E-Raport yang:
1. Menggunakan bahasa Indonesia baku, objektif, formal, santun, dan konstruktif sesuai panduan penilaian Kurikulum Merdeka (Kemendikbudristek).
2. Menyebutkan penguasaan kompetensi tertinggi peserta didik terlebih dahulu, diikuti rekomendasi penguatan/bimbingan untuk Tujuan Pembelajaran yang masih perlu ditingkatkan (jika ada).
3. Menghindari kata-kata yang menjatuhkan atau memvonis seperti "gagal", "bodoh", atau "tidak mampu". Gunakan frasa pedagogis seperti "menunjukkan penguasaan yang sangat baik dalam", "menunjukkan penguasaan yang baik dalam", "perlu bimbingan lebih lanjut dalam", atau "perlu penguatan dalam".
4. Menghasilkan 2 sampai 3 kalimat padat, jelas, dan siap cetak di E-Raport (maksimal 600 karakter).
5. WAJIB menggunakan placeholder "[NAMA_SISWA]" sebagai subjek peserta didik dan dilarang mengarang angka nilai atau identitas pribadi baru.`

// BuildCompetencyPrompt constructs the scrubbed user prompt for SD-SMP-SMA subject competency descriptions.
func BuildCompetencyPrompt(
	subjectName string,
	jenjang string,
	fase string,
	scoreBand string,
	kktpStatus string,
	highestTP string,
	lowestTP string,
	masteredTPs []string,
	guidanceTPs []string,
	teacherNotes string,
) string {
	level := jenjang
	if level == "" {
		level = "SD/SMP/SMA"
	}
	phaseLabel := fase
	if phaseLabel == "" {
		phaseLabel = "Fase A-F"
	} else {
		phaseLabel = "Fase " + fase
	}

	prompt := fmt.Sprintf(`Susun Deskripsi Capaian Kompetensi E-Raport untuk mata pelajaran "%s" (%s, %s).
Kategori Capaian Nilai Akhir: %s (%s).
`, subjectName, level, phaseLabel, scoreBand, kktpStatus)

	if highestTP != "" {
		prompt += fmt.Sprintf("\nTujuan Pembelajaran dengan capaian tertinggi:\n- %s\n", highestTP)
	}
	if len(masteredTPs) > 0 {
		prompt += fmt.Sprintf("\nTujuan Pembelajaran lain yang telah dikuasai:\n%s", formatList(masteredTPs))
	}
	if lowestTP != "" && lowestTP != highestTP {
		prompt += fmt.Sprintf("\nTujuan Pembelajaran yang perlu penguatan/bimbingan:\n- %s\n", lowestTP)
	}
	if len(guidanceTPs) > 0 {
		prompt += fmt.Sprintf("\nTujuan Pembelajaran tambahan untuk pendampingan:\n%s", formatList(guidanceTPs))
	}
	if teacherNotes != "" {
		prompt += fmt.Sprintf("\nCatatan guru mata pelajaran:\n\"%s\"\n", teacherNotes)
	}

	prompt += `
Instruksi Output:
- Tulis 2 sampai 3 kalimat formal dalam Bahasa Indonesia baku.
- Mulai dengan "[NAMA_SISWA] ...".
- Berikan respon HANYA teks deskripsi langsung tanpa tanda kutip pembuka/penutup dan tanpa pengantar.`

	return prompt
}
