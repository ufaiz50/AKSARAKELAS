"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { usePathname, useRouter } from "next/navigation";
import {
  AlertTriangle,
  ArrowRight,
  BarChart3,
  Bell,
  BookOpen,
  BookOpenCheck,
  BookText,
  Briefcase,
  Building2,
  CalendarClock,
  CalendarDays,
  CheckCheck,
  ChevronDown,
  ClipboardList,
  Clock,
  CreditCard,
  FileSpreadsheet,
  FolderTree,
  KeyRound,
  Layers,
  Library,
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
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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
import {
  formatRelativeNotificationTime,
  getNotificationCategoryMeta,
  sanitizeInternalActionUrl,
  type MarkAllNotificationsReadResponse,
  type NotificationItem,
  type NotificationsListResponse,
} from "@/types/portal";
import { SchoolProvider, useSchool } from "@/context/school-context";
import {
  computeEffectiveGraceUntilIso,
  formatSubscriptionDate,
  getEffectiveSubscriptionStatus,
} from "@/components/subscriptions/subscription-utils";
import {
  PaymentCheckoutModal,
  type PaymentCheckoutSchoolTarget,
} from "@/components/subscriptions/payment-checkout-modal";

function formatLicenseDate(iso?: string | null): string {
  const formatted = formatSubscriptionDate(iso);
  return formatted === "-" ? "" : formatted;
}

type NavItem = {
  href: string;
  label: string;
  labelForRole?: Partial<Record<CanonicalRole, string>>;
  sdLabel?: string;
  icon: React.ComponentType<{ className?: string }>;
  roles: CanonicalRole[];
  matchPrefixes?: string[];
};

type NavGroup = {
  id: string;
  label: string;
  items: NavItem[];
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

const NAV_GROUPS: NavGroup[] = [
  {
    id: "utama",
    label: "Utama",
    items: [{ href: "/dashboard", label: "Beranda", icon: BarChart3, roles: ALL_7_ROLES }],
  },
  {
    id: "pembelajaran",
    label: "Pembelajaran",
    items: [
      { href: "/kelas", label: "Kelas Virtual", icon: BookOpen, roles: ALL_7_ROLES },
      { href: "/schedules", label: "Jadwal Pelajaran", icon: CalendarClock, roles: ALL_7_ROLES },
      { href: "/parent-links", label: "Anak Tertaut", icon: Link2, roles: ["orang_tua"] },
    ],
  },
  {
    id: "evaluasi",
    label: "Evaluasi & Rapor",
    items: [
      {
        href: "/cbt/bank",
        label: "Bank Soal",
        icon: Library,
        roles: STAFF_ROLES,
        matchPrefixes: ["/cbt/bank", "/cbt/exams"],
      },
      { href: "/grades", label: "Buku Nilai", icon: BookOpenCheck, roles: STAFF_WRITE_ROLES },
      {
        href: "/reports",
        label: "E-Raport",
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
        href: "/assessment-types",
        label: "Tipe Penilaian",
        icon: SlidersHorizontal,
        roles: ADMIN_ROLES,
      },
      {
        href: "/structure-types",
        label: "Struktur",
        icon: FolderTree,
        roles: ADMIN_ROLES,
      },
    ],
  },
  {
    id: "akademik",
    label: "Akademik & Pengaturan",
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
        label: "Mata Pelajaran",
        sdLabel: "Mata Pelajaran",
        icon: BookText,
        roles: ADMIN_ROLES,
        matchPrefixes: ["/subjects", "/curriculum-templates"],
      },
      { href: "/students", label: "Siswa", icon: Users, roles: STAFF_ROLES },
      { href: "/teachers", label: "Guru & Akun", icon: UserCog, roles: ADMIN_ROLES },
      {
        href: "/teaching-assignments",
        label: "Penugasan Guru",
        icon: Briefcase,
        roles: STAFF_ROLES,
      },
      {
        href: "/parent-links",
        label: "Tautan Orang Tua",
        icon: Link2,
        roles: ADMIN_ROLES,
      },
      { href: "/excel", label: "Impor Excel", icon: FileSpreadsheet, roles: ADMIN_ROLES },
      {
        href: "/school-profile",
        label: "Profil Sekolah",
        icon: Building2,
        roles: OVERSIGHT_ROLES,
      },
      {
        href: "/schools",
        label: "Manajemen Sekolah",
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

function matchesHref(pathname: string, item: NavItem): boolean {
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
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const [renewalModalOpen, setRenewalModalOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const notifRef = useRef<HTMLDivElement>(null);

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

  // Fetch academic years for active academic badge in utility header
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

  const notificationsAllowed = hasToken && !isTokenSession && !isCbtExamSession;

  const notificationsBellQuery = useQuery({
    queryKey: ["notifications", "bell", username ?? "", jwtSchoolId ?? ""],
    enabled: notificationsAllowed,
    queryFn: async () =>
      (await api.get<NotificationsListResponse>("/notifications?limit=8&offset=0")).data,
    refetchInterval: 60_000,
    staleTime: 30_000,
    retry: false,
  });

  const markNotifReadMutation = useMutation({
    mutationFn: async (notificationId: string) => {
      await api.put(`/notifications/${encodeURIComponent(notificationId)}/read`, {});
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      void queryClient.invalidateQueries({ queryKey: ["portal"] });
    },
  });

  const markAllNotifReadMutation = useMutation({
    mutationFn: async () =>
      (await api.put<MarkAllNotificationsReadResponse>("/notifications/read-all", {})).data,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      void queryClient.invalidateQueries({ queryKey: ["portal"] });
    },
  });

  const recentNotifications: NotificationItem[] = notificationsBellQuery.data?.data ?? [];
  const unreadNotifCount = notificationsBellQuery.data?.meta?.unread_count ?? 0;

  const handleOpenNotification = (item: NotificationItem) => {
    setNotifOpen(false);
    if (!item.is_read) {
      markNotifReadMutation.mutate(item.id);
    }
    const safeUrl = sanitizeInternalActionUrl(item.action_url);
    router.push(safeUrl ?? "/notifications");
  };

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
  const canSelfRenew = role === "admin" || role === "super_admin";
  const resolvedRenewalSchoolId = schoolProfile?.school_id || selectedSchoolId || jwtSchoolId || "";
  const renewalSchoolTarget: PaymentCheckoutSchoolTarget | null = resolvedRenewalSchoolId
    ? {
        id: resolvedRenewalSchoolId,
        name: schoolName,
        currentPlanId: schoolProfile?.subscription_plan_id ?? null,
        currentPlanName: schoolProfile?.subscription_plan ?? null,
        subscriptionStatus: effectiveSubscriptionStatus,
        subscriptionExpiresAt: subscriptionExpiresAt ?? null,
      }
    : null;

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

  // Close popovers on outside click or Escape, and close mobile drawer on Escape
  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setDropdownOpen(false);
      }
      if (notifRef.current && !notifRef.current.contains(e.target as Node)) {
        setNotifOpen(false);
      }
    }
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setDropdownOpen(false);
        setNotifOpen(false);
        setMobileMenuPathname(null);
      }
    }
    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, []);

  const resolveItemLabel = (item: NavItem): string => {
    if (role && item.labelForRole?.[role]) {
      return item.labelForRole[role] as string;
    }
    if (isSdSmpSma && item.sdLabel) {
      return item.sdLabel;
    }
    return item.label;
  };

  const visibleGroups = useMemo<NavGroup[]>(() => {
    if (isTokenSession) {
      return [
        {
          id: "pembelajaran",
          label: "Pembelajaran",
          items: [
            { href: "/kelas", label: "Kelas Virtual", icon: BookOpen, roles: ALL_7_ROLES },
            {
              href: "/schedules",
              label: "Jadwal Pelajaran",
              icon: CalendarClock,
              roles: ALL_7_ROLES,
            },
          ],
        },
      ];
    }
    return NAV_GROUPS.map((group) => ({
      ...group,
      items: group.items.filter((item) => !role || item.roles.includes(role)),
    })).filter((group) => group.items.length > 0);
  }, [role, isTokenSession]);

  const activeBreadcrumb = useMemo<{ section: string; page: string }>(() => {
    if (pathname === "/notifications" || pathname.startsWith("/notifications/")) {
      return { section: "Utama", page: "Pusat Notifikasi" };
    }
    if (pathname === "/profile" || pathname.startsWith("/profile/")) {
      return { section: "Akun", page: "Profil Saya" };
    }
    if (pathname.startsWith("/curriculum-templates")) {
      return { section: "Akademik & Pengaturan", page: "Template Kurikulum" };
    }
    for (const group of visibleGroups) {
      for (const item of group.items) {
        if (matchesHref(pathname, item)) {
          const label =
            role && item.labelForRole?.[role]
              ? (item.labelForRole[role] as string)
              : isSdSmpSma && item.sdLabel
                ? item.sdLabel
                : item.label;
          return { section: group.label, page: label };
        }
      }
    }
    return { section: "Aksara Kelas", page: isTokenSession ? "Kelas Virtual" : "Beranda" };
  }, [pathname, visibleGroups, role, isSdSmpSma, isTokenSession]);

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
    <div className="flex min-h-screen w-full bg-[#FAF7F2] text-[#1C1917]">
      {/* Desktop Left Sidebar — Sidebar Kertas Hangat Terang (lg+) */}
      <aside
        aria-label="Navigasi samping"
        className={`no-print sticky top-0 hidden h-screen shrink-0 flex-col border-r border-[#E7DFD3] bg-[#F4EDE2]/75 transition-[width] duration-200 ease-out lg:flex ${
          sidebarCollapsed ? "w-[72px]" : "w-60"
        }`}
      >
        {/* Brand Header (aligned h-14 with utility header) */}
        <div
          className={`flex h-14 shrink-0 items-center border-b border-[#E7DFD3] bg-[#F4EDE2]/60 ${
            sidebarCollapsed ? "justify-center px-2" : "gap-2.5 px-4"
          }`}
        >
          <Link
            href={isTokenSession ? "/kelas" : "/dashboard"}
            title={sidebarCollapsed ? `Aksara Kelas — ${schoolName}` : undefined}
            className={`flex min-w-0 items-center ${sidebarCollapsed ? "justify-center" : "gap-2.5"}`}
          >
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/logo.svg"
              alt="Aksara Kelas"
              className="size-8 shrink-0 rounded-xl object-contain shadow-xs"
            />
            {!sidebarCollapsed && (
              <div className="min-w-0">
                <div className="flex items-center gap-1.5">
                  <span className="truncate font-display text-[15.5px] font-bold leading-tight tracking-tight text-[#1C1917]">
                    Aksara Kelas
                  </span>
                  {schoolJenjang && (
                    <span className="shrink-0 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10px] font-bold leading-none tracking-wide text-[#9A3412]">
                      {schoolJenjang}
                    </span>
                  )}
                </div>
                <div className="truncate text-[11px] font-medium leading-tight text-[#57534E]">
                  {schoolName}
                </div>
              </div>
            )}
          </Link>
        </div>

        {/* Scrollable Grouped Navigation */}
        <nav
          aria-label="Navigasi utama"
          className={`flex-1 overflow-y-auto py-3.5 ${sidebarCollapsed ? "space-y-2 px-2" : "space-y-5 px-3"}`}
        >
          {visibleGroups.map((group, groupIdx) => (
            <div key={group.id}>
              {sidebarCollapsed ? (
                groupIdx > 0 && <div className="mx-2 my-2 border-t border-[#E7DFD3]" />
              ) : (
                <div className="mb-1.5 px-2.5 text-[10.5px] font-bold uppercase tracking-[0.08em] text-[#78716C]">
                  {group.label}
                </div>
              )}
              <ul className="space-y-0.5">
                {group.items.map((item) => {
                  const active = matchesHref(pathname, item);
                  const Icon = item.icon;
                  const label = resolveItemLabel(item);
                  return (
                    <li key={`${group.id}-${item.href}`}>
                      <Link
                        href={item.href}
                        aria-current={active ? "page" : undefined}
                        title={sidebarCollapsed ? label : undefined}
                        className={`group relative flex items-center rounded-xl text-[13.5px] transition-colors duration-150 ${
                          sidebarCollapsed
                            ? "h-10 justify-center px-0"
                            : "gap-2.5 px-3 py-2"
                        } ${
                          active
                            ? "bg-[#FFF3EB] font-semibold text-[#9A3412] shadow-[inset_0_0_0_1px_rgba(253,186,116,0.65)]"
                            : "font-medium text-[#57534E] hover:bg-white/85 hover:text-[#1C1917]"
                        }`}
                      >
                        {active && (
                          <span
                            aria-hidden="true"
                            className="absolute bottom-1.5 left-0 top-1.5 w-[3px] rounded-r-full bg-[#C2410C]"
                          />
                        )}
                        <Icon
                          className={`size-[17px] shrink-0 transition-colors ${
                            active
                              ? "text-[#C2410C]"
                              : "text-[#78716C] group-hover:text-[#57534E]"
                          }`}
                        />
                        {!sidebarCollapsed && <span className="truncate">{label}</span>}
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </nav>

        {/* Compact Warm Sidebar Footer */}
        <div className="shrink-0 border-t border-[#E7DFD3] bg-[#F4EDE2]/60 p-2.5">
          {sidebarCollapsed ? (
            <button
              type="button"
              onClick={onLogout}
              title={isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
              aria-label={isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
              className="flex h-10 w-full items-center justify-center rounded-xl border border-[#E7DFD3] bg-white/80 text-[#57534E] transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
            >
              <LogOut className="size-4" />
            </button>
          ) : (
            <div className="flex items-center justify-between gap-2 rounded-xl border border-[#E7DFD3] bg-white/85 px-2.5 py-2">
              <div className="min-w-0 flex-1">
                <div className="truncate text-xs font-semibold leading-tight text-[#1C1917]">
                  {displayName}
                </div>
                <div className="mt-0.5 flex items-center gap-1.5">
                  <span className="truncate text-[11px] font-medium text-[#78716C]">
                    {getRoleLabel(role)}
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={onLogout}
                title={isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
                aria-label={isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
                className="inline-flex size-8 shrink-0 items-center justify-center rounded-lg text-[#78716C] transition hover:bg-rose-50 hover:text-rose-700"
              >
                <LogOut className="size-4" />
              </button>
            </div>
          )}
        </div>
      </aside>

      {/* Right Workspace Column: Slim Utility Header + Status Banners + Main Content */}
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Sticky Top Utility Header (h-14) */}
        <header className="no-print sticky top-0 z-30 border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur-md">
          <div className="flex h-14 w-full items-center justify-between gap-3 px-4 sm:px-6">
            {/* Left: Mobile Menu + Brand (< lg) | Sidebar Toggle + Context Breadcrumb (lg+) */}
            <div className="flex min-w-0 items-center gap-2.5">
              {/* Mobile Hamburger (< lg) */}
              <button
                type="button"
                onClick={() => setMobileMenuOpen(true)}
                className="inline-flex size-9 shrink-0 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-[#1C1917] transition hover:bg-[#F4EDE2] lg:hidden"
                aria-label="Buka navigasi"
              >
                <Menu className="size-5" />
              </button>

              {/* Mobile Compact Brand (< lg) */}
              <Link
                href={isTokenSession ? "/kelas" : "/dashboard"}
                className="flex min-w-0 items-center gap-2 lg:hidden"
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src="/logo.svg"
                  alt="Aksara Kelas"
                  className="size-8 shrink-0 rounded-xl object-contain shadow-xs"
                />
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="truncate font-display text-[15.5px] font-bold tracking-tight text-[#1C1917]">
                      Aksara Kelas
                    </span>
                    {schoolJenjang && (
                      <span className="hidden shrink-0 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-[#9A3412] sm:inline-flex">
                        {schoolJenjang}
                      </span>
                    )}
                  </div>
                </div>
              </Link>

              {/* Desktop Sidebar Collapse Toggle + Breadcrumb Context (lg+) */}
              <button
                type="button"
                onClick={() => setSidebarCollapsed((v) => !v)}
                aria-expanded={!sidebarCollapsed}
                aria-label={sidebarCollapsed ? "Perluas bilah samping" : "Ciutkan bilah samping"}
                title={sidebarCollapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
                className="hidden size-8 shrink-0 items-center justify-center rounded-lg border border-[#E7DFD3] bg-white text-[#57534E] transition hover:border-[#D6CBB9] hover:bg-[#F4EDE2] hover:text-[#1C1917] lg:inline-flex"
              >
                {sidebarCollapsed ? (
                  <PanelLeftOpen className="size-4" />
                ) : (
                  <PanelLeftClose className="size-4" />
                )}
              </button>

              <div className="hidden min-w-0 items-center gap-2 text-xs lg:flex">
                <span className="shrink-0 font-medium text-[#78716C]">
                  {activeBreadcrumb.section}
                </span>
                <span aria-hidden="true" className="text-[#D6CBB9]">
                  /
                </span>
                <span className="truncate font-semibold text-[#1C1917]">
                  {activeBreadcrumb.page}
                </span>
              </div>
            </div>

            {/* Right: School Switcher (super_admin), T.A. Pill, License Status, User Account Popover */}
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
                    className="max-w-44 bg-transparent text-xs font-semibold text-[#1C1917] outline-none"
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
                <div className="hidden items-center gap-1.5 rounded-full border border-[#E7DFD3] bg-white px-3 py-1 text-xs font-semibold text-[#57534E] tabular-nums sm:inline-flex">
                  <CalendarDays className="size-3.5 text-[#B45309]" />
                  <span>{activeAcademicYear}</span>
                </div>
              )}

              {/* Active Subscription Badge (Staff only; clickable for admin to open self-service renewal) */}
              {role &&
                role !== "super_admin" &&
                !isStudentOrParent(role) &&
                (formattedSubscriptionExpiry || isSubscriptionExpired || isSubscriptionGrace) &&
                (canSelfRenew ? (
                  <button
                    type="button"
                    onClick={() => setRenewalModalOpen(true)}
                    title={
                      isSubscriptionExpired
                        ? "Lisensi berakhir — Klik untuk perpanjang via QRIS / Virtual Account"
                        : isSubscriptionGrace && formattedGraceUntil
                          ? `${schoolProfile?.subscription_plan || "Paket Tahunan"} — Masa tenggang s.d. ${formattedGraceUntil}. Klik untuk perpanjang via QRIS / VA`
                          : `${schoolProfile?.subscription_plan || "Paket Tahunan"} — Klik untuk perpanjang via QRIS / Virtual Account`
                    }
                    className={`hidden cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold tabular-nums transition duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#C2410C] xl:inline-flex ${
                      isSubscriptionExpired
                        ? "border-rose-300 bg-rose-50 text-rose-800 hover:bg-rose-100"
                        : isSubscriptionGrace
                          ? "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412] hover:bg-[#FFEDD5]"
                          : effectiveSubscriptionStatus === "trial"
                            ? "border-sky-200 bg-sky-50 text-sky-800 hover:bg-sky-100"
                            : "border-[#E7DFD3] bg-[#F4EDE2] text-[#57534E] hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                    }`}
                  >
                    {isSubscriptionExpired ? (
                      <AlertTriangle className="size-3.5 text-rose-600" />
                    ) : isSubscriptionGrace ? (
                      <AlertTriangle className="size-3.5 text-[#C2410C]" />
                    ) : (
                      <ShieldCheck className="size-3.5 text-[#B45309]" />
                    )}
                    <span>
                      {isSubscriptionExpired
                        ? "Lisensi Kedaluwarsa · Perpanjang"
                        : isSubscriptionGrace
                          ? formattedGraceUntil
                            ? `Tenggang s.d. ${formattedGraceUntil}`
                            : "Masa Tenggang"
                          : `s.d. ${formattedSubscriptionExpiry}`}
                    </span>
                  </button>
                ) : (
                  <div
                    title={
                      isSubscriptionGrace && formattedGraceUntil
                        ? `${schoolProfile?.subscription_plan || "Paket Tahunan"} — Masa tenggang s.d. ${formattedGraceUntil}`
                        : schoolProfile?.subscription_plan || "Paket Tahunan"
                    }
                    className={`hidden items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold tabular-nums xl:inline-flex ${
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
                ))}

              {/* Notification Bell Popover (hidden during student token & CBT sessions) */}
              {notificationsAllowed && (
                <div className="relative" ref={notifRef}>
                  <button
                    type="button"
                    onClick={() => {
                      setDropdownOpen(false);
                      setNotifOpen((v) => !v);
                    }}
                    aria-expanded={notifOpen}
                    aria-haspopup="dialog"
                    aria-label={
                      unreadNotifCount > 0
                        ? `Notifikasi (${unreadNotifCount} belum dibaca)`
                        : "Notifikasi"
                    }
                    className={`relative inline-flex size-9 items-center justify-center rounded-xl border transition duration-150 ${
                      notifOpen || pathname.startsWith("/notifications")
                        ? "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]"
                        : "border-[#E7DFD3] bg-white text-[#57534E] hover:border-[#D6CBB9] hover:bg-[#FAF7F2] hover:text-[#1C1917]"
                    }`}
                  >
                    <Bell className="size-4" />
                    {unreadNotifCount > 0 && (
                      <span className="absolute -right-1 -top-1 inline-flex min-w-[18px] items-center justify-center rounded-full bg-[#C2410C] px-1 py-0.5 font-mono text-[10px] font-bold leading-none text-white ring-2 ring-[#FAF7F2] tabular-nums">
                        {unreadNotifCount > 99 ? "99+" : unreadNotifCount}
                      </span>
                    )}
                  </button>

                  {notifOpen && (
                    <div
                      role="dialog"
                      aria-label="Notifikasi terbaru"
                      className="absolute right-0 z-50 mt-2 w-[320px] overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-xl shadow-stone-900/10 sm:w-[380px]"
                    >
                      <div className="flex items-center justify-between gap-2 border-b border-[#F4EDE2] bg-[#FAF7F2] px-4 py-3">
                        <div className="flex items-center gap-2">
                          <span className="font-display text-sm font-bold text-[#1C1917]">
                            Notifikasi
                          </span>
                          {unreadNotifCount > 0 && (
                            <span className="rounded-full bg-[#FFF3EB] px-2 py-0.5 font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74] tabular-nums">
                              {unreadNotifCount} baru
                            </span>
                          )}
                        </div>
                        <button
                          type="button"
                          disabled={unreadNotifCount === 0 || markAllNotifReadMutation.isPending}
                          onClick={() => markAllNotifReadMutation.mutate()}
                          className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11.5px] font-semibold text-[#9A3412] transition hover:bg-[#FFF3EB] disabled:cursor-not-allowed disabled:opacity-45"
                        >
                          <CheckCheck className="size-3.5" />
                          Tandai semua dibaca
                        </button>
                      </div>

                      <div className="max-h-[360px] divide-y divide-[#F4EDE2] overflow-y-auto">
                        {notificationsBellQuery.isLoading ? (
                          <div className="space-y-2.5 p-4">
                            {Array.from({ length: 3 }).map((_, idx) => (
                              <div
                                key={idx}
                                className="h-14 animate-pulse rounded-xl bg-[#FAF7F2]"
                              />
                            ))}
                          </div>
                        ) : notificationsBellQuery.isError ? (
                          <div className="px-4 py-6 text-center text-xs text-rose-700">
                            Gagal memuat notifikasi terbaru.
                          </div>
                        ) : recentNotifications.length === 0 ? (
                          <div className="px-4 py-8 text-center">
                            <Bell className="mx-auto size-7 text-[#D6CBB9]" />
                            <p className="mt-2 text-xs font-semibold text-[#57534E]">
                              Belum ada notifikasi baru
                            </p>
                            <p className="mt-0.5 text-[11px] text-[#78716C]">
                              Pembaruan tugas, nilai, jadwal CBT, dan rapor akan muncul di sini.
                            </p>
                          </div>
                        ) : (
                          recentNotifications.map((item) => {
                            const cat = getNotificationCategoryMeta(item.category);
                            return (
                              <button
                                key={item.id}
                                type="button"
                                onClick={() => handleOpenNotification(item)}
                                className={`flex w-full items-start gap-3 px-4 py-3 text-left transition hover:bg-[#FAF7F2] ${
                                  item.is_read ? "bg-white" : "bg-[#FFF3EB]/45"
                                }`}
                              >
                                <span
                                  aria-hidden="true"
                                  className={`mt-1.5 size-2 shrink-0 rounded-full ${
                                    item.is_read ? "bg-transparent" : "bg-[#C2410C]"
                                  }`}
                                />
                                <div className="min-w-0 flex-1">
                                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                                    <span
                                      className={`inline-flex rounded-md border px-1.5 py-0.5 text-[10px] font-bold leading-none ${cat.badgeClass}`}
                                    >
                                      {cat.label}
                                    </span>
                                    <span className="font-mono text-[10.5px] text-[#78716C] tabular-nums">
                                      {formatRelativeNotificationTime(item.created_at)}
                                    </span>
                                  </div>
                                  <p
                                    className={`mt-1 truncate text-xs leading-snug ${
                                      item.is_read
                                        ? "font-medium text-[#44403C]"
                                        : "font-bold text-[#1C1917]"
                                    }`}
                                  >
                                    {item.title}
                                  </p>
                                  {item.body && (
                                    <p className="mt-0.5 line-clamp-2 text-[11.5px] leading-relaxed text-[#57534E]">
                                      {item.body}
                                    </p>
                                  )}
                                </div>
                              </button>
                            );
                          })
                        )}
                      </div>

                      <div className="border-t border-[#F4EDE2] bg-[#FAF7F2] px-4 py-2.5">
                        <Link
                          href="/notifications"
                          onClick={() => setNotifOpen(false)}
                          className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-xs font-semibold text-[#9A3412] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB]"
                        >
                          Lihat Semua Notifikasi
                          <ArrowRight className="size-3.5" />
                        </Link>
                      </div>
                    </div>
                  )}
                </div>
              )}

              {/* User Account Popover */}
              <div className="relative" ref={dropdownRef}>
                <button
                  type="button"
                  onClick={() => setDropdownOpen((v) => !v)}
                  aria-expanded={dropdownOpen}
                  aria-haspopup="menu"
                  className="flex items-center gap-2 rounded-xl border border-[#E7DFD3] bg-white py-1 pl-1.5 pr-2.5 text-left transition duration-150 hover:border-[#D6CBB9] hover:bg-[#FAF7F2]"
                >
                  <div className="flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-full bg-[#C2410C] text-xs font-bold text-white">
                    {avatar ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={avatar} alt="avatar" className="size-full object-cover" />
                    ) : (
                      initials
                    )}
                  </div>
                  <div className="hidden max-w-[140px] sm:block">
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
                  <div
                    role="menu"
                    className="absolute right-0 z-50 mt-2 w-60 rounded-2xl border border-[#E7DFD3] bg-white py-2 shadow-xl shadow-stone-900/10"
                  >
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
                          role="menuitem"
                          onClick={() => setDropdownOpen(false)}
                          className="flex items-center gap-2.5 px-4 py-2.5 text-sm font-medium text-[#1C1917] transition hover:bg-[#FAF7F2]"
                        >
                          <UserRound className="size-4 text-[#78716C]" />
                          Profil Saya
                        </Link>
                        {canSelfRenew && renewalSchoolTarget && (
                          <button
                            type="button"
                            role="menuitem"
                            onClick={() => {
                              setDropdownOpen(false);
                              setRenewalModalOpen(true);
                            }}
                            className="flex w-full items-center gap-2.5 px-4 py-2.5 text-sm font-semibold text-[#9A3412] transition hover:bg-[#FFF3EB]"
                          >
                            <CreditCard className="size-4 text-[#C2410C]" />
                            Perpanjang Lisensi (QRIS / VA)
                          </button>
                        )}
                        <hr className="my-1 border-[#F4EDE2]" />
                      </>
                    )}
                    <button
                      type="button"
                      role="menuitem"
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

        {/* Contextual Status Banners (Token Session, Impersonation, Subscription Grace/Expired) */}
        <div className="no-print">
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

          {/* Grace Period Warning Banner (non-blocking, staff only) */}
          {isSubscriptionGrace && !isSubscriptionExpired && !isStudentOrParent(role) && (
            <div
              role="status"
              className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[#FDBA74] bg-[#FFF3EB] px-4 py-2.5 text-xs font-semibold text-[#7C2D12] sm:px-6 sm:text-sm"
            >
              <div className="flex min-w-0 items-center gap-2">
                <AlertTriangle className="size-4 shrink-0 text-[#C2410C]" />
                <span className="min-w-0">
                  Masa aktif langganan sekolah telah berakhir dan kini dalam <b>Masa Tenggang</b>
                  {formattedGraceUntil ? ` hingga ${formattedGraceUntil}` : " (30 hari)"}. Aplikasi
                  masih dapat digunakan — segera perpanjang agar akses tidak terkunci ke Mode Baca
                  Saja.
                </span>
              </div>
              <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
                {canSelfRenew && (
                  <button
                    type="button"
                    onClick={() => setRenewalModalOpen(true)}
                    className="inline-flex min-h-9 flex-1 shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-[#9A3412] sm:flex-none"
                  >
                    <CreditCard className="size-3.5" />
                    Perpanjang Lisensi (QRIS / VA)
                  </button>
                )}
                <a
                  href={whatsappRenewUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={`inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition duration-150 ${
                    canSelfRenew
                      ? "border border-[#FDBA74] bg-white text-[#9A3412] hover:bg-[#FFEDD5]"
                      : "w-full bg-[#B45309] text-white hover:bg-[#92400E] sm:w-auto"
                  }`}
                >
                  <MessageCircle className="size-3.5" />
                  {canSelfRenew ? "Bantuan WhatsApp" : "Perpanjang via WhatsApp"}
                </a>
              </div>
            </div>
          )}

          {/* Expired Subscription Banner */}
          {isSubscriptionExpired && !isStudentOrParent(role) && (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-2.5 border-b border-rose-200 bg-rose-50 px-4 py-2.5 text-xs font-semibold text-rose-950 sm:px-6 sm:text-sm"
            >
              <div className="flex min-w-0 items-center gap-2">
                <AlertTriangle className="size-4 shrink-0 text-rose-600" />
                <span className="min-w-0">
                  Masa aktif langganan sekolah telah berakhir (Mode Baca Saja).{" "}
                  {canSelfRenew
                    ? "Lakukan perpanjangan mandiri via QRIS / Virtual Account agar akses penuh aktif otomatis."
                    : "Hubungi Admin Sekolah atau pengelola untuk perpanjangan."}
                </span>
              </div>
              <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
                {canSelfRenew && (
                  <button
                    type="button"
                    onClick={() => setRenewalModalOpen(true)}
                    className="inline-flex min-h-9 flex-1 shrink-0 items-center justify-center gap-1.5 rounded-lg bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white transition duration-150 hover:bg-[#9A3412] sm:flex-none"
                  >
                    <CreditCard className="size-3.5" />
                    Perpanjang Lisensi (QRIS / VA)
                  </button>
                )}
                <a
                  href={whatsappRenewUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={`inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition duration-150 ${
                    canSelfRenew
                      ? "border border-rose-200 bg-white text-rose-800 hover:bg-rose-100"
                      : "w-full bg-[#C2410C] text-white hover:bg-[#9A3412] sm:w-auto"
                  }`}
                >
                  <MessageCircle className="size-3.5" />
                  {canSelfRenew ? "Bantuan WhatsApp" : "Perpanjang via WhatsApp"}
                </a>
              </div>
            </div>
          )}
        </div>

        {/* Main Content Workspace */}
        <main className="flex-1 px-4 py-5 pb-24 sm:px-6 sm:py-6 sm:pb-24 lg:px-7 lg:py-6 lg:pb-10">
          <div className="mx-auto w-full max-w-[1440px]">{children}</div>
        </main>
      </div>

      {/* Mobile Slide-Over Navigation Drawer (< lg) */}
      {mobileMenuOpen && (
        <div className="no-print fixed inset-0 z-50 lg:hidden">
          <div
            className="fixed inset-0 bg-[#1C1917]/45 backdrop-blur-xs"
            onClick={() => setMobileMenuOpen(false)}
          />
          <div className="fixed inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col border-r border-[#E7DFD3] bg-[#F4EDE2] shadow-2xl">
            <div className="flex h-14 shrink-0 items-center justify-between border-b border-[#E7DFD3] bg-[#FAF7F2] px-4">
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
                  <div className="flex items-center gap-1.5">
                    <span className="truncate font-display text-[15.5px] font-bold text-[#1C1917]">
                      Aksara Kelas
                    </span>
                    {schoolJenjang && (
                      <span className="shrink-0 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10px] font-bold leading-none text-[#9A3412]">
                        {schoolJenjang}
                      </span>
                    )}
                  </div>
                  <div className="truncate text-[11px] font-medium text-[#57534E]">
                    {schoolName}
                  </div>
                </div>
              </Link>
              <button
                type="button"
                onClick={() => setMobileMenuOpen(false)}
                className="inline-flex size-9 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-[#57534E] hover:text-[#1C1917]"
                aria-label="Tutup menu"
              >
                <X className="size-5" />
              </button>
            </div>

            <div className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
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

              {visibleGroups.map((group) => (
                <div key={group.id}>
                  <div className="mb-1.5 px-2.5 text-[10.5px] font-bold uppercase tracking-[0.08em] text-[#78716C]">
                    {group.label}
                  </div>
                  <nav className="space-y-0.5">
                    {group.items.map((item) => {
                      const active = matchesHref(pathname, item);
                      const Icon = item.icon;
                      return (
                        <Link
                          key={`${group.id}-${item.href}`}
                          href={item.href}
                          aria-current={active ? "page" : undefined}
                          onClick={() => setMobileMenuOpen(false)}
                          className={`relative flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm transition ${
                            active
                              ? "bg-[#FFF3EB] font-semibold text-[#9A3412] shadow-[inset_0_0_0_1px_rgba(253,186,116,0.65)]"
                              : "font-medium text-[#1C1917] hover:bg-white/85"
                          }`}
                        >
                          {active && (
                            <span
                              aria-hidden="true"
                              className="absolute bottom-2 left-0 top-2 w-[3px] rounded-r-full bg-[#C2410C]"
                            />
                          )}
                          <Icon
                            className={`size-4 shrink-0 ${
                              active ? "text-[#C2410C]" : "text-[#78716C]"
                            }`}
                          />
                          <span className="truncate">{resolveItemLabel(item)}</span>
                        </Link>
                      );
                    })}
                  </nav>
                </div>
              ))}
            </div>

            <div className="shrink-0 border-t border-[#E7DFD3] bg-[#FAF7F2] p-3.5">
              <div className="flex items-center justify-between gap-2.5">
                <div className="flex min-w-0 items-center gap-2.5">
                  <div className="flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-full bg-[#C2410C] text-xs font-bold text-white">
                    {avatar ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={avatar} alt="avatar" className="size-full object-cover" />
                    ) : (
                      initials
                    )}
                  </div>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-bold text-[#1C1917]">{displayName}</div>
                    <div className="mt-0.5 text-xs font-medium text-[#57534E]">
                      {getRoleLabel(role)}
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={onLogout}
                  aria-label={isTokenSession ? "Keluar Sesi" : "Keluar Aplikasi"}
                  className="inline-flex size-9 shrink-0 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-[#57534E] transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
                >
                  <LogOut className="size-4" />
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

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

      {/* Self-Service Annual License Renewal & QRIS / VA Checkout Modal */}
      {canSelfRenew && (
        <PaymentCheckoutModal
          open={renewalModalOpen}
          onClose={() => setRenewalModalOpen(false)}
          school={renewalSchoolTarget}
        />
      )}
    </div>
  );
}
