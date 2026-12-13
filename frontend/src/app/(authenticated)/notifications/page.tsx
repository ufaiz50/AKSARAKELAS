"use client";

import { useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  Award,
  Bell,
  BookOpen,
  Check,
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  ClipboardList,
  CreditCard,
  FileCheck2,
  FileText,
  Megaphone,
  RefreshCw,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import {
  NOTIFICATION_CATEGORY_FILTERS,
  formatRelativeNotificationTime,
  getNotificationCategoryMeta,
  sanitizeInternalActionUrl,
  type MarkAllNotificationsReadResponse,
  type NotificationCategory,
  type NotificationItem,
  type NotificationsListResponse,
} from "@/types/portal";

const PAGE_LIMIT = 20;

type CategoryFilterKey = "all" | NotificationCategory;

const VISIBLE_CATEGORY_PILLS: readonly { key: CategoryFilterKey; label: string }[] = [
  { key: "all", label: "Semua Kategori" },
  ...NOTIFICATION_CATEGORY_FILTERS.filter((c) => c.key !== "system").map((c) => ({
    key: c.key as CategoryFilterKey,
    label: c.label,
  })),
];

function CategoryIcon({ category }: { category: string }) {
  switch (category.trim().toLowerCase()) {
    case "material_published":
      return <BookOpen className="size-4 text-sky-700" />;
    case "announcement_posted":
      return <Megaphone className="size-4 text-amber-700" />;
    case "assignment_published":
      return <FileText className="size-4 text-[#C2410C]" />;
    case "assignment_graded":
      return <Award className="size-4 text-emerald-700" />;
    case "cbt_published":
      return <ClipboardList className="size-4 text-violet-700" />;
    case "report_finalized":
      return <FileCheck2 className="size-4 text-teal-700" />;
    case "subscription_billing":
      return <CreditCard className="size-4 text-rose-700" />;
    default:
      return <Bell className="size-4 text-[#78716C]" />;
  }
}

export default function NotificationsPage() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const isTokenSession = auth.isTokenSession();
  const isCbtExamSession = auth.isCbtExamSession();
  const username = auth.getUsername();
  const schoolId = auth.getSchoolId();

  const [tab, setTab] = useState<"all" | "unread">("all");
  const [categoryFilter, setCategoryFilter] = useState<CategoryFilterKey>("all");
  const [page, setPage] = useState(0);

  const allowed = !isTokenSession && !isCbtExamSession;
  const unreadOnly = tab === "unread";
  const effectiveLimit = categoryFilter === "all" ? PAGE_LIMIT : 100;
  const effectiveOffset = categoryFilter === "all" ? page * PAGE_LIMIT : 0;

  const listQuery = useQuery({
    queryKey: [
      "notifications",
      "inbox",
      username ?? "",
      schoolId ?? "",
      unreadOnly ? "unread" : "all",
      categoryFilter,
      effectiveOffset,
      effectiveLimit,
    ],
    enabled: allowed,
    queryFn: async () => {
      const params = new URLSearchParams({
        unread_only: unreadOnly ? "true" : "false",
        limit: String(effectiveLimit),
        offset: String(effectiveOffset),
      });
      return (await api.get<NotificationsListResponse>(`/notifications?${params.toString()}`)).data;
    },
  });

  const markSingleMutation = useMutation({
    mutationFn: async (notificationId: string) => {
      await api.put(`/notifications/${encodeURIComponent(notificationId)}/read`, {});
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      void queryClient.invalidateQueries({ queryKey: ["portal"] });
    },
  });

  const markAllMutation = useMutation({
    mutationFn: async () =>
      (await api.put<MarkAllNotificationsReadResponse>("/notifications/read-all", {})).data,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      void queryClient.invalidateQueries({ queryKey: ["portal"] });
    },
  });

  const rawItems = useMemo(() => listQuery.data?.data ?? [], [listQuery.data?.data]);
  const meta = listQuery.data?.meta;
  const unreadCount = meta?.unread_count ?? 0;
  const totalServer = meta?.total ?? 0;

  const displayedItems = useMemo(() => {
    if (categoryFilter === "all") return rawItems;
    return rawItems.filter((item) => item.category.trim().toLowerCase() === categoryFilter);
  }, [rawItems, categoryFilter]);

  const totalPages =
    categoryFilter === "all" ? Math.max(1, Math.ceil(totalServer / PAGE_LIMIT)) : 1;
  const rangeStart = totalServer === 0 ? 0 : effectiveOffset + 1;
  const rangeEnd = Math.min(effectiveOffset + rawItems.length, totalServer);

  const handleTabChange = (nextTab: "all" | "unread") => {
    setTab(nextTab);
    setPage(0);
  };

  const handleCategoryChange = (nextCategory: CategoryFilterKey) => {
    setCategoryFilter(nextCategory);
    setPage(0);
  };

  const handleOpenAction = (item: NotificationItem) => {
    if (!item.is_read) {
      markSingleMutation.mutate(item.id);
    }
    const safeUrl = sanitizeInternalActionUrl(item.action_url);
    if (safeUrl) {
      router.push(safeUrl);
    }
  };

  if (!allowed) {
    return (
      <div className="rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] p-6 text-sm text-[#7C2D12]">
        Pusat notifikasi tidak tersedia pada mode sesi token sementara siswa.
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Editorial Header */}
      <header className="flex flex-col gap-4 rounded-2xl border border-[#E7DFD3] bg-white px-6 py-5 shadow-xs sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="font-display text-2xl font-bold tracking-tight text-[#1C1917] sm:text-[1.65rem]">
              Pusat Notifikasi
            </h1>
            <span
              className={`inline-flex items-center rounded-full border px-2.5 py-0.5 font-mono text-xs font-bold tabular-nums ${
                unreadCount > 0
                  ? "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]"
                  : "border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E]"
              }`}
            >
              {unreadCount} belum dibaca
            </span>
          </div>
          <p className="mt-1 text-sm text-[#57534E]">
            Pantau pembaruan materi, pengumuman kelas, tugas, penilaian, jadwal CBT, dan rapor resmi.
          </p>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={unreadCount === 0 || markAllMutation.isPending}
            onClick={() => markAllMutation.mutate()}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-45"
          >
            <CheckCheck className="size-4" />
            {markAllMutation.isPending ? "Memproses..." : "Tandai Semua Dibaca"}
          </button>
        </div>
      </header>

      {/* Filter Bar */}
      <section className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          {/* Segmented Read Filter */}
          <div
            role="tablist"
            aria-label="Filter status baca notifikasi"
            className="inline-flex w-fit rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-1"
          >
            <button
              type="button"
              role="tab"
              aria-selected={tab === "all"}
              onClick={() => handleTabChange("all")}
              className={`min-h-9 rounded-lg px-4 py-1.5 text-xs font-semibold transition ${
                tab === "all"
                  ? "bg-[#C2410C] text-white shadow-xs"
                  : "text-[#57534E] hover:text-[#1C1917]"
              }`}
            >
              Semua
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "unread"}
              onClick={() => handleTabChange("unread")}
              className={`inline-flex min-h-9 items-center gap-1.5 rounded-lg px-4 py-1.5 text-xs font-semibold transition ${
                tab === "unread"
                  ? "bg-[#C2410C] text-white shadow-xs"
                  : "text-[#57534E] hover:text-[#1C1917]"
              }`}
            >
              <span>Belum Dibaca</span>
              <span
                className={`rounded-full px-1.5 py-0.5 font-mono text-[10.5px] font-bold leading-none tabular-nums ${
                  tab === "unread"
                    ? "bg-white/20 text-white"
                    : "bg-[#FFF3EB] text-[#9A3412]"
                }`}
              >
                {unreadCount}
              </span>
            </button>
          </div>

          {/* Category Filter Pills */}
          <div className="flex flex-wrap items-center gap-1.5">
            {VISIBLE_CATEGORY_PILLS.map((pill) => {
              const active = categoryFilter === pill.key;
              return (
                <button
                  key={pill.key}
                  type="button"
                  onClick={() => handleCategoryChange(pill.key)}
                  className={`min-h-8 rounded-full border px-3 py-1 text-xs font-semibold transition ${
                    active
                      ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                      : "border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:border-[#D6CBB9] hover:bg-white hover:text-[#1C1917]"
                  }`}
                >
                  {pill.label}
                </button>
              );
            })}
          </div>
        </div>
      </section>

      {/* Notification List */}
      <section className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-xs">
        {listQuery.isLoading ? (
          <div className="space-y-3 p-5" aria-busy="true" aria-label="Memuat notifikasi">
            {Array.from({ length: 5 }).map((_, idx) => (
              <div
                key={idx}
                className="h-20 animate-pulse rounded-xl border border-[#F4EDE2] bg-[#FAF7F2]"
              />
            ))}
          </div>
        ) : listQuery.isError ? (
          <div className="p-6">
            <div className="flex flex-col gap-3 rounded-xl border border-rose-200 bg-rose-50 p-4 text-rose-900 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-3">
                <AlertTriangle className="mt-0.5 size-5 shrink-0 text-rose-600" />
                <div>
                  <h2 className="text-sm font-bold text-rose-950">Gagal memuat daftar notifikasi</h2>
                  <p className="mt-0.5 text-xs text-rose-800">
                    Periksa koneksi internet Anda lalu muat ulang halaman ini.
                  </p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => void listQuery.refetch()}
                className="inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-700"
              >
                <RefreshCw className="size-3.5" />
                Muat Ulang
              </button>
            </div>
          </div>
        ) : displayedItems.length === 0 ? (
          <div className="px-6 py-14 text-center">
            <div className="mx-auto flex size-12 items-center justify-center rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2]">
              <Bell className="size-5 text-[#A8A29E]" />
            </div>
            <h2 className="mt-3 font-display text-base font-bold text-[#1C1917]">
              {tab === "unread"
                ? "Semua notifikasi sudah dibaca"
                : categoryFilter !== "all"
                  ? "Belum ada notifikasi pada kategori ini"
                  : "Belum ada notifikasi"}
            </h2>
            <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-[#78716C]">
              {tab === "unread"
                ? "Anda telah membaca semua pemberitahuan terbaru. Beralih ke tab Semua untuk melihat arsip notifikasi."
                : "Saat guru membagikan materi, tugas, nilai, jadwal CBT, atau memfinalisasi rapor, pemberitahuan akan muncul di sini."}
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-[#F4EDE2]">
            {displayedItems.map((item) => {
              const cat = getNotificationCategoryMeta(item.category);
              const safeUrl = sanitizeInternalActionUrl(item.action_url);
              const isMarkingThis =
                markSingleMutation.isPending && markSingleMutation.variables === item.id;

              return (
                <li
                  key={item.id}
                  className={`relative flex flex-col gap-3 px-5 py-4 transition sm:flex-row sm:items-start sm:justify-between ${
                    item.is_read ? "bg-white hover:bg-[#FAF7F2]/60" : "bg-[#FFF3EB]/45 hover:bg-[#FFF3EB]/70"
                  }`}
                >
                  {!item.is_read && (
                    <span
                      aria-hidden="true"
                      className="absolute bottom-3 left-0 top-3 w-[3px] rounded-r-full bg-[#C2410C]"
                    />
                  )}

                  <div className="flex min-w-0 flex-1 items-start gap-3.5">
                    <div
                      className={`mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-xl border ${
                        item.is_read
                          ? "border-[#E7DFD3] bg-[#FAF7F2]"
                          : "border-[#FDBA74] bg-white"
                      }`}
                    >
                      <CategoryIcon category={item.category} />
                    </div>

                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span
                          className={`inline-flex rounded-md border px-2 py-0.5 text-[10.5px] font-bold leading-none ${cat.badgeClass}`}
                        >
                          {cat.label}
                        </span>
                        {!item.is_read && (
                          <span className="inline-flex items-center gap-1 text-[10.5px] font-bold text-[#C2410C]">
                            <span className="size-1.5 rounded-full bg-[#C2410C]" />
                            Baru
                          </span>
                        )}
                        <span className="font-mono text-[11px] text-[#78716C] tabular-nums">
                          {formatRelativeNotificationTime(item.created_at)}
                        </span>
                      </div>

                      <h3
                        className={`mt-1.5 text-sm leading-snug ${
                          item.is_read ? "font-semibold text-[#44403C]" : "font-bold text-[#1C1917]"
                        }`}
                      >
                        {item.title}
                      </h3>

                      {item.body && (
                        <p className="mt-1 text-xs leading-relaxed text-[#57534E]">{item.body}</p>
                      )}
                    </div>
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2 pl-12 sm:pl-0">
                    {!item.is_read && (
                      <button
                        type="button"
                        disabled={isMarkingThis}
                        onClick={() => markSingleMutation.mutate(item.id)}
                        className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#57534E] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] disabled:opacity-50"
                      >
                        <Check className="size-3.5" />
                        Tandai Dibaca
                      </button>
                    )}

                    {safeUrl && (
                      <button
                        type="button"
                        onClick={() => handleOpenAction(item)}
                        className="inline-flex min-h-9 items-center gap-1 rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFEDD5]"
                      >
                        Buka
                        <ArrowRight className="size-3.5" />
                      </button>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}

        {/* Pagination Footer */}
        {!listQuery.isLoading && !listQuery.isError && categoryFilter === "all" && totalServer > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[#F4EDE2] bg-[#FAF7F2] px-5 py-3">
            <span className="font-mono text-xs text-[#57534E] tabular-nums">
              Menampilkan {rangeStart}–{rangeEnd} dari {totalServer} notifikasi
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page === 0}
                onClick={() => setPage((p) => Math.max(0, p - 1))}
                className="inline-flex min-h-9 items-center gap-1 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#44403C] transition hover:bg-[#F4EDE2] disabled:cursor-not-allowed disabled:opacity-45"
              >
                <ChevronLeft className="size-3.5" />
                Sebelumnya
              </button>
              <span className="font-mono text-xs font-semibold text-[#1C1917] tabular-nums">
                {page + 1} / {totalPages}
              </span>
              <button
                type="button"
                disabled={page + 1 >= totalPages}
                onClick={() => setPage((p) => (p + 1 < totalPages ? p + 1 : p))}
                className="inline-flex min-h-9 items-center gap-1 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#44403C] transition hover:bg-[#F4EDE2] disabled:cursor-not-allowed disabled:opacity-45"
              >
                Berikutnya
                <ChevronRight className="size-3.5" />
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  );
}
