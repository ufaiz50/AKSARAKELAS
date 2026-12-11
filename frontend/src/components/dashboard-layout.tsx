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
  Link2,
  LogOut,
  Menu,
  MessageCircle,
  PanelLeftClose,
  PanelLeftOpen,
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

type MenuItem = {
  href: string;
  label: string;
  labelForRole?: Partial<Record<CanonicalRole, string>>;
  sdLabel?: string;
  icon: React.ComponentType<{ className?: string }>;
  roles: CanonicalRole[];
};

type MenuSection = {
  title: string;
  items: MenuItem[];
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

const menuSections: MenuSection[] = [
  {
    title: "Akademik",
    items: [
      { href: "/dashboard", label: "Dasbor", icon: BarChart3, roles: ALL_7_ROLES },
      { href: "/kelas", label: "Kelas Virtual", icon: BookOpen, roles: ALL_7_ROLES },
      { href: "/schedules", label: "Jadwal Pelajaran", icon: CalendarClock, roles: ALL_7_ROLES },
      {
        href: "/teaching-assignments",
        label: "Penugasan Guru",
        icon: Briefcase,
        roles: STAFF_ROLES,
      },
      { href: "/students", label: "Data Siswa", icon: Users, roles: STAFF_ROLES },
      { href: "/classes", label: "Kelas & Rombel", icon: School2, roles: OVERSIGHT_ROLES },
    ],
  },
  {
    title: "Penilaian & Rapor",
    items: [
      {
        href: "/grades",
        label: "Input Penilaian",
        icon: BookOpenCheck,
        roles: STAFF_WRITE_ROLES,
      },
      {
        href: "/reports",
        label: "Cetak & Rapor",
        labelForRole: {
          siswa: "Rapor Saya",
          orang_tua: "Rapor Anak",
        },
        icon: ClipboardList,
        roles: ALL_7_ROLES,
      },
      {
        href: "/subjects",
        label: "Elemen & Capaian",
        sdLabel: "Mata Pelajaran & CP",
        icon: BookText,
        roles: ADMIN_ROLES,
      },
    ],
  },
  {
    title: "Master Data",
    items: [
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
      {
        href: "/report-categories",
        label: "Kategori Rapor",
        icon: Layers,
        roles: ADMIN_ROLES,
      },
    ],
  },
  {
    title: "Administrasi Sekolah",
    items: [
      {
        href: "/teachers",
        label: "Pengguna & Pendidik",
        icon: UserCog,
        roles: ADMIN_ROLES,
      },
      {
        href: "/parent-links",
        label: "Tautan Orang Tua",
        labelForRole: {
          orang_tua: "Anak Tertaut",
        },
        icon: Link2,
        roles: ["super_admin", "admin", "orang_tua"],
      },
      {
        href: "/academics",
        label: "Tahun Akademik",
        icon: CalendarDays,
        roles: ADMIN_ROLES,
      },
      {
        href: "/excel",
        label: "Import / Export",
        icon: FileSpreadsheet,
        roles: ADMIN_ROLES,
      },
      {
        href: "/school-profile",
        label: "Profil Sekolah",
        icon: Building2,
        roles: OVERSIGHT_ROLES,
      },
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
      { href: "/dashboard", label: "Dasbor", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/schedules", label: "Jadwal", icon: CalendarClock },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  if (role === "orang_tua") {
    return [
      { href: "/dashboard", label: "Dasbor", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/parent-links", label: "Anak", icon: Link2 },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  if (role === "kepsek") {
    return [
      { href: "/dashboard", label: "Dasbor", icon: BarChart3 },
      { href: "/kelas", label: "Kelas", icon: BookOpen },
      { href: "/classes", label: "Rombel", icon: School2 },
      { href: "/reports", label: "Rapor", icon: ClipboardList },
    ];
  }
  return [
    { href: "/dashboard", label: "Dasbor", icon: BarChart3 },
    { href: "/kelas", label: "Kelas", icon: BookOpen },
    { href: "/grades", label: "Penilaian", icon: BookOpenCheck },
    { href: "/reports", label: "Rapor", icon: ClipboardList },
  ];
}

const SIDEBAR_STORAGE_KEY = "eraport_sidebar_collapsed";

const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function readSavedSidebarCollapsed(): boolean {
  try {
    return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === "true";
  } catch {
    return false;
  }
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
  const [sidebarOverride, setSidebarOverride] = useState<boolean | null>(null);
  const [mobileMenuPathname, setMobileMenuPathname] = useState<string | null>(null);
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  const sidebarCollapsed = sidebarOverride ?? (isClient ? readSavedSidebarCollapsed() : false);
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

  const toggleSidebar = () => {
    const next = !sidebarCollapsed;
    setSidebarOverride(next);
    try {
      window.localStorage.setItem(SIDEBAR_STORAGE_KEY, String(next));
    } catch {
      // ignore localStorage errors
    }
  };

  // Fetch /me for avatar + display name (skip for student token sessions, which have no users row)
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

  // Fetch academic years for active academic badge in header (skip for student token sessions)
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
    if (isTokenSession) {
      const allowedTokenPaths = ["/kelas", "/schedules"];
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
  }, [pathname, role, router, isTokenSession, studentSession?.teachingAssignmentId]);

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

  const resolveItemLabel = (item: MenuItem): string => {
    if (role && item.labelForRole?.[role]) {
      return item.labelForRole[role] as string;
    }
    if (isSdSmpSma && item.sdLabel) {
      return item.sdLabel;
    }
    return item.label;
  };

  const filteredSections = useMemo(() => {
    if (isTokenSession) {
      return [
        {
          title: "Sesi Belajar",
          items: [
            { href: "/kelas", label: "Kelas Virtual", icon: BookOpen, roles: ALL_7_ROLES },
            { href: "/schedules", label: "Jadwal Pelajaran", icon: CalendarClock, roles: ALL_7_ROLES },
          ],
        },
      ];
    }
    return menuSections
      .map((section) => ({
        ...section,
        items: section.items.filter((item) => !role || item.roles.includes(role)),
      }))
      .filter((section) => section.items.length > 0);
  }, [role, isTokenSession]);

  const bottomNavItems = useMemo(
    () => getBottomNavItems(role, isTokenSession),
    [role, isTokenSession],
  );

  const currentPageLabel = useMemo(() => {
    for (const sec of menuSections) {
      for (const item of sec.items) {
        if (pathname === item.href || pathname.startsWith(`${item.href}/`)) {
          return resolveItemLabel(item);
        }
      }
    }
    if (pathname.startsWith("/profile")) return "Profil Saya";
    return "Aksara Kelas";
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname, role, isSdSmpSma]);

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

  return (
    <div className="flex min-h-screen w-full bg-slate-50 text-slate-900">
      {/* Mobile Sidebar Backdrop */}
      {mobileMenuOpen && (
        <div
          className="no-print fixed inset-0 z-40 bg-slate-900/40 backdrop-blur-xs lg:hidden"
          onClick={() => setMobileMenuOpen(false)}
        />
      )}

      {/* Unified Left Sidebar */}
      <aside
        className={`no-print fixed inset-y-0 left-0 z-50 flex flex-col border-r border-slate-200/90 bg-white transition-all duration-200 ease-out lg:sticky lg:top-0 lg:z-30 lg:h-screen ${
          sidebarCollapsed ? "lg:w-[72px]" : "lg:w-64"
        } ${mobileMenuOpen ? "w-64 translate-x-0 shadow-2xl" : "-translate-x-full lg:translate-x-0"}`}
      >
        {/* Brand Header */}
        <div
          className={`flex h-16 shrink-0 items-center border-b border-slate-100 px-4 ${
            sidebarCollapsed ? "lg:justify-center lg:px-2" : "justify-between"
          }`}
        >
          <Link href={isTokenSession ? "/kelas" : "/dashboard"} className="flex min-w-0 items-center gap-3">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/logo.svg"
              alt="Aksara Kelas"
              className="size-9 shrink-0 rounded-xl object-contain"
            />
            <div
              className={`min-w-0 transition-opacity duration-150 ${
                sidebarCollapsed ? "lg:hidden" : "block"
              }`}
            >
              <div className="truncate text-[15px] font-bold tracking-tight text-slate-900">
                Aksara Kelas
              </div>
              <div className="truncate text-xs font-medium text-slate-500">
                {schoolJenjang ? `Jenjang ${schoolJenjang} · Kurikulum Merdeka` : "Kurikulum Merdeka"}
              </div>
            </div>
          </Link>

          <button
            type="button"
            onClick={() => setMobileMenuOpen(false)}
            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100 lg:hidden"
            aria-label="Tutup menu"
          >
            <X className="size-5" />
          </button>
        </div>

        {/* Navigation Groups */}
        <div className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
          {role === "super_admin" && !pathname.startsWith("/schools") && (
            <label className="flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50/80 px-2.5 py-2 md:hidden">
              <Building2 className="size-4 shrink-0 text-emerald-600" />
              <span className="sr-only">Pilih Sekolah (menu seluler)</span>
              <select
                aria-label="Pilih Sekolah (menu seluler)"
                value={selectedSchoolId ?? ""}
                disabled={schoolsLoading}
                onChange={(event) => setSelectedSchoolId(event.target.value || null)}
                className="min-w-0 flex-1 bg-transparent text-xs font-semibold text-slate-700 outline-none"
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
          {filteredSections.map((section) => (
            <div key={section.title}>
              <div
                className={`mb-1.5 px-2.5 text-[11px] font-bold uppercase tracking-wider text-slate-400 ${
                  sidebarCollapsed ? "lg:hidden" : "block"
                }`}
              >
                {section.title}
              </div>
              <nav className="space-y-1">
                {section.items.map((item) => (
                  <NavItem
                    key={item.href}
                    href={item.href}
                    label={resolveItemLabel(item)}
                    pathname={pathname}
                    icon={item.icon}
                    collapsed={sidebarCollapsed}
                  />
                ))}
              </nav>
            </div>
          ))}
        </div>

        {/* Bottom User Profile & Collapse Trigger */}
        <div className="shrink-0 space-y-2 border-t border-slate-100 p-3">
          <div
            className={`flex items-center gap-2.5 rounded-xl border border-slate-200/70 bg-slate-50/80 p-2.5 ${
              sidebarCollapsed ? "lg:justify-center lg:p-2" : ""
            }`}
          >
            <div className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-full bg-emerald-700 text-xs font-bold text-white">
              {avatar ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img src={avatar} alt="avatar" className="size-full object-cover" />
              ) : (
                initials
              )}
            </div>
            <div className={`min-w-0 flex-1 ${sidebarCollapsed ? "lg:hidden" : "block"}`}>
              <div className="truncate text-sm font-semibold text-slate-800">{displayName}</div>
              <div className="mt-0.5 flex items-center">
                <span
                  className={`inline-flex items-center rounded-md border px-1.5 py-0.5 text-[11px] font-semibold leading-none ${getRoleBadgeStyle(role)}`}
                >
                  {getRoleLabel(role)}
                </span>
              </div>
            </div>
          </div>

          <button
            type="button"
            onClick={toggleSidebar}
            title={
              sidebarCollapsed
                ? "Buka Sidebar (Perluas Menu)"
                : "Kecilkan Sidebar (Perluas Area Kerja)"
            }
            className="hidden w-full items-center justify-center gap-2 rounded-xl border border-slate-200/80 bg-white px-3 py-2 text-xs font-semibold text-slate-600 transition duration-150 hover:bg-slate-50 hover:text-emerald-700 lg:flex"
          >
            {sidebarCollapsed ? (
              <PanelLeftOpen className="size-4 text-emerald-700" />
            ) : (
              <>
                <PanelLeftClose className="size-4 text-slate-500" />
                <span>Sembunyikan Sidebar</span>
              </>
            )}
          </button>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="no-print sticky top-0 z-30">
          {isTokenSession && studentSession && (
            <div
              role="status"
              className="flex flex-wrap items-center justify-between gap-2 border-b border-indigo-200 bg-indigo-50 px-4 py-2 text-xs font-semibold text-indigo-950 sm:px-6"
            >
              <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                <span className="inline-flex items-center gap-1.5 rounded-md border border-indigo-200 bg-white px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                  <KeyRound className="size-3" />
                  Sesi Token Siswa
                </span>
                <span className="truncate font-bold text-slate-900">
                  {studentSession.studentName}
                </span>
                <span className="text-indigo-400">·</span>
                <span className="truncate text-indigo-900">{studentSession.sessionTitle}</span>
                {sessionRemainingLabel && (
                  <span className="inline-flex items-center gap-1 rounded-md bg-indigo-100/90 px-2 py-0.5 text-[11px] font-bold text-indigo-900 tabular-nums">
                    <Clock className="size-3" />
                    Sisa {sessionRemainingLabel}
                  </span>
                )}
              </div>
              <button
                type="button"
                onClick={onLogout}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-indigo-300 bg-white px-2.5 py-1 text-xs font-semibold text-indigo-900 transition hover:bg-indigo-100"
              >
                <LogOut className="size-3.5" />
                Keluar Sesi
              </button>
            </div>
          )}

          {impersonating && (
            <div
              role="status"
              className="flex flex-wrap items-center justify-between gap-2 bg-amber-400 px-4 py-1.5 text-xs font-semibold text-slate-950 sm:px-6 sm:py-2 sm:text-sm"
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
                className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-slate-950 px-3 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-slate-800 sm:w-auto"
              >
                <LogOut className="size-3.5" />
                Kembali ke Akun Admin
              </button>
            </div>
          )}

          {/* Unified Top Header */}
          <header className="flex h-16 shrink-0 items-center justify-between border-b border-slate-200/90 bg-white/95 px-4 backdrop-blur-md sm:px-6">
            <div className="flex min-w-0 items-center gap-3">
              <button
                type="button"
                onClick={() => setMobileMenuOpen(true)}
                className="inline-flex size-9 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-700 hover:bg-slate-50 lg:hidden"
                aria-label="Buka navigasi"
              >
                <Menu className="size-5" />
              </button>

              <button
                type="button"
                onClick={toggleSidebar}
                title={
                  sidebarCollapsed
                    ? "Tampilkan Menu Sidebar"
                    : "Sembunyikan Menu Sidebar (Layar Lebar)"
                }
                className="hidden size-9 items-center justify-center rounded-xl border border-slate-200/90 bg-white text-slate-600 transition duration-150 hover:border-emerald-200 hover:bg-emerald-50/50 hover:text-emerald-700 lg:inline-flex"
                aria-label="Toggle Sidebar"
              >
                {sidebarCollapsed ? (
                  <PanelLeftOpen className="size-4" />
                ) : (
                  <PanelLeftClose className="size-4" />
                )}
              </button>

              <div className="hidden h-5 w-px bg-slate-200 sm:block" />

              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate text-sm font-bold text-slate-900">
                    {currentPageLabel}
                  </span>
                  <span className="hidden text-slate-300 sm:inline">•</span>
                  <span className="hidden truncate text-xs font-medium text-slate-600 sm:inline">
                    {schoolName}
                  </span>
                  {schoolJenjang && (
                    <span className="hidden shrink-0 rounded-md border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[11px] font-bold text-indigo-800 md:inline-flex">
                      {schoolJenjang}
                    </span>
                  )}
                </div>
              </div>
            </div>

            {/* Right Header Controls */}
            <div className="flex items-center gap-2.5">
              {role === "super_admin" && !pathname.startsWith("/schools") && (
                <label className="hidden items-center gap-2 rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 md:flex">
                  <Building2 className="size-4 text-emerald-600" />
                  <span className="sr-only">Pilih Sekolah</span>
                  <select
                    aria-label="Pilih Sekolah"
                    value={selectedSchoolId ?? ""}
                    disabled={schoolsLoading}
                    onChange={(event) => setSelectedSchoolId(event.target.value || null)}
                    className="max-w-44 bg-transparent text-xs font-semibold text-slate-700 outline-none"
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
              <div className="hidden items-center gap-1.5 rounded-full border border-emerald-200/80 bg-emerald-50/70 px-3 py-1 text-xs font-semibold text-emerald-800 tabular-nums sm:inline-flex">
                <CalendarDays className="size-3.5 text-emerald-600" />
                <span>{activeAcademicYear}</span>
              </div>

              {/* Active Subscription Expiry Badge (Staff only, hide from siswa/orang_tua) */}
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
                    className={`hidden items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold tabular-nums md:inline-flex ${
                      isSubscriptionExpired
                        ? "border-rose-200 bg-rose-50 text-rose-700"
                        : isSubscriptionGrace
                          ? "border-amber-300 bg-amber-50 text-amber-900"
                          : effectiveSubscriptionStatus === "trial"
                            ? "border-sky-200 bg-sky-50 text-sky-700"
                            : "border-indigo-200/80 bg-indigo-50/70 text-indigo-800"
                    }`}
                  >
                    {isSubscriptionExpired ? (
                      <AlertTriangle className="size-3.5 text-rose-600" />
                    ) : isSubscriptionGrace ? (
                      <AlertTriangle className="size-3.5 text-amber-600" />
                    ) : (
                      <ShieldCheck
                        className={`size-3.5 ${
                          effectiveSubscriptionStatus === "trial"
                            ? "text-sky-600"
                            : "text-indigo-600"
                        }`}
                      />
                    )}
                    <span>
                      {isSubscriptionExpired
                        ? "Lisensi Kedaluwarsa"
                        : isSubscriptionGrace
                          ? formattedGraceUntil
                            ? `Masa Tenggang s.d. ${formattedGraceUntil}`
                            : "Masa Tenggang"
                          : `Lisensi s.d. ${formattedSubscriptionExpiry}`}
                    </span>
                  </div>
                )}

              {/* User Profile Dropdown */}
              <div className="relative" ref={dropdownRef}>
                <button
                  type="button"
                  onClick={() => setDropdownOpen((v) => !v)}
                  className="flex items-center gap-2.5 rounded-xl border border-slate-200/90 bg-white py-1.5 pl-2 pr-2.5 text-left transition duration-150 hover:border-emerald-200 hover:bg-slate-50"
                >
                  <div className="flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-full bg-emerald-700 text-xs font-bold text-white">
                    {avatar ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={avatar} alt="avatar" className="size-full object-cover" />
                    ) : (
                      initials
                    )}
                  </div>
                  <div className="hidden max-w-[140px] md:block">
                    <div className="truncate text-xs font-semibold leading-tight text-slate-800">
                      {displayName}
                    </div>
                    <div className="truncate text-[11px] font-medium leading-tight text-slate-500">
                      {getRoleLabel(role)}
                    </div>
                  </div>
                  <ChevronDown className="size-3.5 text-slate-400" />
                </button>

                {dropdownOpen && (
                  <div className="absolute right-0 z-50 mt-2 w-52 rounded-xl border border-slate-200 bg-white py-1.5 shadow-lg">
                    <div className="border-b border-slate-100 px-3.5 py-2 md:hidden">
                      <div className="truncate text-xs font-bold text-slate-900">{displayName}</div>
                      <div className="text-[11px] font-medium text-slate-500">
                        {getRoleLabel(role)}
                      </div>
                    </div>
                    {!isTokenSession && (
                      <>
                        <Link
                          href="/profile"
                          onClick={() => setDropdownOpen(false)}
                          className="flex items-center gap-2.5 px-3.5 py-2 text-sm font-medium text-slate-700 transition hover:bg-slate-50"
                        >
                          <UserRound className="size-4 text-slate-500" />
                          Profil Saya
                        </Link>
                        <hr className="my-1 border-slate-100" />
                      </>
                    )}
                    <button
                      type="button"
                      onClick={onLogout}
                      className="flex w-full items-center gap-2.5 px-3.5 py-2 text-sm font-semibold text-rose-600 transition hover:bg-rose-50"
                    >
                      <LogOut className="size-4" />
                      {isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
                    </button>
                  </div>
                )}
              </div>
            </div>
          </header>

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
                className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-amber-600 px-3 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-amber-700 sm:w-auto"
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
                className="inline-flex w-full shrink-0 items-center justify-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-emerald-700 sm:w-auto"
              >
                <MessageCircle className="size-3.5" />
                Perpanjang via WhatsApp
              </a>
            </div>
          )}
        </div>

        {/* Page Content */}
        <main className="flex-1 p-4 pb-20 sm:p-6 sm:pb-20 lg:p-7 lg:pb-6">
          <div className="mx-auto w-full max-w-[1600px]">{children}</div>
        </main>
      </div>

      {/* Mobile Bottom Navigation */}
      <nav
        aria-label="Navigasi cepat"
        className="no-print fixed inset-x-0 bottom-0 z-30 flex items-center justify-around border-t border-slate-200/90 bg-white/95 px-1 py-1.5 backdrop-blur-md lg:hidden"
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
                  ? "bg-emerald-50 text-emerald-700"
                  : "text-slate-500 hover:bg-slate-50 hover:text-emerald-700"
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
          className="flex min-h-12 min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl px-1 py-1 text-[11px] font-semibold text-slate-500 transition duration-150 hover:bg-slate-50 hover:text-emerald-700"
        >
          <Menu className="size-5 shrink-0" />
          <span className="truncate">Menu</span>
        </button>
      </nav>
    </div>
  );
}

function NavItem({
  href,
  label,
  pathname,
  icon: Icon,
  collapsed,
}: {
  href: string;
  label: string;
  pathname: string;
  icon: React.ComponentType<{ className?: string }>;
  collapsed: boolean;
}) {
  const active = pathname === href || pathname.startsWith(`${href}/`);

  return (
    <Link
      href={href}
      title={collapsed ? label : undefined}
      className={`group flex items-center rounded-xl px-3 py-2 text-sm font-medium transition duration-150 ${
        active
          ? "bg-emerald-700 font-semibold text-white"
          : "text-slate-700 hover:bg-emerald-50/70 hover:text-emerald-900"
      } ${collapsed ? "lg:justify-center lg:px-2.5" : "gap-3"}`}
    >
      <Icon
        className={`size-4.5 shrink-0 transition-colors ${
          active ? "text-white" : "text-slate-500 group-hover:text-emerald-700"
        }`}
      />
      <span className={`truncate ${collapsed ? "lg:hidden" : "block"}`}>{label}</span>
    </Link>
  );
}
