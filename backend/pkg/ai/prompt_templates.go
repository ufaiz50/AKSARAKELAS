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
