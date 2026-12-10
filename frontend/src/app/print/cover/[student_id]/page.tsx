"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useEffect } from "react";
import Image from "next/image";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import type { Student } from "@/types/student";

export default function StudentCoverPrintout() {
    const params = useParams();
    const studentId = params.student_id as string;
    const jwtSchoolId = auth.getSchoolId();
    const username = auth.getUsername();

    // Fetch Student Data (Backend now automatically preloads `.class` and `.school`)
    const studentQuery = useQuery({
        queryKey: ["student-print-cover", studentId, jwtSchoolId ?? "", username ?? ""],
        queryFn: async () => {
            const res = await api.get<{ data: Student & { class?: Record<string, string>; school?: Record<string, string> } }>(`/students/${studentId}`);
            return res.data;
        },
        enabled: !!studentId,
        retry: false,
    });

    useEffect(() => {
        // Attempt auto print if all queries succeed and have data
        if (studentQuery.isSuccess) {
            setTimeout(() => {
                window.print();
            }, 1500);
        }
    }, [studentQuery.isSuccess]);

    if (studentQuery.isLoading) {
        return <div className="p-10 text-center font-bold print:hidden">Loading Preview...</div>;
    }

    const s = studentQuery.data?.data;
    if (!s) {
        return <div className="p-10 text-center font-bold print:hidden text-rose-500">Gagal memuat data siswa.</div>;
    }

    const c = s?.class || {};
    const school = s?.school || {};

    return (
        <>
            <style dangerouslySetInnerHTML={{
                __html: `
        @page {
          size: A4 portrait;
          margin: 0;
        }
        @media print {
          html, body {
            width: 210mm;
            height: 297mm;
            background: white !important;
          }
          .page-break {
            page-break-after: always;
            break-after: page;
          }
        }
        .cover-container {
          width: 210mm;
          height: 297mm;
          min-height: 297mm;
          max-height: 297mm;
          position: relative;
          background: #ffffff;
          overflow: hidden;
          margin: 0 auto;
          box-shadow: 0 0 10px rgba(0,0,0,0.1);
        }
        @media print {
          .cover-container {
            box-shadow: none;
            overflow: hidden;
            max-height: 297mm;
          }
        }
      `}} />

            {/* PAGE 1: COVER */}
            <div className="cover-container page-break flex flex-col items-center justify-between pb-[60mm]">
                {/* Background Decals Top */}
                <div className="absolute top-[-20px] left-[-20px] w-48 h-48 rounded-full bg-blue-300 opacity-30 mix-blend-multiply blur-xl pointer-events-none" />
                <div className="absolute top-[40px] right-[-40px] w-64 h-64 rounded-full bg-sky-200 opacity-40 mix-blend-multiply blur-[40px] pointer-events-none" />

                <svg className="absolute top-0 right-0 w-[200px] text-sky-400 opacity-60 pointer-events-none" viewBox="0 0 200 200" fill="currentColor">
                    <path d="M45.7,-76.4C58.9,-69.3,69.1,-55.3,77.7,-40.8C86.3,-26.3,93.4,-11.3,92.5,3.3C91.6,17.9,82.8,32.1,72.5,44.5C62.2,56.9,50.4,67.6,36.5,74.9C22.6,82.2,6.6,86.1,-8.7,85.6C-24,85.1,-38.6,80.1,-52.1,72C-65.6,63.9,-78,52.7,-85.4,38.8C-92.8,24.9,-95.1,8.3,-91.7,-7.2C-88.3,-22.7,-79.1,-37,-67.2,-48.5C-55.3,-60,-40.5,-68.7,-26.4,-74C-12.3,-79.3,1.1,-81.1,16.4,-79.8C31.7,-78.5,49,-74,45.7,-76.4Z" transform="translate(100 100)" />
                </svg>
                <svg className="absolute top-[-50px] left-[-50px] w-[250px] text-blue-400 opacity-40 pointer-events-none" viewBox="0 0 200 200" fill="currentColor">
                    <path d="M42.7,-73.2C55.9,-65.4,67.7,-53.4,75.9,-39.3C84.1,-25.2,88.7,-9,88.1,7.2C87.6,23.4,81.9,39.6,71.7,52.6C61.5,65.6,46.8,75.4,30.7,81.1C14.6,86.8,-2.9,88.4,-19.7,85.2C-36.5,82,-52.6,74,-64.1,61.7C-75.6,49.4,-82.5,32.8,-85.3,15.8C-88.1,-1.2,-86.8,-18.6,-78.9,-32.8C-71,-47,-56.5,-58,-41.8,-65.5C-27.1,-73,-12.2,-77,2.8,-80.4C17.8,-83.8,35.6,-86.6,42.7,-73.2Z" transform="translate(100 100)" />
                </svg>

                {/* Content Top */}
                <div className="relative z-10 w-full pt-[70px] text-center px-10">
                    <h1 className="text-6xl font-black text-rose-500 uppercase tracking-widest drop-shadow-sm mb-4" style={{ fontFamily: "Comic Sans MS, Balsamiq Sans, cursive" }}>
                        LAPORAN
                    </h1>
                    <div className="bg-indigo-50/80 backdrop-blur-sm mx-auto max-w-xl rounded-full py-3 px-6 shadow-sm border border-indigo-100 mb-12">
                        <h2 className="text-xl font-bold text-indigo-800">Capaian Pembelajaran Peserta Didik</h2>
                        <h2 className="text-xl font-bold text-indigo-800">Taman Kanak-Kanak (TK)</h2>
                    </div>

                    <div className="flex justify-center mb-16">
                        <div className="w-40 h-40 border-8 border-emerald-600 rounded-lg p-2 bg-white flex items-center justify-center relative shadow-lg">
                            {/* Boxed School Logo Placeholder */}
                            <div className="w-full h-full rounded-md flex flex-col items-center justify-center font-bold text-emerald-800 border-2 border-emerald-600 border-dashed text-center leading-tight">
                                LOGO <br /> {school?.name || "SEKOLAH"}
                            </div>
                        </div>
                    </div>
                </div>

                {/* White Data Card Floating Above Grass */}
                <div className="relative z-20 w-[85%] mx-auto bg-white rounded-t-3xl rounded-b-lg border-4 border-emerald-500 p-8 shadow-xl mt-auto">
                    <div className="grid grid-cols-[160px_10px_1fr] gap-y-3 text-lg font-bold text-slate-800">
                        <div>Nama Peserta Didik</div><div>:</div><div className="uppercase">{s?.nama || "-"}</div>
                        <div>Nomor Induk</div><div>:</div><div>{s?.nis || "-"}</div>
                        <div>Nama TK</div><div>:</div><div className="uppercase">{school?.name || "-"}</div>
                        <div>NPSN</div><div>:</div><div>{school?.npsn || "-"}</div>
                        <div>Desa / Kelurahan</div><div>:</div><div>{school?.address || "-"}</div>
                        <div>Kelas Saat Ini</div><div>:</div><div>{c?.name || "Belum ada kelas"}</div>
                    </div>
                </div>

                {/* Bottom Grass Background */}
                <div className="absolute bottom-0 left-0 w-full h-[180px] bg-gradient-to-t from-emerald-500 to-emerald-400 z-0 overflow-hidden pointer-events-none">
                    <div className="absolute top-[-50px] w-full h-32 bg-emerald-400 rounded-[50%]" style={{ transform: "scaleX(1.5)" }}></div>
                    <div className="absolute bottom-6 w-full text-center z-10 px-4">
                        <h3 className="text-2xl font-black text-yellow-300 drop-shadow-md outline-emerald-700">{school?.name}</h3>
                        <p className="text-lg font-bold text-white uppercase mt-1 drop-shadow-md">{school?.address}</p>
                    </div>
                    <svg className="absolute bottom-[100px] left-[-30px] w-64 text-sky-200/80" viewBox="0 0 24 24" fill="currentColor">
                        <path d="M17.5 19c-2.481 0-4.5-2.019-4.5-4.5 0-1.879 1.157-3.486 2.793-4.184.148-2.613 2.308-4.691 4.957-4.691 2.76 0 5.01 2.25 5.01 5.01 0 1.258-.466 2.457-1.309 3.398-.948.973-2.228 1.547-3.601 1.547h-3.35zM6.5 17c-1.93 0-3.5-1.57-3.5-3.5 0-1.636 1.135-3.037 2.684-3.407.027-2.735 2.261-4.943 5.016-4.943 1.956 0 3.737 1.137 4.542 2.89.479-.247 1-.366 1.523-.366 1.93 0 3.5 1.57 3.5 3.5s-1.57 3.5-3.5 3.5H6.5z" />
                    </svg>
                </div>
            </div>

            {/* PAGE 2: BIODATA */}
            <div className="cover-container flex flex-col p-[20mm]">
                <h1 className="text-xl font-black text-center text-slate-800 uppercase tracking-widest border-b-2 border-indigo-200 pb-4 mb-4">
                    DATA DIRI PESERTA DIDIK
                </h1>

                <div className="flex-1">
                    <table className="w-full text-[13px] leading-relaxed">
                        <tbody>
                            <tr><td className="py-1.5 w-8 align-top">1.</td><td className="py-1.5 w-48 align-top">Nama Lengkap</td><td className="py-1.5 w-8 text-center align-top">:</td><td className="py-1.5 font-bold align-top">{s?.nama || "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">2.</td><td className="py-1.5 align-top">Nama Panggilan</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.nama_panggilan || "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">3.</td><td className="py-1.5 align-top">NIS / NISN</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.nis || "-"} / {s?.nisn || "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">4.</td><td className="py-1.5 align-top">Jenis Kelamin</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.jenis_kelamin || "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">5.</td><td className="py-1.5 align-top">Tempat, Tanggal Lahir</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.tempat_lahir || "-"}, {s?.tanggal_lahir ? new Date(s.tanggal_lahir).toLocaleDateString("id-ID", { day: 'numeric', month: 'long', year: 'numeric' }) : "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">6.</td><td className="py-1.5 align-top">Agama</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.agama || "-"}</td></tr>
                            <tr><td className="py-1.5 align-top">7.</td><td className="py-1.5 align-top">Anak Ke</td><td className="py-1.5 text-center align-top">:</td><td className="py-1.5 align-top">{s?.anak_ke || "-"}</td></tr>

                            <tr><td className="py-1.5 align-top pt-3">8.</td><td className="py-1.5 align-top pt-3 font-semibold" colSpan={3}>Orangtua</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">a. Nama Ayah</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.nama_ayah || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">b. Pekerjaan Ayah</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.pekerjaan_ayah || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">c. Nama Ibu</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.nama_ibu || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">d. Pekerjaan Ibu</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.pekerjaan_ibu || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">e. Nomor HP Orangtua</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.no_hp_orangtua || "-"}</td></tr>

                            <tr><td className="py-1.5 align-top pt-3">9.</td><td className="py-1.5 align-top pt-3 font-semibold" colSpan={3}>Wali Siswa</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">a. Nama Wali</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.nama_wali || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">b. Pekerjaan Wali</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.pekerjaan_wali || "-"}</td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top">c. Nomor HP Wali</td><td className="py-1 text-center align-top">:</td><td className="py-1 align-top">{s?.no_hp_wali || "-"}</td></tr>

                            <tr><td className="py-1.5 align-top pt-3">10.</td><td className="py-1.5 align-top pt-3 font-semibold" colSpan={3}>Alamat Rumah <span className="float-right font-normal mr-2">:</span></td></tr>
                            <tr><td className="py-1"></td><td className="py-1 pl-4 align-top" colSpan={3}>
                                {(s?.alamat_orangtua_jalan || s?.alamat_wali_jalan) || "-"} <br />
                                {(s?.alamat_orangtua_kecamatan || s?.alamat_wali_kecamatan) ? `Kec. ${(s?.alamat_orangtua_kecamatan || s?.alamat_wali_kecamatan)}, ` : ''}
                                {(s?.alamat_orangtua_kabupaten || s?.alamat_wali_kabupaten) ? `Kab. ${(s?.alamat_orangtua_kabupaten || s?.alamat_wali_kabupaten)}` : ''}
                            </td></tr>

                            <tr><td className="py-1.5 align-top pt-3">11.</td><td className="py-1.5 align-top pt-3">Diterima di TK Tanggal</td><td className="py-1.5 text-center align-top pt-3">:</td><td className="py-1.5 align-top pt-3">{s?.tanggal_diterima ? new Date(s.tanggal_diterima).toLocaleDateString("id-ID", { day: 'numeric', month: 'long', year: 'numeric' }) : "-"}</td></tr>
                        </tbody>
                    </table>
                </div>

                <div className="signature-block avoid-break flex items-end justify-between mt-8 pl-12 pr-6" style={{ breakInside: "avoid", pageBreakInside: "avoid" }}>
                    <div className="w-28 h-36 border-4 border-slate-200 bg-slate-100 flex items-center justify-center overflow-hidden">
                        {s?.foto ? (
                            // eslint-disable-next-line @next/next/no-img-element
                            <img src={s.foto} alt="Pas Foto" className="w-full h-full object-cover" />
                        ) : (
                            <div className="text-center text-[10px] text-slate-400 p-2 font-semibold leading-tight">
                                PAS FOTO <br /> 3x4
                            </div>
                        )}
                    </div>

                    <div className="text-center">
                        <p className="mb-1 text-sm">Mengetahui,</p>
                        <p className="font-bold text-sm mb-16">{school?.principal_name?.trim() ? `Kepala ${school.name}` : "Kepala Sekolah"}</p>
                        <div className="font-bold border-b border-slate-800 pb-0.5 inline-block min-w-[200px] text-sm">
                            {school?.principal_name?.trim() || "______________________"}
                        </div>
                        {school?.principal_nip?.trim() && <p className="text-xs text-slate-600 mt-1">NIP: {school.principal_nip.trim()}</p>}
                    </div>
                </div>
            </div>
        </>
    );
}
