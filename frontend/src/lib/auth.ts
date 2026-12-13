import { TOKEN_KEY } from "@/lib/constants";

export type CanonicalRole =
  | "super_admin"
  | "admin"
  | "kepsek"
  | "wali_kelas"
  | "guru_mapel"
  | "siswa"
  | "orang_tua";

export const ALL_ROLES: readonly CanonicalRole[] = [
  "super_admin",
  "admin",
  "kepsek",
  "wali_kelas",
  "guru_mapel",
  "siswa",
  "orang_tua",
] as const;

export const SCHOOL_MANAGEABLE_ROLES: readonly CanonicalRole[] = [
  "kepsek",
  "wali_kelas",
  "guru_mapel",
  "siswa",
  "orang_tua",
] as const;

export const TEACHER_ROLES: readonly CanonicalRole[] = [
  "wali_kelas",
  "guru_mapel",
  "kepsek",
] as const;

export const HOMEROOM_ELIGIBLE_ROLES: readonly CanonicalRole[] = [
  "wali_kelas",
  "guru_mapel",
  "admin",
] as const;

export const PRINCIPAL_ELIGIBLE_ROLES: readonly CanonicalRole[] = [
  "kepsek",
  "wali_kelas",
  "guru_mapel",
  "admin",
] as const;

export const ROLE_LABELS: Record<CanonicalRole, string> = {
  super_admin: "Super Admin",
  admin: "Admin Sekolah",
  kepsek: "Kepala Sekolah",
  wali_kelas: "Wali Kelas",
  guru_mapel: "Guru Mapel",
  siswa: "Siswa",
  orang_tua: "Orang Tua",
};

export const ROLE_BADGE_STYLES: Record<CanonicalRole, string> = {
  super_admin: "bg-[#1C1917] text-[#FAF7F2] border-[#1C1917]",
  admin: "bg-[#FFF3EB] text-[#9A3412] border-[#FDBA74]",
  kepsek: "bg-amber-50 text-amber-900 border-amber-300",
  wali_kelas: "bg-orange-50 text-orange-900 border-orange-200",
  guru_mapel: "bg-stone-100 text-stone-800 border-stone-300",
  siswa: "bg-sky-50 text-sky-900 border-sky-200",
  orang_tua: "bg-[#F4EDE2] text-[#57534E] border-[#DDD2C2]",
};

export function normalizeRole(role?: string | null): CanonicalRole | null {
  if (!role) return null;
  const r = role.trim().toLowerCase();
  if (r === "guru") return "guru_mapel";
  if ((ALL_ROLES as readonly string[]).includes(r)) {
    return r as CanonicalRole;
  }
  return null;
}

export function getRoleLabel(role?: string | null): string {
  const norm = normalizeRole(role);
  if (norm) return ROLE_LABELS[norm];
  return role?.trim() || "Pengguna";
}

export function getRoleBadgeStyle(role?: string | null): string {
  const norm = normalizeRole(role);
  if (norm) return ROLE_BADGE_STYLES[norm];
  return "bg-slate-100 text-slate-700 border-slate-200";
}

export function isAdminLike(role?: string | null): boolean {
  const norm = normalizeRole(role);
  return norm === "super_admin" || norm === "admin";
}

export function isTeacherRole(role?: string | null): boolean {
  const norm = normalizeRole(role);
  return norm === "wali_kelas" || norm === "guru_mapel";
}

export function isSchoolOversightRole(role?: string | null): boolean {
  const norm = normalizeRole(role);
  return norm === "super_admin" || norm === "admin" || norm === "kepsek";
}

export function canWriteAcademics(role?: string | null): boolean {
  return isAdminLike(role) || isTeacherRole(role);
}

export function isStudentOrParent(role?: string | null): boolean {
  const norm = normalizeRole(role);
  return norm === "siswa" || norm === "orang_tua";
}

const ROLE_ALLOWED_PATHS: Record<CanonicalRole, readonly string[]> = {
  super_admin: ["*"],
  admin: [
    "/dashboard",
    "/notifications",
    "/kelas",
    "/cbt",
    "/students",
    "/classes",
    "/teaching-assignments",
    "/schedules",
    "/grades",
    "/reports",
    "/subjects",
    "/assessment-types",
    "/structure-types",
    "/report-categories",
    "/curriculum-templates",
    "/teachers",
    "/parent-links",
    "/academics",
    "/excel",
    "/school-profile",
    "/profile",
  ],
  kepsek: [
    "/dashboard",
    "/notifications",
    "/kelas",
    "/cbt",
    "/students",
    "/classes",
    "/teaching-assignments",
    "/schedules",
    "/reports",
    "/school-profile",
    "/profile",
  ],
  wali_kelas: [
    "/dashboard",
    "/notifications",
    "/kelas",
    "/cbt",
    "/students",
    "/teaching-assignments",
    "/schedules",
    "/grades",
    "/reports",
    "/profile",
  ],
  guru_mapel: [
    "/dashboard",
    "/notifications",
    "/kelas",
    "/cbt",
    "/students",
    "/teaching-assignments",
    "/schedules",
    "/grades",
    "/reports",
    "/profile",
  ],
  siswa: ["/dashboard", "/notifications", "/kelas", "/cbt", "/schedules", "/reports", "/profile"],
  orang_tua: [
    "/dashboard",
    "/notifications",
    "/kelas",
    "/cbt",
    "/schedules",
    "/parent-links",
    "/reports",
    "/profile",
  ],
};

export function canAccessPath(role: string | null | undefined, pathname: string): boolean {
  const norm = normalizeRole(role);
  if (!norm) return true;
  if (norm === "super_admin") return true;
  const allowed = ROLE_ALLOWED_PATHS[norm];
  return allowed.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
}

export type AuthClaims = {
  user_id?: string;
  username?: string;
  role?: string;
  school_id?: string;
  exp?: number;
  iss?: string;
  impersonated_by?: string;
  student_id?: string;
  session_id?: string;
  token_scope?: string;
  target_entity_type?: string;
  target_entity_id?: string;
};

export type StoredStudentSession = {
  studentId: string;
  studentName: string;
  nis?: string;
  nisn?: string;
  classId: string;
  className?: string;
  sessionId: string;
  sessionTitle: string;
  sessionType: string;
  targetEntityType?: string | null;
  targetEntityId?: string | null;
  tokenScope?: string | null;
  teachingAssignmentId?: string | null;
  expiresAt: string;
  isTokenSession: true;
};

export const IMPERSONATOR_TOKEN_KEY = "eraport_impersonator_token";
export const ACTIVE_SCHOOL_STORAGE_KEY = "e_raport_active_school_id";
export const REMEMBER_ME_KEY = "eraport_remember_me";
export const STUDENT_SESSION_STORAGE_KEY = "aksarakelas_student_session";

function decodePayload(token: string): AuthClaims | null {
  try {
    const payload = token.split(".")[1];
    if (!payload) return null;
    const normalized = payload.replace(/-/g, "+").replace(/_/g, "/");
    const padded = normalized + "=".repeat((4 - (normalized.length % 4)) % 4);
    const json =
      typeof window !== "undefined"
        ? window.atob(padded)
        : Buffer.from(padded, "base64").toString("utf8");
    return JSON.parse(json) as AuthClaims;
  } catch {
    return null;
  }
}

export const auth = {
  getToken(): string | null {
    if (typeof window === "undefined") return null;
    return localStorage.getItem(TOKEN_KEY) || sessionStorage.getItem(TOKEN_KEY);
  },
  getRememberMe(): boolean {
    if (typeof window === "undefined") return false;
    try {
      const stored = localStorage.getItem(REMEMBER_ME_KEY);
      if (stored !== null) return stored === "true";
      return localStorage.getItem(TOKEN_KEY) !== null;
    } catch {
      return false;
    }
  },
  setRememberMe(rememberMe: boolean) {
    if (typeof window === "undefined") return;
    try {
      localStorage.setItem(REMEMBER_ME_KEY, rememberMe ? "true" : "false");
    } catch {
      // storage unavailable
    }
  },
  setToken(token: string, rememberMe?: boolean) {
    if (typeof window === "undefined") return;
    const prevClaims = this.getClaims();
    const nextClaims = decodePayload(token);
    if (
      prevClaims &&
      (prevClaims.username !== nextClaims?.username ||
        prevClaims.school_id !== nextClaims?.school_id ||
        prevClaims.role !== nextClaims?.role)
    ) {
      localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
    }
    const shouldRemember = rememberMe ?? this.getRememberMe();
    if (rememberMe !== undefined && !this.isImpersonating()) {
      this.setRememberMe(shouldRemember);
    }
    if (shouldRemember) {
      localStorage.setItem(TOKEN_KEY, token);
      sessionStorage.removeItem(TOKEN_KEY);
    } else {
      sessionStorage.setItem(TOKEN_KEY, token);
      localStorage.removeItem(TOKEN_KEY);
    }
  },
  clear() {
    if (typeof window === "undefined") return;
    localStorage.removeItem(TOKEN_KEY);
    sessionStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(REMEMBER_ME_KEY);
    sessionStorage.removeItem(IMPERSONATOR_TOKEN_KEY);
    sessionStorage.removeItem(STUDENT_SESSION_STORAGE_KEY);
    localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
  },
  clearToken() {
    this.clear();
  },
  setStudentSession(meta: StoredStudentSession | null) {
    if (typeof window === "undefined") return;
    try {
      if (!meta) {
        sessionStorage.removeItem(STUDENT_SESSION_STORAGE_KEY);
      } else {
        sessionStorage.setItem(STUDENT_SESSION_STORAGE_KEY, JSON.stringify(meta));
      }
    } catch {
      // storage unavailable
    }
  },
  getStudentSession(): StoredStudentSession | null {
    if (typeof window === "undefined") return null;
    try {
      const raw = sessionStorage.getItem(STUDENT_SESSION_STORAGE_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw) as Partial<StoredStudentSession>;
      if (!parsed || !parsed.sessionId || !parsed.studentId) return null;
      return {
        studentId: parsed.studentId,
        studentName: parsed.studentName || "Siswa",
        nis: parsed.nis,
        nisn: parsed.nisn,
        classId: parsed.classId || "",
        className: parsed.className,
        sessionId: parsed.sessionId,
        sessionTitle: parsed.sessionTitle || "Sesi Belajar",
        sessionType: parsed.sessionType || "lms_class",
        targetEntityType: parsed.targetEntityType ?? null,
        targetEntityId: parsed.targetEntityId ?? null,
        tokenScope: parsed.tokenScope ?? parsed.sessionType ?? null,
        teachingAssignmentId: parsed.teachingAssignmentId ?? null,
        expiresAt: parsed.expiresAt || "",
        isTokenSession: true,
      };
    } catch {
      return null;
    }
  },
  isTokenSession(): boolean {
    const claims = this.getClaims();
    if (claims?.token_scope && claims.token_scope.trim().length > 0) {
      return true;
    }
    return Boolean(this.getStudentSession()?.isTokenSession);
  },
  isCbtExamSession(): boolean {
    const claims = this.getClaims();
    const scope = claims?.token_scope?.trim().toLowerCase();
    if (scope === "cbt_exam") {
      return true;
    }
    const sess = this.getStudentSession();
    return (
      sess?.sessionType?.trim().toLowerCase() === "cbt_exam" ||
      sess?.tokenScope?.trim().toLowerCase() === "cbt_exam"
    );
  },
  getCbtTargetExamId(): string | null {
    const claims = this.getClaims();
    if (claims?.target_entity_id && claims.target_entity_id.trim()) {
      return claims.target_entity_id.trim();
    }
    const sess = this.getStudentSession();
    if (sess?.targetEntityId && sess.targetEntityId.trim()) {
      return sess.targetEntityId.trim();
    }
    return null;
  },
  getStudentId(): string | null {
    return this.getClaims()?.student_id ?? this.getStudentSession()?.studentId ?? null;
  },
  startImpersonation(targetToken: string) {
    if (typeof window === "undefined") return;
    const currentToken = this.getToken();
    if (currentToken && !this.isImpersonating()) {
      sessionStorage.setItem(IMPERSONATOR_TOKEN_KEY, currentToken);
    }
    localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
    this.setToken(targetToken, false);
  },
  stopImpersonation(): boolean {
    if (typeof window === "undefined") return false;
    const originalToken = sessionStorage.getItem(IMPERSONATOR_TOKEN_KEY);
    if (!originalToken) return false;
    localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
    sessionStorage.removeItem(IMPERSONATOR_TOKEN_KEY);
    this.setToken(originalToken, this.getRememberMe());
    return true;
  },
  isImpersonating(): boolean {
    return (
      Boolean(this.getClaims()?.impersonated_by) ||
      (typeof window !== "undefined" && Boolean(sessionStorage.getItem(IMPERSONATOR_TOKEN_KEY)))
    );
  },
  getImpersonatedBy(): string | null {
    return this.getClaims()?.impersonated_by ?? null;
  },
  getClaims(): AuthClaims | null {
    const token = this.getToken();
    if (!token) return null;
    return decodePayload(token);
  },
  getRole(): CanonicalRole | null {
    return normalizeRole(this.getClaims()?.role ?? null);
  },
  getRawRole(): string | null {
    return this.getClaims()?.role ?? null;
  },
  getUserId(): string | null {
    return this.getClaims()?.user_id ?? null;
  },
  getSchoolId(): string | null {
    return this.getClaims()?.school_id ?? null;
  },
  getUsername(): string | null {
    return this.getClaims()?.username ?? null;
  },
  isAuthenticated(): boolean {
    const claims = this.getClaims();
    if (!claims?.exp) return !!this.getToken();
    return claims.exp * 1000 > Date.now();
  },
  isLoggedIn(): boolean {
    return this.isAuthenticated();
  },
  /**
   * Removes `school_id` from a payload object when the current user is NOT a super_admin.
   * Non-super_admin users get their school_id from the JWT context on the backend.
   */
  stripSchoolId<T extends Record<string, unknown>>(payload: T): T {
    if (this.getRole() === "super_admin") return payload;
    const rest = { ...payload };
    delete (rest as Record<string, unknown>).school_id;
    return rest;
  },
};
