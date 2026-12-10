"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import axios from "axios";
import { api } from "@/lib/api/client";
import { auth, getRoleLabel } from "@/lib/auth";
import { useToast } from "@/components/ui/toast-provider";
import {
    CalendarDays, Camera, KeyRound, Lock, Mail, MapPin,
    Phone, Shield, UserRound, BookUser,
} from "lucide-react";

type UserData = {
    id?: string; uuid?: string;
    username: string; role: string;
    school_id?: string; school?: { id?: string; name?: string };
    nama_lengkap?: string; email?: string; nip?: string;
    no_hp?: string; jenis_kelamin?: string;
    tempat_lahir?: string; tanggal_lahir?: string;
    alamat?: string; avatar?: string; created_at?: string;
};
type MeResponse = { data: UserData };
type ProfilePayload = {
    nama_lengkap: string; email: string; nip: string;
    no_hp: string; jenis_kelamin: string; tempat_lahir: string;
    tanggal_lahir: string; alamat: string; avatar: string;
    current_password?: string; new_password?: string;
};

const EMPTY: ProfilePayload = {
    nama_lengkap: "", email: "", nip: "", no_hp: "",
    jenis_kelamin: "", tempat_lahir: "", tanggal_lahir: "",
    alamat: "", avatar: "",
};

/** Resize an image File to max `size`×`size` JPEG at `quality` 0–1. Returns a base64 data URL. */
function resizeImage(file: File, maxSize = 200, quality = 0.8): Promise<string> {
    return new Promise((resolve, reject) => {
        const img = new Image();
        const url = URL.createObjectURL(file);
        img.onload = () => {
            URL.revokeObjectURL(url);
            const scale = Math.min(1, maxSize / Math.max(img.width, img.height));
            const w = Math.round(img.width * scale);
            const h = Math.round(img.height * scale);
            const canvas = document.createElement("canvas");
            canvas.width = w; canvas.height = h;
            const ctx = canvas.getContext("2d")!;
            ctx.drawImage(img, 0, 0, w, h);
            resolve(canvas.toDataURL("image/jpeg", quality));
        };
        img.onerror = reject;
        img.src = url;
    });
}

const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

export default function ProfilePage() {
    const { showToast } = useToast();
    const queryClient = useQueryClient();
    const fileRef = useRef<HTMLInputElement>(null);
    const isClient = useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);

    const [form, setForm] = useState<ProfilePayload>(EMPTY);
    const [currentPassword, setCurrentPassword] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [avatarPreview, setAvatarPreview] = useState<string>("");
    const [resizing, setResizing] = useState(false);

    // SSR-safe
    const claimsUsername = isClient ? (auth.getUsername() ?? "") : "";
    const claimsRole = isClient ? (auth.getRole() ?? "") : "";
    const claimsSchoolId = isClient ? (auth.getSchoolId() ?? "") : "";

    const { data, isLoading } = useQuery({
        queryKey: ["me", claimsUsername, claimsSchoolId],
        enabled: isClient && Boolean(auth.getToken()),
        queryFn: async () => (await api.get<MeResponse>("/me")).data.data,
    });

    // Pre-fill form
    useEffect(() => {
        if (!data) return;
        setForm({
            nama_lengkap: data.nama_lengkap ?? "",
            email: data.email ?? "",
            nip: data.nip ?? "",
            no_hp: data.no_hp ?? "",
            jenis_kelamin: data.jenis_kelamin ?? "",
            tempat_lahir: data.tempat_lahir ?? "",
            tanggal_lahir: data.tanggal_lahir ? data.tanggal_lahir.slice(0, 10) : "",
            alamat: data.alamat ?? "",
            avatar: data.avatar ?? "",
        });
        setAvatarPreview(data.avatar ?? "");
    }, [data]);

    const updateMutation = useMutation({
        mutationFn: (payload: ProfilePayload) => api.put("/me", payload),
        onSuccess: () => {
            queryClient.invalidateQueries({ queryKey: ["me"] });
            setCurrentPassword(""); setNewPassword(""); setConfirmPassword("");
            showToast("Profil berhasil diperbarui", "success");
        },
        onError: (error) => {
            const msg = axios.isAxiosError(error)
                ? (error.response?.data as { error?: string })?.error : undefined;
            showToast(msg || "Gagal memperbarui profil", "error");
        },
    });

    const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        if (!file) return;
        if (!file.type.startsWith("image/")) {
            showToast("Hanya file gambar yang diperbolehkan", "error"); return;
        }
        setResizing(true);
        try {
            const dataUrl = await resizeImage(file, 200, 0.82);
            setAvatarPreview(dataUrl);
            const updated = { ...form, avatar: dataUrl };
            setForm(updated);
            updateMutation.mutate(updated);
        } catch {
            showToast("Gagal memproses gambar", "error");
        } finally {
            setResizing(false);
            e.target.value = "";
        }
    };

    const onSubmit = (e: React.FormEvent) => {
        e.preventDefault();
        if (newPassword && newPassword !== confirmPassword) {
            showToast("Konfirmasi password tidak cocok", "error"); return;
        }
        if (newPassword && newPassword.length < 6) {
            showToast("Password baru minimal 6 karakter", "error"); return;
        }
        if (newPassword && !currentPassword) {
            showToast("Masukkan password saat ini untuk menggantinya", "error"); return;
        }
        const payload: ProfilePayload = { ...form };
        if (newPassword) { payload.current_password = currentPassword; payload.new_password = newPassword; }
        updateMutation.mutate(payload);
    };

    const username = data?.username ?? claimsUsername;
    const role = data?.role ?? claimsRole;
    const displayName = data?.nama_lengkap || username;
    const initials = displayName ? displayName.slice(0, 2).toUpperCase() : "";

    return (
        <>
            <div className="mb-6">
                <h1 className="text-2xl font-semibold text-slate-900">Profil Saya</h1>
                <p className="mt-1 text-sm text-slate-500">Kelola identitas dan keamanan akun Anda.</p>
            </div>

            <div className="grid gap-6 lg:grid-cols-[260px_minmax(0,1fr)]">
                {/* ── Kartu info ── */}
                <div className="space-y-4">
                    <div className="rounded-3xl border border-white/60 bg-gradient-to-br from-sky-50 to-indigo-50 p-6 shadow-sm">
                        {/* Avatar */}
                        <div className="flex flex-col items-center gap-3 text-center">
                            <div className="relative">
                                <div className="flex size-24 items-center justify-center overflow-hidden rounded-full bg-gradient-to-br from-sky-500 to-indigo-600 text-2xl font-bold text-white shadow-lg ring-4 ring-white">
                                    {isLoading ? (
                                        <span className="text-sm">…</span>
                                    ) : avatarPreview ? (
                                        // eslint-disable-next-line @next/next/no-img-element
                                        <img src={avatarPreview} alt="avatar" className="size-full object-cover" />
                                    ) : (
                                        initials
                                    )}
                                </div>
                                {/* Upload button */}
                                <button
                                    type="button"
                                    onClick={() => fileRef.current?.click()}
                                    disabled={resizing}
                                    title="Ganti foto"
                                    className="absolute bottom-0 right-0 flex size-8 items-center justify-center rounded-full border-2 border-white bg-indigo-600 text-white shadow transition hover:bg-indigo-700 disabled:opacity-60"
                                >
                                    {resizing
                                        ? <span className="size-4 animate-spin rounded-full border-2 border-white border-t-transparent" />
                                        : <Camera className="size-4" />}
                                </button>
                                <input
                                    ref={fileRef}
                                    type="file"
                                    accept="image/*"
                                    className="hidden"
                                    onChange={handleFileChange}
                                />
                            </div>
                            <div>
                                <div className="text-base font-semibold text-slate-900">{displayName || "—"}</div>
                                <div className="text-xs text-slate-500">@{username}</div>
                                <div className="mt-2 inline-flex items-center gap-1.5 rounded-full bg-indigo-100 px-2.5 py-0.5 text-xs font-medium text-indigo-700">
                                    <Shield className="size-3" />
                                    {getRoleLabel(role)}
                                </div>
                            </div>
                        </div>

                        <p className="mt-3 text-center text-[11px] text-slate-400">
                            Klik ikon kamera untuk unggah foto.<br />Gambar dikompresi otomatis menjadi maks 200×200 px.
                        </p>

                        <div className="mt-5 space-y-2">
                            <InfoRow label="Username" value={username} />
                            {data?.school?.name && <InfoRow label="Sekolah" value={data.school.name} />}
                            {data?.nip && <InfoRow label="NIP" value={data.nip} />}
                            {data?.email && <InfoRow label="Email" value={data.email} />}
                            {data?.no_hp && <InfoRow label="No. HP" value={data.no_hp} />}
                            {data?.created_at && (
                                <InfoRow label="Bergabung"
                                    value={new Date(data.created_at).toLocaleDateString("id-ID", { year: "numeric", month: "long", day: "numeric" })}
                                />
                            )}
                        </div>
                    </div>
                </div>

                {/* ── Form ── */}
                <form onSubmit={onSubmit} className="space-y-5">
                    {/* Identitas */}
                    <section className="rounded-3xl border border-slate-200 bg-white p-5 shadow-sm">
                        <SectionHeader icon={<UserRound className="size-5" />} title="Identitas Diri" desc="Nama, NIP, dan data pribadi" />
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                            <Field label="Nama Lengkap" icon={<UserRound className="size-3.5 text-slate-400" />}>
                                <input type="text" value={form.nama_lengkap} onChange={(e) => setForm((p) => ({ ...p, nama_lengkap: e.target.value }))} placeholder="Nama lengkap" className={inputCls} />
                            </Field>
                            <Field label="NIP" icon={<BookUser className="size-3.5 text-slate-400" />}>
                                <input type="text" value={form.nip} onChange={(e) => setForm((p) => ({ ...p, nip: e.target.value }))} placeholder="Nomor Induk Pegawai" className={inputCls} />
                            </Field>
                            <Field label="Email" icon={<Mail className="size-3.5 text-slate-400" />}>
                                <input type="email" value={form.email} onChange={(e) => setForm((p) => ({ ...p, email: e.target.value }))} placeholder="email@sekolah.id" className={inputCls} />
                            </Field>
                            <Field label="No. HP" icon={<Phone className="size-3.5 text-slate-400" />}>
                                <input type="tel" value={form.no_hp} onChange={(e) => setForm((p) => ({ ...p, no_hp: e.target.value }))} placeholder="08xxxxxxxxxx" className={inputCls} />
                            </Field>
                            <Field label="Jenis Kelamin" icon={<UserRound className="size-3.5 text-slate-400" />}>
                                <select value={form.jenis_kelamin} onChange={(e) => setForm((p) => ({ ...p, jenis_kelamin: e.target.value }))} className={inputCls}>
                                    <option value="">Pilih</option>
                                    <option value="male">Laki-laki</option>
                                    <option value="female">Perempuan</option>
                                </select>
                            </Field>
                            <Field label="Tempat Lahir" icon={<MapPin className="size-3.5 text-slate-400" />}>
                                <input type="text" value={form.tempat_lahir} onChange={(e) => setForm((p) => ({ ...p, tempat_lahir: e.target.value }))} placeholder="Kota / Kabupaten" className={inputCls} />
                            </Field>
                            <Field label="Tanggal Lahir" icon={<CalendarDays className="size-3.5 text-slate-400" />}>
                                <input type="date" value={form.tanggal_lahir} onChange={(e) => setForm((p) => ({ ...p, tanggal_lahir: e.target.value }))} className={inputCls} />
                            </Field>
                            <div className="sm:col-span-2">
                                <Field label="Alamat" icon={<MapPin className="size-3.5 text-slate-400" />}>
                                    <textarea value={form.alamat} onChange={(e) => setForm((p) => ({ ...p, alamat: e.target.value }))} placeholder="Alamat lengkap" rows={3} className={`${inputCls} resize-none`} />
                                </Field>
                            </div>
                        </div>
                    </section>

                    {/* Keamanan */}
                    <section className="rounded-3xl border border-slate-200 bg-white p-5 shadow-sm">
                        <SectionHeader icon={<KeyRound className="size-5" />} title="Keamanan Akun" desc="Kosongkan jika tidak ingin mengganti password" color="amber" />
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                            <Field label="Password Saat Ini" icon={<Lock className="size-3.5 text-slate-400" />}>
                                <input type="password" value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)} placeholder="Password lama" className={inputCls} />
                            </Field>
                            <Field label="Password Baru" icon={<Lock className="size-3.5 text-slate-400" />}>
                                <input type="password" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} placeholder="Minimal 6 karakter" className={inputCls} />
                            </Field>
                            <div className="sm:col-span-2">
                                <Field label="Konfirmasi Password Baru" icon={<Lock className="size-3.5 text-slate-400" />}>
                                    <input
                                        type="password" value={confirmPassword}
                                        onChange={(e) => setConfirmPassword(e.target.value)}
                                        placeholder="Ulangi password baru"
                                        className={`${inputCls} ${confirmPassword && confirmPassword !== newPassword ? "border-rose-300 focus:border-rose-400 focus:ring-rose-100" : ""}`}
                                    />
                                    {confirmPassword && confirmPassword !== newPassword && (
                                        <span className="mt-1 text-xs text-rose-600">Password tidak cocok</span>
                                    )}
                                </Field>
                            </div>
                        </div>
                    </section>

                    {/* Actions */}
                    <div className="flex justify-end gap-3">
                        <button type="button" onClick={() => {
                            if (!data) return;
                            setForm({ nama_lengkap: data.nama_lengkap ?? "", email: data.email ?? "", nip: data.nip ?? "", no_hp: data.no_hp ?? "", jenis_kelamin: data.jenis_kelamin ?? "", tempat_lahir: data.tempat_lahir ?? "", tanggal_lahir: data.tanggal_lahir ? data.tanggal_lahir.slice(0, 10) : "", alamat: data.alamat ?? "", avatar: data.avatar ?? "" });
                            setAvatarPreview(data?.avatar ?? "");
                            setCurrentPassword(""); setNewPassword(""); setConfirmPassword("");
                        }} className="rounded-xl border border-slate-200 px-5 py-2.5 text-sm font-medium text-slate-700 transition hover:bg-slate-50">
                            Reset
                        </button>
                        <button type="submit" disabled={updateMutation.isPending || resizing} className="rounded-xl bg-indigo-600 px-6 py-2.5 text-sm font-medium text-white transition hover:bg-indigo-700 disabled:opacity-60">
                            {updateMutation.isPending ? "Menyimpan…" : "Simpan Perubahan"}
                        </button>
                    </div>
                </form>
            </div>
        </>
    );
}

const inputCls = "w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100";

function SectionHeader({ icon, title, desc, color = "sky" }: { icon: React.ReactNode; title: string; desc: string; color?: "sky" | "amber" }) {
    const bg = color === "amber" ? "bg-amber-50 text-amber-600" : "bg-sky-50 text-sky-600";
    return (
        <div className="mb-4 flex items-center gap-2.5 border-b border-slate-100 pb-4">
            <div className={`rounded-xl p-2 ${bg}`}>{icon}</div>
            <div><h2 className="text-base font-semibold text-slate-900">{title}</h2><p className="text-xs text-slate-500">{desc}</p></div>
        </div>
    );
}
function Field({ label, icon, children }: { label: string; icon: React.ReactNode; children: React.ReactNode }) {
    return (
        <label className="grid gap-1.5 text-sm">
            <span className="inline-flex items-center gap-1.5 font-medium text-slate-700">{icon}{label}</span>
            {children}
        </label>
    );
}
function InfoRow({ label, value }: { label: string; value?: string }) {
    return (
        <div className="flex items-center justify-between gap-2 rounded-xl bg-white/60 px-3 py-2 text-xs">
            <span className="shrink-0 text-slate-500">{label}</span>
            <span className="text-right font-medium text-slate-800 break-all">{value || "—"}</span>
        </div>
    );
}
