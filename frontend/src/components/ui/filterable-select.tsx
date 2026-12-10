"use client";

import { useId, useMemo, useState } from "react";
import { Search } from "lucide-react";

export type SelectOption = { value: string; label: string };

type FilterableSelectProps = {
  value: string;
  onChange: (value: string) => void;
  options: SelectOption[];
  label?: string;
  placeholder?: string;
  filterPlaceholder?: string;
  className?: string;
  selectClassName?: string;
  id?: string;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  minOptions?: number;
  "aria-invalid"?: boolean;
  "aria-describedby"?: string;
};

const defaultSelectClass = "min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-900 outline-none transition duration-150 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 disabled:bg-slate-100 disabled:text-slate-500";

export function FilterableSelect({
  value,
  onChange,
  options,
  label,
  placeholder = "Pilih",
  filterPlaceholder = "Cari nama atau kode...",
  className = "",
  selectClassName = defaultSelectClass,
  id,
  disabled,
  required,
  name,
  minOptions = 20,
  "aria-invalid": ariaInvalid,
  "aria-describedby": ariaDescribedBy,
}: FilterableSelectProps) {
  const generatedId = useId().replace(/:/g, "");
  const selectId = id ?? `filter-select-${generatedId}`;
  const [query, setQuery] = useState("");
  const searchable = options.length >= minOptions;
  const normalizedQuery = query.trim().toLocaleLowerCase("id-ID");

  const filteredOptions = useMemo(() => {
    if (!searchable || !normalizedQuery) return options;
    return options.filter((option) =>
      option.label.toLocaleLowerCase("id-ID").includes(normalizedQuery) ||
      option.value.toLocaleLowerCase("id-ID").includes(normalizedQuery),
    );
  }, [options, normalizedQuery, searchable]);

  const visibleOptions = useMemo(() => {
    if (!normalizedQuery || !searchable) return filteredOptions;
    const hasCurrentValue = filteredOptions.some((option) => option.value === value);
    if (hasCurrentValue || !value) return filteredOptions;
    const current = options.find((option) => option.value === value);
    return current ? [current, ...filteredOptions] : filteredOptions;
  }, [filteredOptions, normalizedQuery, options, searchable, value]);

  return (
    <div className={`grid gap-1.5 ${className}`}>
      {label ? <label htmlFor={selectId} className="text-xs font-bold uppercase tracking-wider text-slate-600">{label}</label> : null}
      {searchable ? (
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-slate-400" aria-hidden="true" />
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={filterPlaceholder}
            aria-label={label ? `Cari ${label}` : "Cari pilihan"}
            className="min-h-11 w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pl-9 pr-3 text-sm text-slate-700 outline-none transition duration-150 placeholder:text-slate-400 focus:border-indigo-500 focus:bg-white focus:ring-2 focus:ring-indigo-500/20"
          />
        </div>
      ) : null}
      <select
        id={selectId}
        name={name}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        disabled={disabled}
        required={required}
        aria-invalid={ariaInvalid}
        aria-describedby={ariaDescribedBy}
        className={selectClassName}
      >
        <option value="">{placeholder}</option>
        {visibleOptions.map((option) => (
          <option key={option.value} value={option.value}>{option.label}</option>
        ))}
        {visibleOptions.length === 0 ? <option value="" disabled>Tidak ada hasil</option> : null}
      </select>
    </div>
  );
}
