"use client";

import { useId, useMemo, useState, type ReactNode } from "react";
import { Search, X } from "lucide-react";

type Column<T> = {
  key: string;
  header: string;
  className?: string;
  render: (row: T, index: number) => ReactNode;
};

type DataTableProps<T> = {
  columns: Column<T>[];
  rows: T[];
  total: number;
  offset: number;
  limit: number;
  onOffsetChange: (offset: number) => void;
  onLimitChange: (limit: number) => void;
  pageSizeOptions?: number[];
  rowKey: (row: T, index: number) => string | number;
  isLoading?: boolean;
  emptyTitle?: string;
  emptyDescription?: string;
  emptyAction?: ReactNode;
  /** Tampilkan kotak cari bawaan. Default `true`. */
  searchable?: boolean;
  searchPlaceholder?: string;
  /** Nilai pencarian terkontrol (opsional). */
  searchValue?: string;
  /** Bila diisi, pencarian ditangani pemanggil (mis. server-side) dan baris tidak disaring di klien. */
  onSearchChange?: (value: string) => void;
};

const MAX_SEARCHABLE_TEXT = 200;

/** Kumpulkan nilai string/angka dari objek secara rekursif (abaikan string panjang seperti foto base64). */
function collectSearchText(value: unknown, out: string[], depth = 0): void {
  if (depth > 4 || value == null) return;
  if (typeof value === "string") {
    if (value.length <= MAX_SEARCHABLE_TEXT) out.push(value);
  } else if (typeof value === "number") {
    out.push(String(value));
  } else if (Array.isArray(value)) {
    for (const item of value) collectSearchText(item, out, depth + 1);
  } else if (typeof value === "object") {
    for (const item of Object.values(value as Record<string, unknown>)) collectSearchText(item, out, depth + 1);
  }
}

function rowMatches(row: unknown, query: string): boolean {
  const parts: string[] = [];
  collectSearchText(row, parts);
  return parts.join(" ").toLowerCase().includes(query);
}

const defaultSizes = [5, 10, 20, 50];

export function DataTable<T>({
  columns,
  rows,
  total,
  offset,
  limit,
  onOffsetChange,
  onLimitChange,
  pageSizeOptions = defaultSizes,
  rowKey,
  isLoading = false,
  emptyTitle = "Belum ada data",
  emptyDescription = "Data akan muncul di sini setelah tersedia.",
  emptyAction,
  searchable = true,
  searchPlaceholder = "Cari data...",
  searchValue,
  onSearchChange,
}: DataTableProps<T>) {
  const limitId = useId();
  const searchId = useId();
  const [internalSearch, setInternalSearch] = useState("");
  const serverSearch = typeof onSearchChange === "function";
  const search = searchValue !== undefined ? searchValue : internalSearch;
  const query = search.trim().toLowerCase();

  const updateSearch = (value: string) => {
    if (searchValue === undefined) setInternalSearch(value);
    onSearchChange?.(value);
  };

  const visibleRows = useMemo(() => {
    if (serverSearch || !query) return rows;
    return rows.filter((row) => rowMatches(row, query));
  }, [rows, query, serverSearch]);
  const filteredLocally = !serverSearch && query.length > 0;
  const canPrev = offset > 0;
  const canNext = offset + limit < total;
  const totalPages = Math.max(1, Math.ceil(total / limit));
  const currentPage = Math.floor(offset / limit) + 1;

  const pageNumbers = useMemo(() => {
    const pages = Array.from({ length: totalPages }, (_, i) => i + 1);
    if (totalPages <= 7) return pages;
    if (currentPage <= 4) return [1, 2, 3, 4, 5, -1, totalPages];
    if (currentPage >= totalPages - 3) return [1, -1, totalPages - 4, totalPages - 3, totalPages - 2, totalPages - 1, totalPages];
    return [1, -1, currentPage - 1, currentPage, currentPage + 1, -1, totalPages];
  }, [currentPage, totalPages]);

  return (
    <>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-sm text-slate-600">
        <div className="text-sm text-slate-600">
          Total: <span className="font-semibold text-slate-800">{total}</span> • Menampilkan: <span className="font-semibold text-slate-800">{visibleRows.length}</span>
          {filteredLocally && rows.length !== visibleRows.length ? <span className="text-slate-400"> dari {rows.length}</span> : null}
        </div>
        <div className="flex flex-wrap items-center gap-3 w-full sm:w-auto justify-end">
          {searchable ? (
            <div className="relative w-full sm:w-64">
              <label htmlFor={searchId} className="sr-only">Cari data</label>
              <Search aria-hidden="true" className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                id={searchId}
                type="text"
                inputMode="search"
                autoComplete="off"
                value={search}
                onChange={(e) => updateSearch(e.target.value)}
                placeholder={searchPlaceholder}
                className="min-h-11 w-full rounded-xl border border-slate-200 bg-white py-2 pl-9 pr-9 text-sm font-medium text-slate-700 transition duration-150 placeholder:text-slate-400 focus:border-emerald-500 focus:outline-none focus:ring-4 focus:ring-emerald-500/10"
              />
              {search ? (
                <button
                  type="button"
                  aria-label="Hapus pencarian"
                  onClick={() => updateSearch("")}
                  className="absolute right-2 top-1/2 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-full text-slate-400 transition duration-150 hover:bg-slate-100 hover:text-slate-600"
                >
                  <X className="h-4 w-4" />
                </button>
              ) : null}
            </div>
          ) : null}
          <div className="flex items-center gap-2">
            <label htmlFor={limitId} className="text-xs font-medium text-slate-500">Data per halaman</label>
            <select
              id={limitId}
              value={limit}
              onChange={(e) => onLimitChange(Number(e.target.value))}
              className="min-h-11 rounded-lg border border-slate-200 bg-white px-2 py-1 text-xs font-medium text-slate-700"
            >
              {pageSizeOptions.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </select>
          </div>
        </div>
      </div>

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div data-testid="data-table-scroll" className="max-h-[calc(100vh-18rem)] min-h-[180px] overflow-auto overscroll-contain">
          <table className="w-full min-w-[640px] border-collapse sm:min-w-[760px]">
            <thead>
              <tr className="sticky top-0 z-20 bg-slate-50/95 text-left text-xs uppercase tracking-wide text-slate-500 backdrop-blur-md">
                {columns.map((col) => (
                  <th key={col.key} className={`border-b border-slate-200 px-3 py-2.5 font-semibold sm:px-4 sm:py-3 ${col.className ?? ""}`}>
                    {col.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {isLoading
                ? Array.from({ length: Math.min(limit, 6) }, (_, skeletonRow) => (
                    <tr key={`skeleton-${skeletonRow}`} className={skeletonRow % 2 === 0 ? "bg-white" : "bg-slate-50/40"}>
                      {columns.map((col) => (
                        <td key={col.key} className="border-b border-slate-100 px-3 py-2.5 sm:px-4 sm:py-3">
                          <span className="block h-4 w-full max-w-[180px] animate-pulse rounded bg-slate-100" />
                        </td>
                      ))}
                    </tr>
                  ))
                : visibleRows.length === 0
                  ? (
                      <tr>
                        <td colSpan={columns.length} className="px-4 py-12 text-center">
                          <div className="mx-auto flex max-w-sm flex-col items-center gap-2">
                            <h3 className="text-base font-bold text-slate-900">{filteredLocally ? "Data tidak ditemukan" : emptyTitle}</h3>
                            <p className="text-sm leading-relaxed text-slate-500">
                              {filteredLocally ? `Tidak ada data yang cocok dengan “${search.trim()}” pada halaman ini.` : emptyDescription}
                            </p>
                            {filteredLocally ? null : emptyAction}
                          </div>
                        </td>
                      </tr>
                    )
                  : visibleRows.map((row, idx) => (
                      <tr key={rowKey(row, idx)} className={`${idx % 2 === 0 ? "bg-white" : "bg-slate-50/40"} transition duration-150 hover:bg-indigo-50/50`}>
                        {columns.map((col) => (
                          <td key={col.key} className="border-b border-slate-100 px-3 py-2.5 align-top sm:px-4 sm:py-3">
                            {col.render(row, idx)}
                          </td>
                        ))}
                      </tr>
                    ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <button disabled={!canPrev} onClick={() => onOffsetChange(Math.max(0, offset - limit))} className="min-h-11 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40">Sebelumnya</button>
        <div className="flex items-center gap-1">
          {pageNumbers.map((p, idx) =>
            p === -1 ? (
              <span key={`dots-${idx}`} className="px-2 text-slate-400">…</span>
            ) : (
              <button
                key={p}
                onClick={() => onOffsetChange((p - 1) * limit)}
                className={`min-h-11 rounded-lg px-3 py-1.5 text-sm transition duration-150 ${p === currentPage ? "bg-emerald-600 text-white" : "border border-slate-200 text-slate-700 hover:bg-slate-50"}`}
              >
                {p}
              </button>
            ),
          )}
        </div>
        <button disabled={!canNext} onClick={() => onOffsetChange(offset + limit)} className="min-h-11 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40">Berikutnya</button>
      </div>
    </>
  );
}
