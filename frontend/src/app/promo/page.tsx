"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowLeft,
  BookOpenCheck,
  Camera,
  Check,
  ChevronLeft,
  ChevronRight,
  ClipboardList,
  Download,
  FileCheck2,
  FolderTree,
  GraduationCap,
  Heart,
  Loader2,
  LockKeyhole,
  Pause,
  Play,
  Printer,
  Sparkles,
  Square,
  Volume2,
  VolumeX,
} from "lucide-react";

/* -------------------------------------------------------------------------- */
/*  Tipe & data showcase                                                       */
/* -------------------------------------------------------------------------- */

type Accent = "emerald" | "indigo" | "sky" | "amber" | "rose";

type MockKind =
  | "problem"
  | "platform"
  | "watermark"
  | "narration"
  | "archive"
  | "curriculum"
  | "matrix"
  | "health"
  | "photos"
  | "print";

type Scene = {
  id: string;
  kicker: string;
  title: string;
  bullets: string[];
  narration: string;
  durationMs: number;
  accent: Accent;
  mock: MockKind;
  stat?: { value: string; label: string };
};

type ShowcaseId = "pitch" | "walkthrough";

type Showcase = {
  id: ShowcaseId;
  tabLabel: string;
  tabSub: string;
  tabIcon: string;
  eyebrow: string;
  title: string;
  audience: string;
  durationLabel: string;
  description: string;
  fileBase: string;
  scenes: Scene[];
};

const SHOWCASES: readonly Showcase[] = [
  {
    id: "pitch",
    tabLabel: "Video 1: Pitch Kepala Sekolah & Yayasan",
    tabSub: "Transformasi sekolah · 60 detik",
    tabIcon: "🎬",
    eyebrow: "VIDEO 1 · PITCH EKSEKUTIF",
    title: "Video Pitch Eksekutif",
    audience: "Untuk Kepala Sekolah & Yayasan",
    durationLabel: "60 detik · 5 scene",
    description:
      "Cerita singkat tentang mengapa rapor TK manual membuat guru kewalahan — dan bagaimana satu platform mengembalikan waktu mereka untuk anak.",
    fileBase: "Video_Promosi_Pitch_Aksara_Kelas",
    scenes: [
      {
        id: "problem",
        kicker: "SCENE 01 · MASALAH",
        title: "Rapor TK Manual",
        bullets: [
          "Ratusan indikator Kurikulum Merdeka Fase Pondasi",
          "Copy-paste Word berjam-jam setiap akhir semester",
          "Bingkai berantakan & salah ketik nama anak",
        ],
        narration:
          "Bayangkan ratusan indikator Fase Pondasi disalin satu per satu di Word. Berjam-jam terhabiskan, bingkai berantakan, dan nama anak bisa tertukar.",
        durationMs: 12_000,
        accent: "rose",
        mock: "problem",
        stat: { value: "3–4 jam", label: "per kelas" },
      },
      {
        id: "platform",
        kicker: "SCENE 02 · SOLUSI",
        title: "Satu Platform Terintegrasi",
        bullets: [
          "aksarakelas.my.id — satu ruang kerja sekolah",
          "Selaras Kurikulum Merdeka & Dapodik",
          "Dari observasi sampai cetak, tanpa tumpang tindih",
        ],
        narration:
          "Aksara Kelas menghadirkan satu ruang kerja terintegrasi di aksarakelas.my.id, selaras dengan Kurikulum Merdeka dan kebutuhan pelaporan Dapodik.",
        durationMs: 12_000,
        accent: "emerald",
        mock: "platform",
        stat: { value: "1 sistem", label: "semua kebutuhan" },
      },
      {
        id: "watermark",
        kicker: "SCENE 03 · IDENTITAS SEKOLAH",
        title: "Watermark & Sampul Resmi",
        bullets: [
          "1 watermark PNG untuk banyak kelas sekaligus",
          "Cetak Sampul & Biodata 14pt Times New Roman",
          "100% sesuai format dan identitas sekolah",
        ],
        narration:
          "Satu berkas watermark PNG dipakai untuk semua kelas. Sampul dan biodata dicetak 14 point Times New Roman, seratus persen sesuai format sekolah.",
        durationMs: 12_000,
        accent: "indigo",
        mock: "watermark",
        stat: { value: "14 pt", label: "Times New Roman" },
      },
      {
        id: "narration",
        kicker: "SCENE 04 · AI CO-PILOT",
        title: "Narasi Otomatis dalam 1 Detik",
        bullets: [
          'Kalimat "Ananda {{nilai}} {{indikator}}." otomatis',
          "AI Co-Pilot merangkai narasi per indikator",
          "Lampiran 3 foto kegiatan ber-caption rapi",
        ],
        narration:
          "Dengan AI Co-Pilot, kalimat narasi seperti Ananda valor indikator tersusun otomatis dalam satu detik, lengkap dengan tiga foto kegiatan yang diberi caption.",
        durationMs: 12_000,
        accent: "amber",
        mock: "narration",
        stat: { value: "< 1 dtk", label: "per indikator" },
      },
      {
        id: "archive",
        kicker: "SCENE 05 · KEAMANAN",
        title: "Kunci Final & Arsip Digital",
        bullets: [
          "Verifikasi kelengkapan 100% sebelum cetak",
          "Kunci rapor anti-ubah dengan jejak audit",
          "Arsip digital multi-tahun ajaran",
        ],
        narration:
          "Sebelum dicetak, kelengkapan diverifikasi seratus persen. Rapor final dikunci anti-ubah, lalu disimpan rapi dalam arsip digital lintas tahun ajaran.",
        durationMs: 12_000,
        accent: "sky",
        mock: "archive",
        stat: { value: "100%", label: "terverifikasi" },
      },
    ],
  },
  {
    id: "walkthrough",
    tabLabel: "Video 2: Demo Alur Kerja Guru TK",
    tabSub: "Interactive walkthrough · 90 detik",
    tabIcon: "🖥️",
    eyebrow: "VIDEO 2 · INTERACTIVE FEATURE WALKTHROUGH",
    title: "Demo Alur Kerja Guru Wali Kelas",
    audience: "Untuk Guru TK / PAUD & Operator",
    durationLabel: "90 detik · 5 scene",
    description:
      "Lihat tampilan kerja sesungguhnya: impor kurikulum, matriks penilaian keyboard, kesehatan fisik, foto kegiatan, sampai cetak PDF rapor lengkap.",
    fileBase: "Video_Promosi_Demo_Guru_Aksara_Kelas",
    scenes: [
      {
        id: "curriculum",
        kicker: "SCENE 01 · KURIKULUM",
        title: "Import Kurikulum 3-Level",
        bullets: [
          "Pohon Elemen → Sub-Elemen → Indikator",
          "NABP, Jati Diri, STEAM, MULOK, PAI",
          "Bahasa Inggris / Jawa / Arab & Ekstrakurikuler",
        ],
        narration:
          "Impor kurikulum tiga level tanpa rumit. Elemen, sub-elemen, hingga indikator tersusun otomatis, termasuk NABP, Jati Diri, STEAM, Muatan Lokal, PAI, dan ekstrakurikuler.",
        durationMs: 18_000,
        accent: "emerald",
        mock: "curriculum",
        stat: { value: "3 level", label: "sekali impor" },
      },
      {
        id: "matrix",
        kicker: "SCENE 02 · PENILAIAN",
        title: "Matriks Penilaian Cepat",
        bullets: [
          "15–20 siswa dinilai secepat kilat",
          "Keyboard 1=BB · 2=MB · 3=BSH · 4=BSB",
          "Autosave: Tersimpan · Menyimpan... · Gagal",
        ],
        narration:
          "Di matriks penilaian, satu tombol cukup. Tekan 1 untuk BB, 2 untuk MB, 3 untuk BSH, 4 untuk BSB. Nilai langsung tersimpan otomatis untuk belasan siswa.",
        durationMs: 18_000,
        accent: "indigo",
        mock: "matrix",
        stat: { value: "1 tombol", label: "per nilai" },
      },
      {
        id: "health",
        kicker: "SCENE 03 · KESEHATAN",
        title: "Matriks Kesehatan Fisik 13 Baris",
        bullets: [
          'Tombol "✓ Set Semua Baik" sekali klik',
          "Berat Badan, Tinggi Badan, Lingkar Kepala",
          "Header sticky, nyaman di laptop 13 inci",
        ],
        narration:
          "Tabel kesehatan fisik thirteen baris lengkap dengan berat badan, tinggi badan, dan lingkar kepala. Klik Set Semua Baik, selesai dalam sekejap.",
        durationMs: 18_000,
        accent: "sky",
        mock: "health",
        stat: { value: "13 baris", label: "1 klik" },
      },
      {
        id: "photos",
        kicker: "SCENE 04 · DOKUMENTASI",
        title: "Foto Bukti Kegiatan",
        bullets: [
          "Kompresi WebP otomatis di browser (<800KB)",
          "Caption per foto, rasio 4:3 / 16:9",
          "Klik foto untuk perbesar dengan lightbox",
        ],
        narration:
          "Unggah foto kegiatan anak. Foto dikompres otomatis menjadi WebP di bawah delapan ratus kilobyte, diberi caption, lalu bisa diperbesar dengan lightbox.",
        durationMs: 18_000,
        accent: "amber",
        mock: "photos",
        stat: { value: "< 800 KB", label: "per foto" },
      },
      {
        id: "print",
        kicker: "SCENE 05 · CETAK",
        title: "Catatan Wali Kelas & PDF A4",
        bullets: [
          "Kotak Refleksi Orang Tua siap tulis tangan",
          "Tanda tangan bertingkat yang rapi",
          "Cetak PDF A4 dengan page-break presisi",
        ],
        narration:
          "Terakhir, catatan wali kelas dan kotak refleksi orang tua siap ditulis tangan. Tanda tangan bertingkat rapi, lalu rapor lengkap dicetak dalam format A4.",
        durationMs: 18_000,
        accent: "rose",
        mock: "print",
        stat: { value: "A4", label: "siap cetak" },
      },
    ],
  },
] as const;

/* -------------------------------------------------------------------------- */
/*  Gaya & utilitas kanvas                                                     */
/* -------------------------------------------------------------------------- */

const ACCENT_STYLE: Record<Accent, { chip: string; dot: string; bar: string; glow: string; textLight: string }> = {
  emerald: {
    chip: "bg-emerald-50 text-emerald-700 ring-emerald-200",
    dot: "bg-emerald-400",
    bar: "bg-emerald-400",
    glow: "from-emerald-500/25",
    textLight: "text-emerald-300",
  },
  indigo: {
    chip: "bg-indigo-50 text-indigo-700 ring-indigo-200",
    dot: "bg-indigo-400",
    bar: "bg-indigo-400",
    glow: "from-indigo-500/25",
    textLight: "text-indigo-300",
  },
  sky: {
    chip: "bg-sky-50 text-sky-700 ring-sky-200",
    dot: "bg-sky-400",
    bar: "bg-sky-400",
    glow: "from-sky-500/25",
    textLight: "text-sky-300",
  },
  amber: {
    chip: "bg-amber-50 text-amber-700 ring-amber-200",
    dot: "bg-amber-400",
    bar: "bg-amber-400",
    glow: "from-amber-500/25",
    textLight: "text-amber-300",
  },
  rose: {
    chip: "bg-rose-50 text-rose-700 ring-rose-200",
    dot: "bg-rose-400",
    bar: "bg-rose-400",
    glow: "from-rose-500/25",
    textLight: "text-rose-300",
  },
};

const CANVAS_ACCENT: Record<Accent, { primary: string; soft: string }> = {
  emerald: { primary: "#6ee7b7", soft: "#064e3b" },
  indigo: { primary: "#a5b4fc", soft: "#312e81" },
  sky: { primary: "#7dd3fc", soft: "#0c4a6e" },
  amber: { primary: "#fcd34d", soft: "#78350f" },
  rose: { primary: "#fda4af", soft: "#881337" },
};

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  width: number,
  height: number,
  radius: number,
): void {
  ctx.beginPath();
  ctx.moveTo(x + radius, y);
  ctx.arcTo(x + width, y, x + width, y + height, radius);
  ctx.arcTo(x + width, y + height, x, y + height, radius);
  ctx.arcTo(x, y + height, x, y, radius);
  ctx.arcTo(x, y, x + width, y, radius);
  ctx.closePath();
}

function wrapCanvasText(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
  maxLines: number,
): string[] {
  const words = text.split(" ");
  const lines: string[] = [];
  let current = "";
  for (const word of words) {
    const candidate = current ? `${current} ${word}` : word;
    if (ctx.measureText(candidate).width > maxWidth && current) {
      lines.push(current);
      current = word;
      if (lines.length === maxLines - 1) break;
    } else {
      current = candidate;
    }
  }
  if (current && lines.length < maxLines) lines.push(current);
  return lines;
}

function shrinkFont(ctx: CanvasRenderingContext2D, text: string, maxWidth: number, start: number, min: number): number {
  let size = start;
  ctx.font = `500 ${size}px system-ui, sans-serif`;
  while (ctx.measureText(text).width > maxWidth && size > min) {
    size -= 2;
    ctx.font = `500 ${size}px system-ui, sans-serif`;
  }
  return size;
}

function drawSceneFrame(
  ctx: CanvasRenderingContext2D,
  showcase: Showcase,
  scene: Scene,
  sceneProgress: number,
  globalProgress: number,
): void {
  const W = 1920;
  const H = 1080;
  const accent = CANVAS_ACCENT[scene.accent];

  // Latar belakang sinematik.
  const bg = ctx.createLinearGradient(0, 0, W, H);
  bg.addColorStop(0, "#07111f");
  bg.addColorStop(0.55, "#0e2038");
  bg.addColorStop(1, accent.soft);
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, W, H);

  ctx.save();
  ctx.globalAlpha = 0.16;
  ctx.fillStyle = accent.primary;
  ctx.beginPath();
  ctx.arc(1700, 120, 420, 0, Math.PI * 2);
  ctx.fill();
  ctx.beginPath();
  ctx.arc(240, 1020, 320, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();

  // Branding.
  ctx.fillStyle = "#ffffff";
  ctx.font = "700 34px system-ui, sans-serif";
  ctx.fillText("Aksara Kelas", 96, 104);
  ctx.fillStyle = "rgba(226,232,240,0.72)";
  ctx.font = "400 22px system-ui, sans-serif";
  ctx.fillText("aksarakelas.my.id  ·  LMS & E-Raport SD–SMA", 96, 142);

  // Chip nomor scene.
  ctx.fillStyle = "rgba(255,255,255,0.08)";
  roundRect(ctx, 1500, 72, 324, 62, 31);
  ctx.fill();
  ctx.strokeStyle = "rgba(255,255,255,0.18)";
  ctx.lineWidth = 2;
  ctx.stroke();
  ctx.fillStyle = accent.primary;
  ctx.font = "700 25px system-ui, sans-serif";
  const sceneNo = showcase.scenes.findIndex((item) => item.id === scene.id) + 1;
  ctx.fillText(
    `SCENE ${String(sceneNo).padStart(2, "0")} / ${String(showcase.scenes.length).padStart(2, "0")}`,
    1534,
    112,
  );

  // Kicker + judul.
  ctx.fillStyle = accent.primary;
  ctx.font = "700 27px system-ui, sans-serif";
  ctx.fillText(scene.kicker, 96, 250);
  ctx.fillStyle = "#ffffff";
  ctx.font = "700 74px system-ui, sans-serif";
  const titleLines = wrapCanvasText(ctx, scene.title, 900, 3);
  titleLines.forEach((line, i) => ctx.fillText(line, 96, 352 + i * 88));

  // Bullet poin.
  const bulletStart = 352 + titleLines.length * 88 + 52;
  ctx.font = "400 33px system-ui, sans-serif";
  scene.bullets.forEach((bullet, i) => {
    const y = bulletStart + i * 62;
    ctx.fillStyle = accent.primary;
    ctx.beginPath();
    ctx.arc(110, y - 11, 8, 0, Math.PI * 2);
    ctx.fill();
    ctx.fillStyle = "rgba(241,245,249,0.92)";
    ctx.fillText(bullet, 140, y);
  });

  // Statistik ringkas.
  if (scene.stat) {
    const statY = 898;
    ctx.fillStyle = "rgba(255,255,255,0.07)";
    roundRect(ctx, 96, statY - 46, 430, 82, 24);
    ctx.fill();
    ctx.fillStyle = accent.primary;
    ctx.font = "700 38px system-ui, sans-serif";
    ctx.fillText(scene.stat.value, 124, statY + 2);
    ctx.fillStyle = "rgba(226,232,240,0.72)";
    ctx.font = "400 24px system-ui, sans-serif";
    ctx.fillText(scene.stat.label, 124 + ctx.measureText(scene.stat.value).width + 24, statY);
  }

  // Kartu pratinjau UI di kanan.
  const cardX = 1080;
  const cardY = 250;
  const cardW = 744;
  const cardH = 610;
  ctx.fillStyle = "rgba(255,255,255,0.06)";
  roundRect(ctx, cardX, cardY, cardW, cardH, 32);
  ctx.fill();
  ctx.strokeStyle = "rgba(255,255,255,0.16)";
  ctx.lineWidth = 2;
  ctx.stroke();

  ctx.fillStyle = "rgba(255,255,255,0.08)";
  roundRect(ctx, cardX + 32, cardY + 32, cardW - 64, 62, 18);
  ctx.fill();
  ctx.fillStyle = "rgba(255,255,255,0.55)";
  ctx.font = "600 25px system-ui, sans-serif";
  ctx.fillText("PRATINJAU ANTARMUKA  ·  " + scene.mock.toUpperCase(), cardX + 56, cardY + 72);

  const rowCount = 6;
  for (let i = 0; i < rowCount; i += 1) {
    const rowY = cardY + 132 + i * 72;
    ctx.fillStyle = i % 2 === 0 ? "rgba(255,255,255,0.07)" : "rgba(255,255,255,0.04)";
    roundRect(ctx, cardX + 32, rowY, cardW - 64, 56, 14);
    ctx.fill();
    ctx.fillStyle = "rgba(255,255,255,0.32)";
    roundRect(ctx, cardX + 52, rowY + 18, 40 + ((i * 37) % 90), 20, 10);
    ctx.fill();
    ctx.fillStyle = accent.primary;
    ctx.globalAlpha = 0.85;
    roundRect(ctx, cardX + cardW - 220, rowY + 16, 150, 24, 12);
    ctx.fill();
    ctx.globalAlpha = 1;
  }

  // Narasi dalam pita bawah.
  const quote = `“${scene.narration}”`;
  ctx.fillStyle = "rgba(2,6,23,0.42)";
  roundRect(ctx, 96, 928, 1728, 76, 24);
  ctx.fill();
  const narrationSize = shrinkFont(ctx, quote, 1640, 27, 18);
  ctx.font = `italic 500 ${narrationSize}px system-ui, sans-serif`;
  ctx.fillStyle = "rgba(241,245,249,0.9)";
  ctx.fillText(quote, 132, 976);

  // Progress global.
  ctx.fillStyle = "rgba(255,255,255,0.14)";
  roundRect(ctx, 96, 1044, 1728, 8, 4);
  ctx.fill();
  ctx.fillStyle = accent.primary;
  roundRect(ctx, 96, 1044, Math.max(8, 1728 * globalProgress), 8, 4);
  ctx.fill();

  // Transisi halus di awal/akhir scene.
  const fade = Math.max(0, Math.min(1, sceneProgress * 9, (1 - sceneProgress) * 9));
  if (fade < 1) {
    ctx.fillStyle = `rgba(2,6,23,${(1 - fade) * 0.85})`;
    ctx.fillRect(0, 0, W, H);
  }
}

/* -------------------------------------------------------------------------- */
/*  Pratinjau antarmuka per scene                                              */
/* -------------------------------------------------------------------------- */

function MockPreview({ kind }: { kind: MockKind }): React.ReactNode {
  const lineWidths = ["w-4/5", "w-3/5", "w-11/12", "w-2/3", "w-3/4"];

  if (kind === "problem") {
    return (
      <div className="relative h-full overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200 sm:p-4">
        <div className="mb-3 flex items-center gap-1.5 border-b border-slate-100 pb-2">
          <span className="size-2 rounded-full bg-rose-300" />
          <span className="size-2 rounded-full bg-amber-300" />
          <span className="size-2 rounded-full bg-emerald-300" />
          <span className="ml-2 truncate text-[9px] font-medium text-slate-400">Rapor_Kelas_B_v7_FINAL.docx</span>
        </div>
        <div className="space-y-2.5">
          {lineWidths.map((width, i) => (
            <div key={i} className={`h-2 rounded-full bg-slate-100 ${width}`} />
          ))}
          <div className="mt-4 grid grid-cols-3 gap-1.5">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-8 rounded-lg border border-dashed border-rose-200 bg-rose-50/60" />
            ))}
          </div>
        </div>
        <div className="absolute right-2 top-10 -rotate-6 rounded-lg bg-rose-50 px-2 py-1 text-[9px] font-bold text-rose-600 ring-1 ring-rose-200">
          Salah ketik!
        </div>
        <div className="absolute bottom-3 left-3 rounded-lg bg-amber-50 px-2 py-1 text-[9px] font-bold text-amber-700 ring-1 ring-amber-200">
          + 4 jam...
        </div>
      </div>
    );
  }

  if (kind === "platform") {
    return (
      <div className="flex h-full overflow-hidden rounded-2xl bg-white shadow-xl ring-1 ring-slate-200">
        <div className="hidden w-1/4 flex-col gap-1.5 bg-indigo-900 p-2.5 sm:flex">
          <div className="mb-2 h-3 w-3/4 rounded bg-white/30" />
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-2.5 w-full rounded bg-white/15" />
          ))}
        </div>
        <div className="flex-1 bg-slate-50 p-3">
          <div className="mb-2 flex items-center gap-1.5">
            <FileCheck2 className="size-3.5 text-emerald-600" />
            <span className="text-[9px] font-bold text-slate-700">Dashboard sekolah</span>
          </div>
          <div className="grid grid-cols-2 gap-1.5">
            {["24 siswa", "78% nilai", "12 indikator", "100% siap"].map((label) => (
              <div key={label} className="rounded-lg bg-white p-2 ring-1 ring-slate-100">
                <p className="text-[8px] text-slate-400">{label.split(" ")[1] ?? "Data"}</p>
                <p className="text-[11px] font-bold text-slate-800">{label.split(" ")[0]}</p>
              </div>
            ))}
          </div>
          <div className="mt-2 space-y-1.5">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-2.5 rounded-full bg-slate-200/80" style={{ width: `${90 - i * 14}%` }} />
            ))}
          </div>
          <div className="mt-2 inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-1 text-[8px] font-bold text-emerald-700 ring-1 ring-emerald-200">
            <Check className="size-2.5" /> Tersinkron Dapodik
          </div>
        </div>
      </div>
    );
  }

  if (kind === "watermark") {
    return (
      <div className="relative flex h-full items-center justify-center overflow-hidden rounded-2xl bg-slate-100 p-4 shadow-xl ring-1 ring-slate-200">
        <div className="relative h-full w-2/3 rounded-lg bg-white px-4 py-5 shadow-md ring-1 ring-slate-200">
          <div className="mx-auto mb-3 h-10 w-10 rounded-full border-2 border-indigo-200" />
          <div className="mx-auto mb-1 h-2 w-2/3 rounded-full bg-slate-200" />
          <div className="mx-auto mb-4 h-2 w-1/2 rounded-full bg-slate-200" />
          <div className="space-y-2">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="h-1.5 rounded-full bg-slate-100" style={{ width: `${96 - i * 9}%` }} />
            ))}
          </div>
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="rotate-[-18deg] rounded-full border-2 border-indigo-300/70 px-4 py-2 text-[10px] font-black uppercase tracking-widest text-indigo-300/80">
              TK Tunas Harapan
            </div>
          </div>
        </div>
        <div className="absolute bottom-3 right-3 rounded-lg bg-white px-2 py-1 text-[9px] font-semibold text-slate-500 shadow ring-1 ring-slate-200">
          14pt · Times New Roman
        </div>
      </div>
    );
  }

  if (kind === "narration") {
    return (
      <div className="flex h-full flex-col gap-2.5 overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200 sm:p-4">
        <div className="flex items-center gap-1.5 text-[9px] font-bold text-amber-700">
          <Sparkles className="size-3.5" /> AI Co-Pilot · Narasi otomatis
        </div>
        <div className="rounded-xl bg-amber-50 p-3 text-[10px] leading-relaxed text-amber-900 ring-1 ring-amber-100">
          Ananda <span className="rounded bg-white px-1 font-bold text-amber-700 ring-1 ring-amber-200">BSB</span>{" "}
          <span className="rounded bg-white px-1 font-bold text-amber-700 ring-1 ring-amber-200">mengenal huruf hijaiyah</span> dengan percaya diri.
        </div>
        <div className="grid grid-cols-3 gap-1.5">
          {["🌱", "🎨", "🏃"].map((emoji, i) => (
            <div key={emoji} className="overflow-hidden rounded-lg bg-slate-50 ring-1 ring-slate-200">
              <div className="flex h-10 items-center justify-center bg-gradient-to-br from-emerald-100 to-sky-100 text-lg">{emoji}</div>
              <p className="truncate px-1 py-1 text-[7px] text-slate-500">Kegiatan {i + 1}</p>
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (kind === "archive") {
    return (
      <div className="flex h-full flex-col gap-2 overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200 sm:p-4">
        <div className="flex items-center gap-1.5 text-[9px] font-bold text-sky-700">
          <LockKeyhole className="size-3.5" /> Rapor final terkunci
        </div>
        {[
          { year: "2024/2025", status: "Arsip" },
          { year: "2025/2026", status: "Aktif" },
          { year: "2026/2027", status: "Kosong" },
        ].map((item) => (
          <div key={item.year} className="flex items-center gap-2 rounded-xl bg-slate-50 p-2 ring-1 ring-slate-100">
            <div className="flex size-7 items-center justify-center rounded-lg bg-sky-50 text-sky-700 ring-1 ring-sky-100">
              <BookOpenCheck className="size-3.5" />
            </div>
            <span className="text-[10px] font-semibold text-slate-700">{item.year}</span>
            <span className="ml-auto rounded-full bg-white px-2 py-0.5 text-[8px] font-bold text-slate-500 ring-1 ring-slate-200">{item.status}</span>
          </div>
        ))}
        <div className="mt-auto flex items-center gap-1.5 rounded-lg bg-emerald-50 px-2 py-1.5 text-[8px] font-bold text-emerald-700 ring-1 ring-emerald-200">
          <Check className="size-2.5" /> 100% lengkap & anti-ubah
        </div>
      </div>
    );
  }

  if (kind === "curriculum") {
    return (
      <div className="flex h-full flex-col gap-1.5 overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200 sm:p-4">
        <div className="flex items-center gap-1.5 text-[9px] font-bold text-emerald-700">
          <FolderTree className="size-3.5" /> Pohon Kurikulum Merdeka
        </div>
        {[
          { label: "Elemen · NABP", depth: 0 },
          { label: "Sub-Elemen · Nilai Agama", depth: 1 },
          { label: "Indikator · Doa harian", depth: 2 },
          { label: "Elemen · Jati Diri & STEAM", depth: 0 },
          { label: "MULOK · Inggris / Jawa / Arab", depth: 1 },
        ].map((node) => (
          <div
            key={node.label}
            className="flex items-center gap-1.5 rounded-lg bg-slate-50 px-2 py-1.5 ring-1 ring-slate-100"
            style={{ marginLeft: node.depth * 12 }}
          >
            <span className={`size-1.5 rounded-full ${node.depth === 0 ? "bg-emerald-500" : node.depth === 1 ? "bg-indigo-400" : "bg-slate-300"}`} />
            <span className="truncate text-[9px] font-medium text-slate-600">{node.label}</span>
          </div>
        ))}
      </div>
    );
  }

  if (kind === "matrix") {
    const names = ["Aisyah", "Rafi", "Nadia", "Bima"];
    return (
      <div className="flex h-full flex-col overflow-hidden rounded-2xl bg-white shadow-xl ring-1 ring-slate-200">
        <div className="flex items-center gap-1.5 border-b border-slate-100 px-3 py-2 text-[9px] font-bold text-indigo-700">
          <ClipboardList className="size-3.5" /> Matriks Penilaian · Kelas B
        </div>
        <div className="grid grid-cols-[1.3fr_repeat(4,1fr)] gap-1 bg-slate-50 px-2 py-1 text-center text-[7px] font-bold text-slate-400">
          <span className="text-left">Siswa</span>
          <span>BB</span><span>MB</span><span>BSH</span><span>BSB</span>
        </div>
        <div className="flex-1 divide-y divide-slate-100 px-2">
          {names.map((name, row) => (
            <div key={name} className="grid grid-cols-[1.3fr_repeat(4,1fr)] items-center gap-1 py-1.5 text-center">
              <span className="truncate text-left text-[9px] font-medium text-slate-700">{name}</span>
              {["1", "2", "3", "4"].map((key, col) => (
                <span
                  key={key}
                  className={`mx-auto flex size-4 items-center justify-center rounded text-[8px] font-bold ${
                    col === (row % 4)
                      ? "bg-indigo-600 text-white"
                      : "bg-slate-100 text-slate-400"
                  }`}
                >
                  {key}
                </span>
              ))}
            </div>
          ))}
        </div>
        <div className="flex items-center gap-1.5 border-t border-slate-100 px-3 py-1.5 text-[8px] font-semibold text-emerald-700">
          <span className="size-1.5 rounded-full bg-emerald-500" /> Tersimpan otomatis
        </div>
      </div>
    );
  }

  if (kind === "health") {
    return (
      <div className="flex h-full flex-col overflow-hidden rounded-2xl bg-white shadow-xl ring-1 ring-slate-200">
        <div className="flex items-center gap-1.5 border-b border-slate-100 px-3 py-2 text-[9px] font-bold text-sky-700">
          <Heart className="size-3.5" /> Kesehatan Fisik · 13 baris
        </div>
        <div className="flex justify-end px-3 py-1.5">
          <span className="rounded-lg bg-sky-50 px-2 py-1 text-[8px] font-bold text-sky-700 ring-1 ring-sky-200">✓ Set Semua Baik</span>
        </div>
        <div className="grid grid-cols-[1fr_repeat(3,0.6fr)] gap-1 bg-slate-50 px-3 py-1 text-center text-[7px] font-bold text-slate-400">
          <span className="text-left">Nama</span><span>BB</span><span>TB</span><span>LK</span>
        </div>
        <div className="flex-1 divide-y divide-slate-100 overflow-hidden px-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="grid grid-cols-[1fr_repeat(3,0.6fr)] items-center gap-1 py-1 text-center text-[8px] text-slate-500">
              <span className="truncate text-left font-medium text-slate-700">Ananda {i + 1}</span>
              <span> Baik </span><span> Baik </span><span> Baik </span>
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (kind === "photos") {
    return (
      <div className="relative h-full overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200">
        <div className="mb-2 flex items-center gap-1.5 text-[9px] font-bold text-amber-700">
          <Camera className="size-3.5" /> Foto Kegiatan · WebP otomatis
        </div>
        <div className="grid grid-cols-3 gap-1.5">
          {["🌱", "🎨", "🏃"].map((emoji) => (
            <div key={emoji} className="aspect-[4/3] overflow-hidden rounded-lg bg-gradient-to-br from-emerald-100 to-sky-100 ring-1 ring-slate-200">
              <div className="flex h-full items-center justify-center text-2xl">{emoji}</div>
            </div>
          ))}
        </div>
        <div className="mt-2 space-y-1">
          <div className="h-1.5 w-3/4 rounded-full bg-slate-100" />
          <div className="h-1.5 w-1/2 rounded-full bg-slate-100" />
        </div>
        <div className="absolute bottom-3 right-3 flex size-8 items-center justify-center rounded-full bg-white/90 text-slate-700 shadow-lg ring-1 ring-slate-200 backdrop-blur">
          <span className="text-sm">🔍</span>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full gap-2 overflow-hidden rounded-2xl bg-white p-3 shadow-xl ring-1 ring-slate-200">
      <div className="flex w-2/3 flex-col gap-2 rounded-xl bg-slate-50 p-3 ring-1 ring-slate-100">
        <div className="flex items-center gap-1.5 text-[9px] font-bold text-rose-700">
          <Printer className="size-3.5" /> Rapor A4
        </div>
        <div className="space-y-1.5">
          {[0, 1, 2, 3, 4].map((i) => (
            <div key={i} className="h-1.5 rounded-full bg-slate-200" style={{ width: `${94 - i * 8}%` }} />
          ))}
        </div>
        <div className="mt-auto rounded-lg border border-dashed border-slate-300 bg-white p-2 text-[8px] text-slate-400">
          Refleksi Orang Tua
        </div>
      </div>
      <div className="flex w-1/3 flex-col justify-end gap-3 pb-2">
        {["Wali Kelas", "Kepala Sekolah"].map((label) => (
          <div key={label} className="text-center">
            <div className="mx-auto h-5 w-16 rounded-b border-b border-slate-300" />
            <p className="mt-1 text-[7px] font-semibold text-slate-500">{label}</p>
          </div>
        ))}
      </div>
    </div>
  );
}

/* -------------------------------------------------------------------------- */
/*  Panggung slide interaktif                                                  */
/* -------------------------------------------------------------------------- */

function SceneStage({
  showcase,
  scene,
  progress,
  playing,
}: {
  showcase: Showcase;
  scene: Scene;
  progress: number;
  playing: boolean;
}): React.ReactNode {
  const style = ACCENT_STYLE[scene.accent];
  const sceneNo = showcase.scenes.findIndex((item) => item.id === scene.id) + 1;

  return (
    <div className="absolute inset-0 overflow-hidden bg-[#0b1729] text-white">
      <div className={`pointer-events-none absolute -right-24 -top-24 size-72 rounded-full bg-gradient-to-br ${style.glow} to-transparent blur-3xl`} />
      <div className="pointer-events-none absolute -bottom-24 -left-16 size-64 rounded-full bg-gradient-to-tr from-white/5 to-transparent blur-3xl" />

      <div className="relative flex h-full flex-col p-3 sm:p-6 md:p-8">
        {/* Header panggung */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="flex size-6 items-center justify-center rounded-lg bg-emerald-700 text-white sm:size-8">
              <GraduationCap className="size-3.5 sm:size-4" />
            </span>
            <div className="leading-tight">
              <p className="text-[10px] font-bold sm:text-sm">Aksara Kelas</p>
              <p className="hidden text-[8px] text-slate-400 sm:block">aksarakelas.my.id · SD–SMA</p>
            </div>
          </div>
          <span className={`rounded-full px-2 py-1 text-[8px] font-bold ring-1 sm:text-[10px] ${style.chip}`}>
            SCENE {String(sceneNo).padStart(2, "0")} / {String(showcase.scenes.length).padStart(2, "0")}
          </span>
        </div>

        {/* Konten utama */}
        <div className="flex min-h-0 flex-1 items-center gap-3 pt-3 sm:gap-6 sm:pt-5">
          <div className="min-w-0 flex-1">
            <p className={`mb-1.5 text-[8px] font-bold uppercase tracking-widest sm:text-[11px] ${style.textLight}`}>
              {scene.kicker}
            </p>
            <h2 className="text-lg font-bold leading-tight tracking-tight sm:text-2xl md:text-[2rem]">{scene.title}</h2>
            <div className="mt-2.5 space-y-1.5 sm:mt-4 sm:space-y-2.5">
              {scene.bullets.map((bullet) => (
                <div key={bullet} className="flex items-start gap-1.5 sm:gap-2">
                  <span className={`mt-1 size-1.5 shrink-0 rounded-full sm:size-2 ${style.dot}`} />
                  <p className="text-[9px] leading-snug text-slate-200 sm:text-[12px] md:text-sm">{bullet}</p>
                </div>
              ))}
            </div>
            {scene.stat && (
              <div className="mt-3 inline-flex items-baseline gap-1.5 rounded-full bg-white/10 px-2.5 py-1 ring-1 ring-white/15 sm:mt-5">
                <span className={`text-[10px] font-black sm:text-sm ${style.textLight}`}>{scene.stat.value}</span>
                <span className="text-[8px] text-slate-300 sm:text-[10px]">{scene.stat.label}</span>
              </div>
            )}
          </div>
          <div className="hidden h-[78%] w-[42%] shrink-0 sm:block">
            <MockPreview kind={scene.mock} />
          </div>
        </div>

        {/* Narasi + progress */}
        <div className="mt-2 rounded-xl bg-black/25 px-2.5 py-1.5 ring-1 ring-white/10 sm:px-3 sm:py-2">
          <p className="line-clamp-2 text-[8px] italic leading-snug text-slate-300 sm:text-[10px]">“{scene.narration}”</p>
        </div>
        <div className="mt-2 h-1 overflow-hidden rounded-full bg-white/15 sm:h-1.5">
          <div
            className={`h-full rounded-full transition-[width] duration-100 ease-linear ${style.bar}`}
            style={{ width: `${Math.max(0, Math.min(100, progress * 100))}%` }}
          />
        </div>
        {playing && (
          <span className="sr-only" aria-live="polite">Sedang memutar {scene.title}</span>
        )}
      </div>
    </div>
  );
}

/* -------------------------------------------------------------------------- */
/*  Halaman                                                                    */
/* -------------------------------------------------------------------------- */

export default function PromoPage(): React.ReactNode {
  const [activeId, setActiveId] = useState<ShowcaseId>("pitch");
  const [sceneIndex, setSceneIndex] = useState(0);
  const [isPlaying, setIsPlaying] = useState(false);
  const [voiceEnabled, setVoiceEnabled] = useState(true);
  const [elapsedMs, setElapsedMs] = useState(0);
  const [isExporting, setIsExporting] = useState(false);
  const [exportProgress, setExportProgress] = useState(0);
  const [exportSceneLabel, setExportSceneLabel] = useState("");
  const [exportMessage, setExportMessage] = useState("");

  const elapsedRef = useRef(0);
  const voiceEnabledRef = useRef(voiceEnabled);
  const exportRafRef = useRef<number | null>(null);
  const stopExportRef = useRef(false);

  const showcase = useMemo(() => SHOWCASES.find((item) => item.id === activeId) ?? SHOWCASES[0], [activeId]);
  const scene = showcase.scenes[Math.min(sceneIndex, showcase.scenes.length - 1)] ?? showcase.scenes[0];
  const totalDurationMs = useMemo(() => showcase.scenes.reduce((sum, item) => sum + item.durationMs, 0), [showcase]);

  useEffect(() => {
    voiceEnabledRef.current = voiceEnabled;
  }, [voiceEnabled]);

  useEffect(() => {
    elapsedRef.current = 0;
    setElapsedMs(0);
  }, [sceneIndex, activeId]);

  // Timer pratinjau.
  useEffect(() => {
    if (!isPlaying || isExporting) return;
    const timer = window.setInterval(() => {
      elapsedRef.current += 100;
      if (elapsedRef.current >= scene.durationMs) {
        if (sceneIndex < showcase.scenes.length - 1) {
          setSceneIndex((index) => index + 1);
        } else {
          elapsedRef.current = scene.durationMs;
          setElapsedMs(scene.durationMs);
          setIsPlaying(false);
        }
      } else {
        setElapsedMs(elapsedRef.current);
      }
    }, 100);
    return () => window.clearInterval(timer);
  }, [isPlaying, isExporting, scene.durationMs, sceneIndex, showcase.scenes.length]);

  const speak = useCallback((text: string) => {
    if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
    window.speechSynthesis.cancel();
    const utterance = new SpeechSynthesisUtterance(text);
    utterance.lang = "id-ID";
    utterance.rate = 0.98;
    utterance.pitch = 1.02;
    utterance.volume = 1;
    window.speechSynthesis.speak(utterance);
  }, []);

  // Voice-over pratinjau (saat render, narasi diucapkan oleh loop render).
  useEffect(() => {
    if (!voiceEnabled || !isPlaying || isExporting) {
      if (typeof window !== "undefined") window.speechSynthesis?.cancel();
      return;
    }
    speak(scene.narration);
    return () => {
      if (typeof window !== "undefined") window.speechSynthesis?.cancel();
    };
  }, [voiceEnabled, isPlaying, isExporting, scene.narration, speak]);

  // Bersihkan audio & animasi saat komponen dilepas.
  useEffect(() => () => {
    if (exportRafRef.current !== null) cancelAnimationFrame(exportRafRef.current);
    if (typeof window !== "undefined") window.speechSynthesis?.cancel();
  }, []);

  const handlePlayPause = useCallback(() => {
    if (isPlaying) {
      setIsPlaying(false);
      return;
    }
    if (elapsedRef.current >= scene.durationMs) {
      elapsedRef.current = 0;
      setElapsedMs(0);
    }
    setIsPlaying(true);
  }, [isPlaying, scene.durationMs]);

  const selectShowcase = useCallback((id: ShowcaseId) => {
    setActiveId(id);
    setSceneIndex(0);
    setIsPlaying(false);
    setExportMessage("");
    setExportProgress(0);
  }, []);

  const goToScene = useCallback((index: number) => {
    setSceneIndex(Math.max(0, Math.min(index, showcase.scenes.length - 1)));
  }, [showcase.scenes.length]);

  // Pintasan keyboard: ← / → untuk scene, Spasi untuk play-pause saat fokus di body.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) return;
      if (event.key === "ArrowLeft") {
        event.preventDefault();
        setSceneIndex((index) => Math.max(0, index - 1));
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        setSceneIndex((index) => Math.min(showcase.scenes.length - 1, index + 1));
      } else if (event.key === " " && target === document.body) {
        event.preventDefault();
        setIsPlaying((playing) => !playing);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [showcase.scenes.length]);

  /** Render 1920x1080 canvas -> MediaRecorder -> unduh file .webm. */
  const handleExport = useCallback(async () => {
    if (isExporting) return;
    if (
      typeof MediaRecorder === "undefined" ||
      typeof HTMLCanvasElement === "undefined" ||
      !HTMLCanvasElement.prototype.captureStream
    ) {
      setExportMessage("Browser belum mendukung perekaman. Silakan pakai Chrome atau Edge versi terbaru.");
      return;
    }

    setExportMessage("Menyiapkan kanvas Full HD dan audio...");
    setExportProgress(0);
    setExportSceneLabel("Menyiapkan...");
    setIsExporting(true);
    stopExportRef.current = false;

    const canvas = document.createElement("canvas");
    canvas.width = 1920;
    canvas.height = 1080;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      setExportMessage("Kanvas tidak tersedia di browser ini.");
      setIsExporting(false);
      return;
    }

    const canvasStream = canvas.captureStream(30);
    let audioCtx: AudioContext | null = null;
    try {
      audioCtx = new AudioContext();
      const destination = audioCtx.createMediaStreamDestination();
      const master = audioCtx.createGain();
      master.gain.value = 0.32;
      master.connect(destination);

      const startAt = audioCtx.currentTime + 0.05;
      const chords: readonly (readonly number[])[] = [
        [261.63, 329.63, 392.0],
        [293.66, 349.23, 440.0],
        [220.0, 277.18, 329.63],
        [246.94, 311.13, 392.0],
        [261.63, 329.63, 392.0],
      ];
      const segmentSec = totalDurationMs / 1000 / chords.length;
      chords.forEach((notes, chordIndex) => {
        notes.forEach((frequency) => {
          const oscillator = audioCtx?.createOscillator();
          const gain = audioCtx?.createGain();
          if (!oscillator || !gain) return;
          oscillator.type = "sine";
          oscillator.frequency.value = frequency;
          const t = startAt + chordIndex * segmentSec;
          gain.gain.setValueAtTime(0.0001, t);
          gain.gain.exponentialRampToValueAtTime(0.075, t + 0.9);
          gain.gain.exponentialRampToValueAtTime(0.0001, t + Math.max(1.2, segmentSec - 0.2));
          oscillator.connect(gain);
          gain.connect(master);
          oscillator.start(t);
          oscillator.stop(t + segmentSec);
        });
      });

      // Bel lembut di setiap pergantian scene.
      showcase.scenes.forEach((item, i) => {
        const t = startAt + showcase.scenes.slice(0, i).reduce((sum, s) => sum + s.durationMs, 0) / 1000;
        const oscillator = audioCtx?.createOscillator();
        const gain = audioCtx?.createGain();
        if (!oscillator || !gain) return;
        oscillator.type = "triangle";
        oscillator.frequency.value = i % 2 === 0 ? 880 : 987.77;
        gain.gain.setValueAtTime(0.0001, t);
        gain.gain.exponentialRampToValueAtTime(0.11, t + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.65);
        oscillator.connect(gain);
        gain.connect(master);
        oscillator.start(t);
        oscillator.stop(t + 0.7);
      });

      const [audioTrack] = destination.stream.getAudioTracks();
      if (audioTrack) canvasStream.addTrack(audioTrack);
    } catch {
      // Audio bersifat opsional — video tetap dirender bila AudioContext gagal.
      void audioCtx?.close().catch(() => undefined);
      audioCtx = null;
    }

    let mimeType = "video/webm;codecs=vp9,opus";
    if (!MediaRecorder.isTypeSupported(mimeType)) mimeType = "video/webm;codecs=vp8,opus";
    if (!MediaRecorder.isTypeSupported(mimeType)) mimeType = "video/webm";

    const recorder = new MediaRecorder(canvasStream, {
      mimeType,
      videoBitsPerSecond: 8_000_000,
    });
    const chunks: BlobPart[] = [];
    recorder.ondataavailable = (event: BlobEvent) => {
      if (event.data.size > 0) chunks.push(event.data);
    };
    recorder.onstop = () => {
      if (exportRafRef.current !== null) cancelAnimationFrame(exportRafRef.current);
      exportRafRef.current = null;
      canvasStream.getTracks().forEach((track) => track.stop());
      void audioCtx?.close().catch(() => undefined);
      if (typeof window !== "undefined") window.speechSynthesis?.cancel();
      setIsExporting(false);

      if (stopExportRef.current) {
        setExportMessage("Render dibatalkan.");
        return;
      }

      const blob = new Blob(chunks, { type: mimeType });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `${showcase.fileBase}.webm`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      setExportProgress(100);
      setExportSceneLabel("Selesai");
      setExportMessage("Selesai! File video berhasil diunduh ke perangkat Anda.");
    };

    recorder.start(250);
    const startedAt = performance.now();
    let lastProgressAt = -1000;
    let lastSpokenScene = -1;

    const renderFrame = (now: number): void => {
      const elapsed = Math.min(now - startedAt, totalDurationMs);
      let accumulated = 0;
      let currentIndex = showcase.scenes.length - 1;
      let localProgress = 1;
      for (let i = 0; i < showcase.scenes.length; i += 1) {
        const duration = showcase.scenes[i].durationMs;
        if (elapsed < accumulated + duration || i === showcase.scenes.length - 1) {
          currentIndex = i;
          localProgress = Math.max(0, Math.min(1, (elapsed - accumulated) / duration));
          break;
        }
        accumulated += duration;
      }

      drawSceneFrame(ctx, showcase, showcase.scenes[currentIndex], localProgress, elapsed / totalDurationMs);

      if (voiceEnabledRef.current && currentIndex !== lastSpokenScene) {
        lastSpokenScene = currentIndex;
        speak(showcase.scenes[currentIndex].narration);
      }

      if (elapsed - lastProgressAt > 400) {
        lastProgressAt = elapsed;
        setExportProgress(Math.round((elapsed / totalDurationMs) * 100));
        setExportSceneLabel(`Scene ${currentIndex + 1}/${showcase.scenes.length} · ${showcase.scenes[currentIndex].title}`);
      }

      if (elapsed < totalDurationMs && !stopExportRef.current) {
        exportRafRef.current = requestAnimationFrame(renderFrame);
      } else {
        recorder.stop();
      }
    };

    exportRafRef.current = requestAnimationFrame(renderFrame);
  }, [isExporting, showcase, speak, totalDurationMs]);

  const handleCancelExport = useCallback(() => {
    stopExportRef.current = true;
    setExportMessage("Menghentikan render...");
    if (typeof window !== "undefined") window.speechSynthesis?.cancel();
  }, []);

  return (
    <div className="min-h-screen bg-[#f7f9f7] font-sans text-slate-800 selection:bg-emerald-100 selection:text-emerald-950">
      <header className="no-print sticky top-0 z-30 border-b border-slate-200/80 bg-white/90 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-5 sm:px-8">
          <div className="flex items-center gap-2.5">
            <span className="flex size-9 items-center justify-center rounded-xl bg-emerald-800 text-white shadow-sm">
              <GraduationCap className="size-5" />
            </span>
            <div className="leading-tight">
              <p className="text-sm font-bold tracking-tight text-slate-900">Aksara Kelas</p>
              <p className="text-[10px] font-medium text-slate-500">Studio Video &amp; Showcase</p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Link href="/" className="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold text-slate-600 transition duration-150 hover:bg-slate-100 hover:text-slate-900 sm:text-sm">
              <ArrowLeft className="size-4" /> Beranda
            </Link>
            <Link href="/login" className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-semibold text-white transition duration-150 hover:bg-emerald-900 sm:text-sm">
              Masuk
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-5 pb-16 pt-10 sm:px-8 sm:pt-12">
        {/* Hero */}
        <section className="mb-8 max-w-3xl">
          <span className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1.5 text-[11px] font-bold tracking-wide text-emerald-900">
            <span className="size-2 rounded-full bg-emerald-700" /> 🎬 PROMO &amp; VIDEO SHOWCASE STUDIO
          </span>
          <h1 className="mt-4 text-3xl font-bold leading-tight tracking-tight text-slate-900 sm:text-4xl">
            Dua video, satu cerita:{" "}
            <span className="text-emerald-700">
              rapor TK yang lebih bermakna.
            </span>
          </h1>
          <p className="mt-4 text-sm leading-6 text-slate-600 sm:text-base sm:leading-7">
            Tonton pitch untuk pimpinan sekolah, lalu lihat demo alur kerja guru wali kelas. Putar di sini dengan narasi Bahasa Indonesia, atau unduh file video .webm untuk dibagikan lewat WhatsApp dan diputar di proyektor.
          </p>
        </section>

        {/* Tab switcher */}
        <div className="no-print mb-6 grid gap-3 sm:grid-cols-2">
          {SHOWCASES.map((item) => {
            const active = item.id === activeId;
            return (
              <button
                key={item.id}
                type="button"
                aria-pressed={active}
                onClick={() => selectShowcase(item.id)}
                className={`group flex items-center gap-3 rounded-2xl border p-4 text-left transition duration-150 ${
                  active
                    ? "border-emerald-300 bg-white shadow-md ring-1 ring-emerald-200"
                    : "border-slate-200 bg-white/70 shadow-xs ring-1 ring-slate-100 hover:border-indigo-200 hover:bg-white"
                }`}
              >
                <span className={`flex size-11 shrink-0 items-center justify-center rounded-xl text-xl ${active ? "bg-emerald-800 text-white" : "bg-slate-100"}`}>
                  {item.tabIcon}
                </span>
                <span className="min-w-0">
                  <span className={`block text-sm font-bold ${active ? "text-emerald-900" : "text-slate-800"}`}>{item.tabLabel}</span>
                  <span className="mt-0.5 block text-xs text-slate-500">{item.tabSub}</span>
                </span>
                {active && <Check className="ml-auto size-4 shrink-0 text-emerald-600" />}
              </button>
            );
          })}
        </div>

        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
          {/* Kolom kiri: pemutar */}
          <div className="min-w-0 space-y-4">
            <div className="relative aspect-video overflow-hidden rounded-3xl border border-slate-200 bg-slate-900 shadow-[0_30px_80px_-40px_rgba(15,23,42,0.7)]">
              <SceneStage showcase={showcase} scene={scene} progress={elapsedMs / scene.durationMs} playing={isPlaying} />

              {/* Kontrol pemutar */}
              <div className="no-print absolute inset-x-0 bottom-0 bg-gradient-to-t from-slate-950/95 via-slate-950/70 to-transparent px-3 pb-3 pt-8 sm:px-5 sm:pb-4">
                <div className="flex items-center gap-2 sm:gap-3">
                  <button
                    type="button"
                    onClick={handlePlayPause}
                    aria-label={isPlaying ? "Jeda video" : "Putar otomatis"}
                    className="inline-flex size-9 items-center justify-center rounded-full bg-white text-slate-900 shadow-lg transition duration-150 hover:scale-105 sm:size-10"
                  >
                    {isPlaying ? <Pause className="size-4 sm:size-5" /> : <Play className="ml-0.5 size-4 sm:size-5" />}
                  </button>
                  <button
                    type="button"
                    onClick={() => goToScene(sceneIndex - 1)}
                    disabled={sceneIndex === 0}
                    aria-label="Scene sebelumnya"
                    className="inline-flex size-8 items-center justify-center rounded-full bg-white/15 text-white ring-1 ring-white/25 transition duration-150 hover:bg-white/25 disabled:opacity-40"
                  >
                    <ChevronLeft className="size-4" />
                  </button>
                  <button
                    type="button"
                    onClick={() => goToScene(sceneIndex + 1)}
                    disabled={sceneIndex === showcase.scenes.length - 1}
                    aria-label="Scene berikutnya"
                    className="inline-flex size-8 items-center justify-center rounded-full bg-white/15 text-white ring-1 ring-white/25 transition duration-150 hover:bg-white/25 disabled:opacity-40"
                  >
                    <ChevronRight className="size-4" />
                  </button>

                  <div className="flex min-w-0 flex-1 items-center gap-1.5" role="group" aria-label="Progres scene">
                    {showcase.scenes.map((item, i) => (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => goToScene(i)}
                        aria-label={`Lompat ke scene ${i + 1}: ${item.title}`}
                        className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-white/25 transition duration-150 hover:bg-white/40"
                      >
                        <span
                          className={`block h-full rounded-full ${ACCENT_STYLE[item.accent].bar}`}
                          style={{ width: i < sceneIndex ? "100%" : i === sceneIndex ? `${Math.min(100, (elapsedMs / scene.durationMs) * 100)}%` : "0%" }}
                        />
                      </button>
                    ))}
                  </div>

                  <button
                    type="button"
                    onClick={() => setVoiceEnabled((value) => !value)}
                    aria-label={voiceEnabled ? "Matikan narasi suara" : "Aktifkan narasi suara"}
                    aria-pressed={voiceEnabled}
                    className={`inline-flex min-h-8 items-center gap-1.5 rounded-full px-2.5 text-[10px] font-bold ring-1 transition duration-150 sm:text-xs ${
                      voiceEnabled
                        ? "bg-emerald-500/20 text-emerald-100 ring-emerald-300/40"
                        : "bg-white/10 text-slate-300 ring-white/20"
                    }`}
                  >
                    {voiceEnabled ? <Volume2 className="size-3.5" /> : <VolumeX className="size-3.5" />}
                    <span className="hidden sm:inline">Narasi ID</span>
                  </button>
                </div>
                <p className="mt-2 text-[9px] text-slate-400 sm:text-[10px]">
                  {isPlaying ? "Sedang diputar" : "Jeda"} · {scene.title} · ← / → untuk pindah scene · Spasi untuk putar/jeda
                </p>
              </div>
            </div>

            {/* Daftar scene */}
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-5 lg:gap-2.5">
              {showcase.scenes.map((item, i) => {
                const active = i === sceneIndex;
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => goToScene(i)}
                    className={`rounded-xl border p-2.5 text-left transition duration-150 ${
                      active
                        ? "border-emerald-300 bg-emerald-50/70 ring-1 ring-emerald-200"
                        : "border-slate-200 bg-white ring-1 ring-slate-100 hover:border-indigo-200 hover:bg-indigo-50/40"
                    }`}
                  >
                    <span className={`inline-flex size-5 items-center justify-center rounded-md text-[10px] font-bold ${active ? "bg-emerald-800 text-white" : "bg-slate-100 text-slate-500"}`}>
                      {i + 1}
                    </span>
                    <p className={`mt-1.5 text-[11px] font-bold leading-snug ${active ? "text-emerald-900" : "text-slate-700"}`}>{item.title}</p>
                    <p className="mt-0.5 text-[9px] text-slate-400">{Math.round(item.durationMs / 1000)} detik</p>
                  </button>
                );
              })}
            </div>

            {/* Narasi */}
            <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs ring-1 ring-slate-100 sm:p-5">
              <div className="flex items-center justify-between gap-3">
                <h3 className="flex items-center gap-2 text-sm font-bold text-slate-900">
                  <Sparkles className="size-4 text-indigo-600" /> Naskah narasi Bahasa Indonesia
                </h3>
                <span className={`rounded-full px-2 py-1 text-[10px] font-bold ring-1 ${ACCENT_STYLE[scene.accent].chip}`}>
                  id-ID · voice-over
                </span>
              </div>
              <p className="mt-3 text-sm leading-6 text-slate-600">“{scene.narration}”</p>
              <button
                type="button"
                onClick={() => speak(scene.narration)}
                className="mt-3 inline-flex items-center gap-1.5 rounded-lg bg-slate-100 px-3 py-1.5 text-xs font-semibold text-slate-700 transition duration-150 hover:bg-slate-200"
              >
                <Volume2 className="size-3.5" /> Dengarkan narasi scene ini
              </button>
            </div>
          </div>

          {/* Kolom kanan: detail & exporter */}
          <aside className="space-y-4">
            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs ring-1 ring-slate-100">
              <p className="text-[10px] font-bold tracking-widest text-emerald-700">{showcase.eyebrow}</p>
              <h2 className="mt-2 text-lg font-bold leading-snug tracking-tight text-slate-900">{showcase.title}</h2>
              <p className="mt-1 text-xs font-semibold text-indigo-700">{showcase.audience}</p>
              <p className="mt-3 text-xs leading-5 text-slate-500">{showcase.description}</p>
              <div className="mt-4 flex flex-wrap gap-1.5">
                <span className="rounded-full bg-slate-100 px-2.5 py-1 text-[10px] font-semibold text-slate-600">{showcase.durationLabel}</span>
                <span className="rounded-full bg-emerald-50 px-2.5 py-1 text-[10px] font-semibold text-emerald-700 ring-1 ring-emerald-200">1920 × 1080 Full HD</span>
              </div>
            </div>

            <div className="rounded-2xl border border-indigo-200 bg-gradient-to-br from-indigo-50/80 to-white p-5 shadow-xs ring-1 ring-indigo-100">
              <h3 className="flex items-center gap-2 text-sm font-bold text-indigo-900">
                <Download className="size-4 text-indigo-600" /> Render &amp; Unduh Video
              </h3>
              <p className="mt-2 text-xs leading-5 text-slate-600">
                Rekam kelima scene ke file <strong className="font-semibold text-slate-800">.webm</strong> Full HD lengkap dengan transisi, musik latar Web Audio, dan narasi per scene.
              </p>
              <button
                type="button"
                onClick={() => void handleExport()}
                disabled={isExporting}
                className="group mt-4 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-indigo-700 px-4 py-2.5 text-sm font-bold text-white shadow-md shadow-indigo-900/15 transition duration-150 hover:bg-indigo-800 disabled:cursor-not-allowed disabled:opacity-60"
              >
                {isExporting ? (
                  <><Loader2 className="size-4 animate-spin" /> Sedang dirender...</>
                ) : (
                  <>🎥 Render &amp; Unduh File Video (.webm) <Download className="size-4 transition-transform group-hover:translate-y-0.5" /></>
                )}
              </button>

              {isExporting && (
                <div className="mt-4">
                  <div className="mb-1.5 flex items-center justify-between text-[10px] font-semibold text-indigo-800">
                    <span className="truncate">{exportSceneLabel}</span>
                    <span>{exportProgress}%</span>
                  </div>
                  <div className="h-2 overflow-hidden rounded-full bg-indigo-100">
                    <div className="h-full rounded-full bg-gradient-to-r from-indigo-600 to-emerald-500 transition-[width] duration-300" style={{ width: `${exportProgress}%` }} />
                  </div>
                  <button
                    type="button"
                    onClick={handleCancelExport}
                    className="mt-3 inline-flex items-center gap-1.5 rounded-lg bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 ring-1 ring-rose-200 transition duration-150 hover:bg-rose-50"
                  >
                    <Square className="size-3" /> Batalkan render
                  </button>
                </div>
              )}

              {exportMessage && (
                <p className={`mt-3 rounded-lg px-3 py-2 text-[11px] font-medium ${exportMessage.startsWith("Selesai") ? "bg-emerald-50 text-emerald-800 ring-1 ring-emerald-200" : "bg-slate-100 text-slate-600"}`}>
                  {exportMessage}
                </p>
              )}

              <p className="mt-3 text-[10px] leading-4 text-slate-400">
                Catatan: narasi diucapkan langsung di perangkat saat pratinjau/render. Audio yang terekam dalam file adalah musik latar; teks narasi tertanam sebagai subjudul di layar (keterbatasan browser merekam suara sistem).
              </p>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-xs ring-1 ring-slate-100">
              <h3 className="text-sm font-bold text-slate-900">Tips penggunaan</h3>
              <ul className="mt-3 space-y-2 text-xs leading-5 text-slate-600">
                <li className="flex gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-emerald-600" /> Putar di rapat yayasan lewat proyektor.</li>
                <li className="flex gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-emerald-600" /> Kirim file .webm ke grup WhatsApp sekolah.</li>
                <li className="flex gap-2"><Check className="mt-0.5 size-3.5 shrink-0 text-emerald-600" /> Gunakan ← / → untuk lompat scene saat presentasi.</li>
              </ul>
              <Link href="/login" className="mt-4 inline-flex items-center gap-1.5 text-xs font-bold text-emerald-800 hover:text-emerald-950">
                Masuk ke ruang kerja Aksara Kelas <ChevronRight className="size-3.5" />
              </Link>
            </div>
          </aside>
        </div>
      </main>

      <footer className="no-print border-t border-slate-200 bg-white px-5 py-6 text-center text-xs text-slate-500">
        Aksara Kelas · Studio Video Promosi · Mendampingi proses tumbuh kembang anak
      </footer>
    </div>
  );
}
