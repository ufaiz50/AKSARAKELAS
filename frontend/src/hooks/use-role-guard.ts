"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { auth, normalizeRole } from "@/lib/auth";

/**
 * Redirect ke /dashboard jika role pengguna tidak termasuk dalam allowedRoles.
 * Mendukung normalisasi role kanonis Aksara Kelas (termasuk fallback legacy "guru" -> "guru_mapel").
 */
export function useRoleGuard(allowedRoles: string[]) {
  const router = useRouter();
  const allowedKey = allowedRoles.join(",");

  useEffect(() => {
    const role = auth.getRole();
    if (!role) return;
    const normalizedAllowed = allowedKey
      .split(",")
      .map((r) => normalizeRole(r))
      .filter((r): r is NonNullable<typeof r> => r !== null);
    if (!normalizedAllowed.includes(role)) {
      router.replace("/dashboard");
    }
  }, [router, allowedKey]);
}
