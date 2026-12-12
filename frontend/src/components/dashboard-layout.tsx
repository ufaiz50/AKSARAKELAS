"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { usePathname, useRouter } from "next/navigation";
import {
  AlertTriangle,
  BarChart3,
  BookOpen,
  BookOpenCheck,
  BookText,
  Briefcase,
  Building2,
  CalendarClock,
  CalendarDays,
  ChevronDown,
  ClipboardList,
  Clock,
  FileSpreadsheet,
  FolderTree,
  KeyRound,
  Layers,
  Library,
  Link2,
  LogOut,
  Menu,
  MessageCircle,
  School2,
  ShieldCheck,
  SlidersHorizontal,
  UserCheck,
  UserCog,
  UserRound,
  Users,
  X,
} from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  auth,
  canAccessPath,
  getRoleBadgeStyle,
  getRoleLabel,
  isStudentOrParent,
  type CanonicalRole,
} from "@/lib/auth";
import { api } from "@/lib/api/client";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import { SchoolProvider, useSchool } from "@/context/school-context";
import {
  computeEffectiveGraceUntilIso,
  formatSubscriptionDate,
  getEffectiveSubscriptionStatus,
} from "@/components/subscriptions/subscription-utils";

function formatLicenseDate(iso?: string | null): string {
  const formatted = formatSubscriptionDate(iso);
  return formatted === "-" ? "" : formatted;
}

type SubNavItem = {
  href: string;
  label: string;
  labelForRole?: Partial<Record<CanonicalRole, string>>;
  sdLabel?: string;
  icon: React.ComponentType<{ className?: string }>;
  roles: CanonicalRole[];
  matchPrefixes?: string[];
};

type DomainTab = {
  id: string;
  label: string;
  labelForRole?: Partial<Record<CanonicalRole, string>>;
  roles: CanonicalRole[];
  defaultHref: string;
  items: SubNavItem[];
};

const ALL_7_ROLES: CanonicalRole[] = [
  "super_admin",
  "admin",
  "kepsek",
  "wali_kelas",
  "guru_mapel",
  "siswa",
  "orang_tua",
];

const STAFF_ROLES: CanonicalRole[] = [
  "super_admin",
  "admin",
  "kepsek",
  "wali_kelas",
  "guru_mapel",
];

const STAFF_WRITE_ROLES: CanonicalRole[] = ["super_admin", "admin", "wali_kelas", "guru_mapel"];
const OVERSIGHT_ROLES: CanonicalRole[] = ["super_admin", "admin", "kepsek"];
const ADMIN_ROLES: CanonicalRole[] = ["super_admin", "admin"];

const DOMAIN_TABS: DomainTab[] = [
  {
    id: "beranda",
    label: "Beranda",
    roles: ALL_7_ROLES,
    defaultHref: "/dashboard",
    items: [{ href: "/dashboard", label: "Beranda", icon: BarChart3, roles: ALL_7_ROLES }],
  },
  {
    id: "kelas",
    label: "Kelas Virtual",
    labelForRole: {
      siswa: "Kelas & Jadwal",
      orang_tua: "Kelas & Jadwal",
    },
    roles: ALL_7_ROLES,
    defaultHref: "/kelas",
    items: [
      { href: "/kelas", label: "Ruang Kelas", icon: BookOpen, roles: ALL_7_ROLES },
      { href: "/schedules", label: "Jadwal Pelajaran", icon: CalendarClock, roles: ALL_7_ROLES },
    ],
  },
  {
    id: "cbt",
    label: "CBT & Soal",
    roles: STAFF_ROLES,
    defaultHref: "/cbt/bank",
    items: [
      {
        href: "/cbt/bank",
        label: "Bank Soal",
        icon: Library,
        roles: STAFF_ROLES,
        matchPrefixes: ["/cbt/bank", "/cbt/exams"],
      },
      { href: "/kelas", label: "Ujian di Kelas", icon: BookOpen, roles: STAFF_ROLES },
    ],
  },
  {
    id: "nilai",
    label: "Buku Nilai",
    roles: STAFF_WRITE_ROLES,
    defaultHref: "/grades",
    items: [
      { href: "/grades", label: "Buku Nilai", icon: BookOpenCheck, roles: STAFF_WRITE_ROLES },
      {
        href: "/assessment-types",
        label: "Tipe Penilaian",
        icon: SlidersHorizontal,
        roles: ADMIN_ROLES,
      },
      {
        href: "/structure-types",
        label: "Tipe Struktur",
        icon: FolderTree,
        roles: ADMIN_ROLES,
      },
    ],
  },
  {
    id: "raport",
    label: "E-Raport",
    labelForRole: {
      siswa: "Rapor Saya",
      orang_tua: "Rapor Anak",
    },
    roles: ALL_7_ROLES,
    defaultHref: "/reports",
    items: [
      {
        href: "/reports",
        label: "Rapor Siswa",
        labelForRole: {
          siswa: "Rapor Saya",
          orang_tua: "Rapor Anak",
        },
        icon: ClipboardList,
        roles: ALL_7_ROLES,
      },
      {
        href: "/report-categories",
        label: "Kategori Rapor",
        icon: Layers,
        roles: ADMIN_ROLES,
      },
      {
        href: "/school-profile",
        label: "Profil & Kop Sekolah",
        icon: Building2,
        roles: OVERSIGHT_ROLES,
      },
    ],
  },
  {
    id: "anak",
    label: "Anak Tertaut",
    roles: ["orang_tua"],
    defaultHref: "/parent-links",
    items: [
      {
        href: "/parent-links",
        label: "Anak Tertaut",
        icon: Link2,
        roles: ["orang_tua"],
      },
    ],
  },
  {
    id: "akademik",
    label: "Akademik",
    roles: STAFF_ROLES,
    defaultHref: "/students",
    items: [
      { href: "/academics", label: "Tahun Ajaran", icon: CalendarDays, roles: ADMIN_ROLES },
      {
        href: "/classes",
        label: "Rombel",
        icon: School2,
        roles: OVERSIGHT_ROLES,
        matchPrefixes: ["/classes"],
      },
      {
        href: "/subjects",
        label: "Elemen & Capaian",
        sdLabel: "Mapel & CP",
        icon: BookText,
        roles: ADMIN_ROLES,
      },
      { href: "/students", label: "Siswa", icon: Users, roles: STAFF_ROLES },
      { href: "/teachers", label: "Guru & Akun", icon: UserCog, roles: ADMIN_ROLES },
      {
        href: "/teaching-assignments",
        label: "Penugasan",
        icon: Briefcase,
        roles: STAFF_ROLES,
      },
      {
        href: "/parent-links",
        label: "Tautan Ortu",
        icon: Link2,
        roles: ADMIN_ROLES,
      },
      { href: "/excel", label: "Impor Excel", icon: FileSpreadsheet, roles: ADMIN_ROLES },
      {
        href: "/schools",
        label: "Kelola Sekolah",
        icon: Building2,
        roles: ["super_admin"],
      },
    ],
  },
];

function getBottomNavItems(
  role: CanonicalRole | null,
  isTokenSession = false,
): { href: string; label: string; icon: React.ComponentType<{ className?: string }> }[] {
  if (isTokenSession) {
    return [
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/schedules", label: "Jadwal", icon: CalendarClock },
    ];
  }
  if (role === "siswa") {
    return [
      { href: "/dashboard", label: "Beranda", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/schedules", label: "Jadwal", icon: CalendarClock },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  if (role === "orang_tua") {
    return [
      { href: "/dashboard", label: "Beranda", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/parent-links", label: "Anak", icon: Link2 },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  if (role === "kepsek") {
    return [
      { href: "/dashboard", label: "Beranda", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/classes", label: "Rombel", icon: School2 },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  return [
    { href: "/dashboard", label: "Beranda", icon: BarChart3 },
    { href: "/kelas", label: "Kelas", icon: BookOpen },
    { href: "/grades", label: "Nilai", icon: BookOpenCheck },
    { href: "/reports", label: "Rapor", icon: ClipboardList },
  ];
}

const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function matchesHref(pathname: string, item: SubNavItem): boolean {
  if (item.matchPrefixes && item.matchPrefixes.length > 0) {
    return item.matchPrefixes.some((p) => pathname === p || pathname.startsWith(`${p}/`));
  }
  return pathname === item.href || pathname.startsWith(`${item.href}/`);
}

export function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <SchoolProvider>
      <DashboardLayoutContent>{children}</DashboardLayoutContent>
    </SchoolProvider>
  );
}

function DashboardLayoutContent({ children }: { children: React.ReactNode }) {
  const {
    selectedSchoolId,
    setSelectedSchoolId,
    schools,
    schoolProfile,
    schoolJenjang,
    isSdSmpSma,
    isLoading: schoolsLoading,
  } = useSchool();
  const queryClient = useQueryClient();
  const pathname = usePathname();
  const router = useRouter();
  const isClient = useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);
  const [mobileMenuPathname, setMobileMenuPathname] = useState<string | null>(null);
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  const mobileMenuOpen = mobileMenuPathname === pathname;
  const setMobileMenuOpen = (open: boolean) => {
    setMobileMenuPathname(open ? pathname : null);
  };

  const role = isClient ? auth.getRole() : null;
  const username = isClient ? auth.getUsername() : null;
  const jwtSchoolId = isClient ? auth.getSchoolId() : null;
  const hasToken = isClient && Boolean(auth.getToken());
  const impersonating = isClient ? auth.isImpersonating() : false;
  const impersonatedBy = isClient ? auth.getImpersonatedBy() : null;
  const isTokenSession = isClient ? auth.isTokenSession() : false;
  const isCbtExamSession = isClient ? auth.isCbtExamSession() : false;
  const cbtTargetExamId = isClient ? auth.getCbtTargetExamId() : null;
  const studentSession = isClient ? auth.getStudentSession() : null;
  const [sessionRemainingLabel, setSessionRemainingLabel] = useState<string>("");

  useEffect(() => {
    if (!isTokenSession || !studentSession?.expiresAt) {
      return;
    }
    const updateRemaining = () => {
      const expMs = new Date(studentSession.expiresAt).getTime();
      if (Number.isNaN(expMs)) {
        setSessionRemainingLabel("");
        return;
      }
      const diffSec = Math.max(0, Math.floor((expMs - Date.now()) / 1000));
      if (diffSec <= 0) {
        auth.clear();
        queryClient.clear();
        router.replace("/join?expired=1");
        return;
      }
      const hrs = Math.floor(diffSec / 3600);
      const mins = Math.floor((diffSec % 3600) / 60);
      const secs = diffSec % 60;
      if (hrs > 0) {
        setSessionRemainingLabel(`${hrs}j ${String(mins).padStart(2, "0")}m`);
      } else {
        setSessionRemainingLabel(`${mins}m ${String(secs).padStart(2, "0")}d`);
      }
    };
    updateRemaining();
    const timer = window.setInterval(updateRemaining, 1000);
    return () => window.clearInterval(timer);
  }, [isTokenSession, studentSession?.expiresAt, queryClient, router]);

  // Fetch /me for avatar + display name (skip for student token sessions)
  const { data: meData } = useQuery({
    queryKey: ["me", username ?? "", jwtSchoolId ?? ""],
    enabled: hasToken && !isTokenSession,
    queryFn: async () =>
      (
        await api.get<{
          data: { username: string; nama_lengkap?: string; avatar?: string; role?: string };
        }>("/me")
      ).data.data,
    staleTime: 5 * 60 * 1000,
  });

  // Fetch academic years for active academic badge in topbar
  const { data: yearsData } = useQuery({
    queryKey: ["academic-years-header", selectedSchoolId ?? jwtSchoolId ?? "", username ?? ""],
    enabled: hasToken && !isTokenSession,
    queryFn: async () =>
      (
        await api.get<ListResponse<{ id?: EntityId; year: string; is_active?: boolean }>>(
          `/academic-years?offset=0&limit=50${role === "super_admin" && selectedSchoolId ? `&school_id=${encodeURIComponent(selectedSchoolId)}` : ""}`,
        )
      ).data,
    staleTime: 5 * 60 * 1000,
    retry: false,
  });

  const activeAcademicYear = useMemo(() => {
    const list = yearsData?.data ?? [];
    const active = list.find((y) => y.is_active) ?? list[list.length - 1];
    return active?.year || "T.A. Aktif";
  }, [yearsData]);

  const schoolName = schoolProfile?.school_name || schoolProfile?.name || "Aksara Kelas";
  const subscriptionStatus = schoolProfile?.subscription_status;
  const subscriptionExpiresAt = schoolProfile?.subscription_expires_at;
  const subscriptionGraceUntil = schoolProfile?.subscription_grace_until;
  const formattedSubscriptionExpiry = useMemo(
    () => formatLicenseDate(subscriptionExpiresAt),
    [subscriptionExpiresAt],
  );
  const effectiveGraceUntilIso = useMemo(
    () => computeEffectiveGraceUntilIso(subscriptionExpiresAt, subscriptionGraceUntil),
    [subscriptionExpiresAt, subscriptionGraceUntil],
  );
  const formattedGraceUntil = useMemo(
    () => formatLicenseDate(effectiveGraceUntilIso),
    [effectiveGraceUntilIso],
  );
  const effectiveSubscriptionStatus = useMemo(
    () =>
      getEffectiveSubscriptionStatus(
        subscriptionStatus,
        subscriptionExpiresAt,
        subscriptionGraceUntil,
      ),
    [subscriptionStatus, subscriptionExpiresAt, subscriptionGraceUntil],
  );
  const isSubscriptionExpired = useMemo(() => {
    if (!role || role === "super_admin") return false;
    return effectiveSubscriptionStatus === "expired";
  }, [role, effectiveSubscriptionStatus]);
  const isSubscriptionGrace = useMemo(() => {
    if (!role || role === "super_admin") return false;
    return effectiveSubscriptionStatus === "grace";
  }, [role, effectiveSubscriptionStatus]);

  const whatsappRenewUrl = useMemo(() => {
    const text = encodeURIComponent(
      `Halo Admin Aksara Kelas, kami dari ${schoolName} ingin melakukan perpanjangan lisensi tahunan aplikasi Aksara Kelas.`,
    );
    return `https://wa.me/6281234567890?text=${text}`;
  }, [schoolName]);

  const displayName = isTokenSession
    ? studentSession?.studentName || "Siswa Sesi"
    : meData?.nama_lengkap || username || "Pengguna";
  const avatar = isTokenSession ? "" : meData?.avatar || "";
  const initials = displayName ? displayName.slice(0, 2).toUpperCase() : "AK";

  // 7-role route guard
  useEffect(() => {
    if (!role) return;
    if (isCbtExamSession) {
      const targetPath = cbtTargetExamId ? `/cbt/${encodeURIComponent(cbtTargetExamId)}` : "/cbt";
      const onTargetExam = cbtTargetExamId
        ? pathname === targetPath || pathname === `/cbt/${cbtTargetExamId}`
        : pathname.startsWith("/cbt/");
      if (!onTargetExam) {
        router.replace(targetPath);
      }
      return;
    }
    if (isTokenSession) {
      const allowedTokenPaths = ["/kelas", "/schedules", "/cbt"];
      const ok = allowedTokenPaths.some((p) => pathname === p || pathname.startsWith(`${p}/`));
      if (!ok) {
        const target = studentSession?.teachingAssignmentId
          ? `/kelas/${encodeURIComponent(studentSession.teachingAssignmentId)}`
          : "/kelas";
        router.replace(target);
      }
      return;
    }
    if (!canAccessPath(role, pathname)) {
      router.replace("/dashboard");
    }
  }, [
    pathname,
    role,
    router,
    isTokenSession,
    isCbtExamSession,
    cbtTargetExamId,
    studentSession?.teachingAssignmentId,
  ]);

  // Close profile dropdown when clicking outside
  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setDropdownOpen(false);
      }
    }
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, []);

  const resolveSubLabel = (item: SubNavItem): string => {
    if (role && item.labelForRole?.[role]) {
      return item.labelForRole[role] as string;
    }
    if (isSdSmpSma && item.sdLabel) {
      return item.sdLabel;
    }
    return item.label;
  };

  const resolveDomainLabel = (domain: DomainTab): string => {
    if (role && domain.labelForRole?.[role]) {
      return domain.labelForRole[role] as string;
    }
    return domain.label;
  };

  const visibleDomains = useMemo(() => {
    if (isTokenSession) {
      return [
        {
          id: "kelas",
          label: "Kelas Virtual",
          roles: ALL_7_ROLES,
          defaultHref: "/kelas",
          items: [{ href: "/kelas", label: "Ruang Kelas", icon: BookOpen, roles: ALL_7_ROLES }],
        },
        {
          id: "jadwal",
          label: "Jadwal",
          roles: ALL_7_ROLES,
          defaultHref: "/schedules",
          items: [
            { href: "/schedules", label: "Jadwal Pelajaran", icon: CalendarClock, roles: ALL_7_ROLES },
          ],
        },
      ] satisfies DomainTab[];
    }
    return DOMAIN_TABS.filter((d) => !role || d.roles.includes(role))
      .map((d) => {
        const items = d.items.filter((it) => !role || it.roles.includes(role));
        return {
          ...d,
          defaultHref: items[0]?.href ?? d.defaultHref,
          items,
        };
      })
      .filter((d) => d.items.length > 0);
  }, [role, isTokenSession]);

  const activeDomain = useMemo(() => {
    if (pathname.startsWith("/cbt/bank") || pathname.startsWith("/cbt/exams")) {
      return visibleDomains.find((d) => d.id === "cbt") ?? visibleDomains[0] ?? null;
    }
    if (pathname.startsWith("/kelas") || pathname.startsWith("/schedules")) {
      return (
        visibleDomains.find(
          (d) =>
            (isTokenSession && pathname.startsWith("/schedules") && d.id === "jadwal") ||
            d.id === "kelas",
        ) ?? visibleDomains[0] ?? null
      );
    }
    if (pathname.startsWith("/curriculum-templates")) {
      return visibleDomains.find((d) => d.id === "akademik") ?? visibleDomains[0] ?? null;
    }
    for (const d of visibleDomains) {
      if (d.items.some((item) => matchesHref(pathname, item))) {
        return d;
      }
    }
    return null;
  }, [pathname, visibleDomains, isTokenSession]);

  const showWorkspaceRibbon = Boolean(activeDomain && activeDomain.items.length > 1);

  const bottomNavItems = useMemo(
    () => getBottomNavItems(role, isTokenSession),
    [role, isTokenSession],
  );

  const onStopImpersonation = () => {
    const restored = auth.stopImpersonation();
    queryClient.clear();
    window.location.href = restored ? "/teachers" : "/dashboard";
  };

  const onLogout = async () => {
    const wasTokenSession = auth.isTokenSession();
    if (!wasTokenSession) {
      try {
        await api.post("/logout", {});
      } catch {
        // ignore
      }
    }
    auth.clearToken();
    queryClient.clear();
    router.push(wasTokenSession ? "/join" : "/login");
  };

  const isDistractionFreeCbt =
    isCbtExamSession ||
    (pathname.startsWith("/cbt/") &&
      !pathname.startsWith("/cbt/bank") &&
      !pathname.startsWith("/cbt/exams/"));

  if (isDistractionFreeCbt) {
    return (
      <div className="flex min-h-screen w-full flex-col bg-[#FAF7F2] text-[#1C1917]">
        <header className="no-print sticky top-0 z-30 border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur-md">
          <div className="mx-auto flex h-14 w-full max-w-6xl items-center justify-between gap-3 px-4 sm:px-6">
            <div className="flex min-w-0 items-center gap-2.5">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src="/logo.svg"
                alt="Aksara Kelas"
                className="size-8 shrink-0 rounded-lg object-contain"
              />
              <div className="min-w-0">
                <p className="truncate font-display text-sm font-bold tracking-tight text-[#1C1917]">
                  Aksara Kelas · Mode Ujian CBT
                </p>
                <p className="truncate text-[11px] font-medium text-[#57534E]">
                  {displayName}
                  {studentSession?.sessionTitle ? ` · ${studentSession.sessionTitle}` : ""}
                </p>
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              {isCbtExamSession && sessionRemainingLabel && (
                <span className="hidden items-center gap-1 rounded-lg border border-[#FDBA74] bg-[#FFF3EB] px-2.5 py-1 font-mono text-[11px] font-bold text-[#9A3412] tabular-nums sm:inline-flex">
                  <Clock className="size-3" />
                  Sesi {sessionRemainingLabel}
                </span>
              )}
              {!isCbtExamSession && (
                <Link
                  href="/kelas"
                  className="inline-flex min-h-9 items-center rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#57534E] transition hover:bg-[#F4EDE2] hover:text-[#1C1917]"
                >
                  Kelas Virtual
                </Link>
              )}
              <button
                type="button"
                onClick={onLogout}
                className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#57534E] transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
              >
                <LogOut className="size-3.5" />
                {isTokenSession ? "Keluar Sesi" : "Keluar"}
              </button>
            </div>
          </div>
        </header>
        <main className="flex-1 px-3 py-4 sm:px-6 sm:py-6">
          <div className="mx-auto w-full max-w-6xl">{children}</div>
        </main>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen w-full flex-col bg-[#FAF7F2] text-[#1C1917]">
      {/* Sticky Top Chrome: Banners + Tier 1 Primary Academic Topbar + Tier 2 Contextual Workspace Ribbon */}
      <div className="no-print sticky top-0 z-40">
        {isTokenSession && studentSession && (
          <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-2 border-b border-[#FDBA74] bg-[#FFF3EB] px-4 py-2 text-xs font-semibold text-[#7C2D12] sm:px-6"
          >
            <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
              <span className="inline-flex items-center gap-1.5 rounded-md border border-[#FDBA74] bg-white px-2 py-0.5 text-[11px] font-bold text-[#9A3412]">
                <KeyRound className="size-3" />
                Sesi Token Siswa
              </span>
              <span className="truncate font-bold text-[#1C1917]">
                {studentSession.studentName}
              </span>
              <span className="text-[#C2410C]/50">·</span>
              <span className="truncate text-[#9A3412]">{studentSession.sessionTitle}</span>
              {sessionRemainingLabel && (
                <span className="inline-flex items-center gap-1 rounded-md bg-white/80 px-2 py-0.5 font-mono text-[11px] font-bold text-[#9A3412] tabular-nums ring-1 ring-[#FDBA74]">
                  <Clock className="size-3" />
                  Sisa {sessionRemainingLabel}
                </span>
              )}
            </div>
            <button
              type="button"
              onClick={onLogout}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-[#FDBA74] bg-white px-2.5 py-1 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFEDD5]"
            >
              <LogOut className="size-3.5" />
              Keluar Sesi
            </button>
          </div>
        )}

        {impersonating && (
          <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-400/60 bg-amber-300/95 px-4 py-1.5 text-xs font-semibold text-[#1C1917] sm:px-6 sm:py-2 sm:text-sm"
          >
            <div className="flex min-w-0 items-center gap-2">
              <UserCheck className="size-4 shrink-0" />
              <span className="min-w-0">
                Mode Pendampingan: Masuk sebagai {displayName} ({getRoleLabel(role)} · @
                {username ?? "-"})
                {impersonatedBy ? ` oleh @${impersonatedBy}` : ""}
              </span>
            </div>
            <button
              type="button"
              onClick={onStopImpersonation}
              className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#1C1917] px-3 py-1.5 text-xs font-semibold text-[#FAF7F2] transition duration-150 hover:bg-[#292524] sm:w-auto"
            >
              <LogOut className="size-3.5" />
              Kembali ke Akun Admin
            </button>
          </div>
        )}

        {/* TIER 1 — Primary Academic Topbar */}
        <header className="border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur-md">
          <div className="mx-auto flex h-16 w-full max-w-[1600px] items-center justify-between gap-3 px-4 sm:px-6">
            {/* Left: Terracotta Logo + Fraunces Wordmark + Jenjang Badge */}
            <div className="flex min-w-0 items-center gap-3">
              <button
                type="button"
                onClick={() => setMobileMenuOpen(true)}
                className="inline-flex size-10 shrink-0 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-[#1C1917] transition hover:bg-[#F4EDE2] lg:hidden"
                aria-label="Buka navigasi"
              >
                <Menu className="size-5" />
              </button>

              <Link
                href={isTokenSession ? "/kelas" : "/dashboard"}
                className="flex min-w-0 items-center gap-2.5"
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src="/logo.svg"
                  alt="Aksara Kelas"
                  className="size-9 shrink-0 rounded-xl object-contain shadow-xs"
                />
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="truncate font-display text-[17px] font-bold tracking-tight text-[#1C1917]">
                      Aksara Kelas
                    </span>
                    {schoolJenjang && (
                      <span className="hidden shrink-0 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10.5px] font-bold tracking-wide text-[#9A3412] sm:inline-flex">
                        {schoolJenjang}
                      </span>
                    )}
                  </div>
                  <div className="hidden max-w-[200px] truncate text-[11px] font-medium text-[#57534E] xl:block">
                    {schoolName}
                  </div>
                </div>
              </Link>
            </div>

            {/* Center: Desktop Domain Tabs (Top-Level Navigation — ZERO left sidebar) */}
            <nav
              aria-label="Navigasi utama"
              className="hidden h-full items-center gap-1 lg:flex"
            >
              {visibleDomains.map((domain) => {
                const isActive = activeDomain?.id === domain.id;
                return (
                  <Link
                    key={domain.id}
                    href={domain.defaultHref}
                    aria-current={isActive ? "page" : undefined}
                    className={`relative inline-flex h-full items-center px-3.5 text-[13.5px] font-semibold transition-colors ${
                      isActive
                        ? "text-[#9A3412]"
                        : "text-[#57534E] hover:text-[#1C1917]"
                    }`}
                  >
                    <span>{resolveDomainLabel(domain)}</span>
                    {isActive && (
                      <span
                        aria-hidden="true"
                        className="absolute inset-x-2.5 bottom-0 h-[2.5px] rounded-t-full bg-[#C2410C]"
                      />
                    )}
                  </Link>
                );
              })}
            </nav>

            {/* Right: School Switcher (super_admin), T.A. Pill, License Status, User Profile Popover */}
            <div className="flex shrink-0 items-center gap-2">
              {role === "super_admin" && !pathname.startsWith("/schools") && (
                <label className="hidden items-center gap-2 rounded-xl border border-[#E7DFD3] bg-white px-2.5 py-1.5 md:flex">
                  <Building2 className="size-4 text-[#C2410C]" />
                  <span className="sr-only">Pilih Sekolah</span>
                  <select
                    aria-label="Pilih Sekolah"
                    value={selectedSchoolId ?? ""}
                    disabled={schoolsLoading}
                    onChange={(event) => setSelectedSchoolId(event.target.value || null)}
                    className="max-w-40 bg-transparent text-xs font-semibold text-[#1C1917] outline-none"
                  >
                    <option value="">- Semua Sekolah -</option>
                    {schools.map((school) => (
                      <option key={getEntityId(school)} value={getEntityId(school)}>
                        {school.name}
                      </option>
                    ))}
                  </select>
                </label>
              )}

              {/* Active Academic Year Pill */}
              {!isTokenSession && (
                <div className="hidden items-center gap-1.5 rounded-full border border-[#E7DFD3] bg-white px-3 py-1 text-xs font-semibold text-[#57534E] tabular-nums xl:inline-flex">
                  <CalendarDays className="size-3.5 text-[#B45309]" />
                  <span>{activeAcademicYear}</span>
                </div>
              )}

              {/* Active Subscription Badge (Staff only) */}
              {role &&
                role !== "super_admin" &&
                !isStudentOrParent(role) &&
                (formattedSubscriptionExpiry || isSubscriptionExpired || isSubscriptionGrace) && (
                  <div
                    title={
                      isSubscriptionGrace && formattedGraceUntil
                        ? `${schoolProfile?.subscription_plan || "Paket Tahunan"} — Masa tenggang s.d. ${formattedGraceUntil}`
                        : schoolProfile?.subscription_plan || "Paket Tahunan"
                    }
                    className={`hidden items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold tabular-nums 2xl:inline-flex ${
                      isSubscriptionExpired
                        ? "border-rose-200 bg-rose-50 text-rose-700"
                        : isSubscriptionGrace
                          ? "border-amber-300 bg-amber-50 text-amber-900"
                          : effectiveSubscriptionStatus === "trial"
                            ? "border-sky-200 bg-sky-50 text-sky-800"
                            : "border-[#E7DFD3] bg-[#F4EDE2] text-[#57534E]"
                    }`}
                  >
                    {isSubscriptionExpired ? (
                      <AlertTriangle className="size-3.5 text-rose-600" />
                    ) : isSubscriptionGrace ? (
                      <AlertTriangle className="size-3.5 text-amber-600" />
                    ) : (
                      <ShieldCheck className="size-3.5 text-[#B45309]" />
                    )}
                    <span>
                      {isSubscriptionExpired
                        ? "Lisensi Kedaluwarsa"
                        : isSubscriptionGrace
                          ? formattedGraceUntil
                            ? `Tenggang s.d. ${formattedGraceUntil}`
                            : "Masa Tenggang"
                          : `s.d. ${formattedSubscriptionExpiry}`}
                    </span>
                  </div>
                )}

              {/* User Profile Dropdown */}
              <div className="relative" ref={dropdownRef}>
                <button
                  type="button"
                  onClick={() => setDropdownOpen((v) => !v)}
                  className="flex items-center gap-2 rounded-xl border border-[#E7DFD3] bg-white py-1.5 pl-1.5 pr-2.5 text-left transition duration-150 hover:border-[#D6CBB9] hover:bg-[#FAF7F2]"
                >
                  <div className="flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-full bg-[#C2410C] text-xs font-bold text-white">
                    {avatar ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={avatar} alt="avatar" className="size-full object-cover" />
                    ) : (
                      initials
                    )}
                  </div>
                  <div className="hidden max-w-[130px] sm:block">
                    <div className="truncate text-xs font-semibold leading-tight text-[#1C1917]">
                      {displayName}
                    </div>
                    <div className="truncate text-[11px] font-medium leading-tight text-[#57534E]">
                      {getRoleLabel(role)}
                    </div>
                  </div>
                  <ChevronDown className="size-3.5 text-[#78716C]" />
                </button>

                {dropdownOpen && (
                  <div className="absolute right-0 z-50 mt-2 w-60 rounded-2xl border border-[#E7DFD3] bg-white py-2 shadow-xl shadow-stone-900/10">
                    <div className="border-b border-[#F4EDE2] px-4 py-2.5">
                      <div className="truncate text-sm font-bold text-[#1C1917]">{displayName}</div>
                      <div className="mt-1 flex flex-wrap items-center gap-1.5">
                        <span
                          className={`inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-semibold leading-none ${getRoleBadgeStyle(role)}`}
                        >
                          {getRoleLabel(role)}
                        </span>
                        {!isTokenSession && (
                          <span className="text-[11px] font-medium text-[#78716C] tabular-nums">
                            {activeAcademicYear}
                          </span>
                        )}
                      </div>
                    </div>
                    {!isTokenSession && (
                      <>
                        <Link
                          href="/profile"
                          onClick={() => setDropdownOpen(false)}
                          className="flex items-center gap-2.5 px-4 py-2.5 text-sm font-medium text-[#1C1917] transition hover:bg-[#FAF7F2]"
                        >
                          <UserRound className="size-4 text-[#78716C]" />
                          Profil Saya
                        </Link>
                        <hr className="my-1 border-[#F4EDE2]" />
                      </>
                    )}
                    <button
                      type="button"
                      onClick={onLogout}
                      className="flex w-full items-center gap-2.5 px-4 py-2.5 text-sm font-semibold text-rose-700 transition hover:bg-rose-50"
                    >
                      <LogOut className="size-4" />
                      {isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
                    </button>
                  </div>
                )}
              </div>
            </div>
          </div>
        </header>

        {/* TIER 2 — Contextual Workspace Ribbon (only when active domain has multiple sub-pages) */}
        {showWorkspaceRibbon && activeDomain && (
          <div className="border-b border-[#E7DFD3] bg-white/95 backdrop-blur-sm">
            <div className="mx-auto flex w-full max-w-[1600px] items-center gap-1.5 overflow-x-auto px-4 py-2 sm:px-6">
              <span className="mr-1 hidden shrink-0 text-[11px] font-bold uppercase tracking-wider text-[#78716C] md:inline">
                {resolveDomainLabel(activeDomain)}
              </span>
              <span className="mr-1 hidden text-[#D6CBB9] md:inline">/</span>
              {activeDomain.items.map((item) => {
                const isItemActive =
                  matchesHref(pathname, item) &&
                  !(activeDomain.id === "cbt" && item.href === "/kelas");
                const Icon = item.icon;
                return (
                  <Link
                    key={`${activeDomain.id}-${item.href}`}
                    href={item.href}
                    aria-current={isItemActive ? "page" : undefined}
                    className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-semibold transition duration-150 ${
                      isItemActive
                        ? "bg-[#FFF3EB] text-[#9A3412] ring-1 ring-[#FDBA74]"
                        : "text-[#57534E] hover:bg-[#FAF7F2] hover:text-[#1C1917]"
                    }`}
                  >
                    <Icon
                      className={`size-3.5 ${
                        isItemActive ? "text-[#C2410C]" : "text-[#78716C]"
                      }`}
                    />
                    <span>{resolveSubLabel(item)}</span>
                  </Link>
                );
              })}
            </div>
          </div>
        )}

        {/* Grace Period Warning Banner (non-blocking, staff only) */}
        {isSubscriptionGrace && !isSubscriptionExpired && !isStudentOrParent(role) && (
          <div
            role="status"
            className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-200 bg-amber-50 px-4 py-2 text-xs font-semibold text-amber-950 sm:px-6 sm:text-sm"
          >
            <div className="flex min-w-0 items-center gap-2">
              <AlertTriangle className="size-4 shrink-0 text-amber-600" />
              <span className="min-w-0">
                Masa aktif langganan sekolah telah berakhir dan kini dalam <b>Masa Tenggang</b>
                {formattedGraceUntil ? ` hingga ${formattedGraceUntil}` : " (30 hari)"}. Aplikasi
                masih dapat digunakan — segera perpanjang agar akses tidak terkunci ke Mode Baca
                Saja.
              </span>
            </div>
            <a
              href={whatsappRenewUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#B45309] px-3 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-[#92400E] sm:w-auto"
            >
              <MessageCircle className="size-3.5" />
              Perpanjang via WhatsApp
            </a>
          </div>
        )}

        {/* Expired Subscription Banner */}
        {isSubscriptionExpired && !isStudentOrParent(role) && (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-2 border-b border-rose-200 bg-rose-50 px-4 py-2 text-xs font-semibold text-rose-900 sm:px-6 sm:text-sm"
          >
            <div className="flex min-w-0 items-center gap-2">
              <AlertTriangle className="size-4 shrink-0 text-rose-600" />
              <span className="min-w-0">
                Masa aktif langganan sekolah telah berakhir (Mode Baca Saja). Hubungi pengelola
                untuk perpanjangan.
              </span>
            </div>
            <a
              href={whatsappRenewUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-[#9A3412] sm:w-auto"
            >
              <MessageCircle className="size-3.5" />
              Perpanjang via WhatsApp
            </a>
          </div>
        )}
      </div>

      {/* Mobile Navigation Sheet (< lg only — ZERO desktop sidebar) */}
      {mobileMenuOpen && (
        <div className="no-print fixed inset-0 z-50 lg:hidden">
          <div
            className="fixed inset-0 bg-[#1C1917]/45 backdrop-blur-xs"
            onClick={() => setMobileMenuOpen(false)}
          />
          <div className="fixed inset-y-0 left-0 flex w-80 max-w-[88vw] flex-col border-r border-[#E7DFD3] bg-[#FAF7F2] shadow-2xl">
            <div className="flex h-16 shrink-0 items-center justify-between border-b border-[#E7DFD3] bg-white px-4">
              <Link
                href={isTokenSession ? "/kelas" : "/dashboard"}
                onClick={() => setMobileMenuOpen(false)}
                className="flex min-w-0 items-center gap-2.5"
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src="/logo.svg"
                  alt="Aksara Kelas"
                  className="size-8 shrink-0 rounded-xl object-contain"
                />
                <div className="min-w-0">
                  <div className="truncate font-display text-base font-bold text-[#1C1917]">
                    Aksara Kelas
                  </div>
                  <div className="truncate text-[11px] font-medium text-[#57534E]">
                    {schoolName}
                  </div>
                </div>
              </Link>
              <button
                type="button"
                onClick={() => setMobileMenuOpen(false)}
                className="inline-flex size-9 items-center justify-center rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:text-[#1C1917]"
                aria-label="Tutup menu"
              >
                <X className="size-5" />
              </button>
            </div>

            <div className="flex-1 space-y-5 overflow-y-auto px-4 py-4">
              {role === "super_admin" && !pathname.startsWith("/schools") && (
                <label className="flex items-center gap-2 rounded-xl border border-[#E7DFD3] bg-white px-3 py-2.5">
                  <Building2 className="size-4 shrink-0 text-[#C2410C]" />
                  <span className="sr-only">Pilih Sekolah (menu seluler)</span>
                  <select
                    aria-label="Pilih Sekolah (menu seluler)"
                    value={selectedSchoolId ?? ""}
                    disabled={schoolsLoading}
                    onChange={(event) => setSelectedSchoolId(event.target.value || null)}
                    className="min-w-0 flex-1 bg-transparent text-xs font-semibold text-[#1C1917] outline-none"
                  >
                    <option value="">- Semua Sekolah -</option>
                    {schools.map((school) => (
                      <option key={getEntityId(school)} value={getEntityId(school)}>
                        {school.name}
                      </option>
                    ))}
                  </select>
                </label>
              )}

              {visibleDomains.map((domain) => (
                <div key={domain.id}>
                  <div className="mb-1.5 px-2 text-[11px] font-bold uppercase tracking-wider text-[#78716C]">
                    {resolveDomainLabel(domain)}
                  </div>
                  <nav className="space-y-1">
                    {domain.items.map((item) => {
                      const active =
                        matchesHref(pathname, item) &&
                        !(domain.id === "cbt" && item.href === "/kelas");
                      const Icon = item.icon;
                      return (
                        <Link
                          key={`${domain.id}-${item.href}`}
                          href={item.href}
                          onClick={() => setMobileMenuOpen(false)}
                          className={`flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-semibold transition ${
                            active
                              ? "bg-[#C2410C] text-white shadow-xs"
                              : "text-[#1C1917] hover:bg-white"
                          }`}
                        >
                          <Icon
                            className={`size-4 shrink-0 ${
                              active ? "text-white" : "text-[#78716C]"
                            }`}
                          />
                          <span className="truncate">{resolveSubLabel(item)}</span>
                        </Link>
                      );
                    })}
                  </nav>
                </div>
              ))}
            </div>

            <div className="shrink-0 border-t border-[#E7DFD3] bg-white p-4">
              <div className="flex items-center gap-3">
                <div className="flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-full bg-[#C2410C] text-xs font-bold text-white">
                  {avatar ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={avatar} alt="avatar" className="size-full object-cover" />
                  ) : (
                    initials
                  )}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-bold text-[#1C1917]">{displayName}</div>
                  <div className="mt-0.5 text-xs font-medium text-[#57534E]">
                    {getRoleLabel(role)}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Main Content Workspace */}
      <main className="flex-1 px-4 py-5 pb-24 sm:px-6 sm:py-6 sm:pb-24 lg:px-8 lg:py-7 lg:pb-10">
        <div className="mx-auto w-full max-w-[1600px]">{children}</div>
      </main>

      {/* Mobile Bottom Navigation (< lg) */}
      <nav
        aria-label="Navigasi cepat"
        className="no-print fixed inset-x-0 bottom-0 z-30 flex items-center justify-around border-t border-[#E7DFD3] bg-[#FAF7F2]/95 px-1.5 py-1.5 backdrop-blur-md lg:hidden"
      >
        {bottomNavItems.map((item) => {
          const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
          const Icon = item.icon;
          return (
            <Link
              key={item.href}
              href={item.href}
              aria-current={active ? "page" : undefined}
              className={`flex min-h-12 min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl px-1 py-1 text-[11px] font-semibold transition duration-150 ${
                active
                  ? "bg-[#FFF3EB] text-[#9A3412]"
                  : "text-[#57534E] hover:bg-white hover:text-[#9A3412]"
              }`}
            >
              <Icon className="size-5 shrink-0" />
              <span className="truncate">{item.label}</span>
            </Link>
          );
        })}
        <button
          type="button"
          onClick={() => setMobileMenuOpen(true)}
          className="flex min-h-12 min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl px-1 py-1 text-[11px] font-semibold text-[#57534E] transition duration-150 hover:bg-white hover:text-[#9A3412]"
        >
          <Menu className="size-5 shrink-0" />
          <span className="truncate">Menu</span>
        </button>
      </nav>
    </div>
  );
}
