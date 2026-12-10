import type { EntityId } from "@/types/api";

export type Teacher = {
  id?: EntityId;
  uuid?: EntityId;
  username: string;
  nama_lengkap?: string;
  full_name?: string;
  name?: string;
  first_name?: string;
  last_name?: string;
  email?: string;
  nip?: string;
  no_hp?: string;
  jenis_kelamin?: string;
  tempat_lahir?: string;
  tanggal_lahir?: string;
  alamat?: string;
  role?: string;
  school_id?: EntityId;
  student_id?: EntityId | null;
  school?: { id?: EntityId; uuid?: EntityId; name: string };
};

export function teacherDisplayName(t: Partial<Teacher>): string {
  if (!t) return "-";
  if (t.nama_lengkap?.trim()) return t.nama_lengkap.trim();
  if (t.full_name?.trim()) return t.full_name.trim();
  if (t.name?.trim()) return t.name.trim();
  const combined = `${t.first_name ?? ""} ${t.last_name ?? ""}`.trim();
  if (combined) return combined;
  return t.username ?? "-";
}
