"use client";

import { useCallback, type KeyboardEvent } from "react";

type GradeCellElement = HTMLInputElement | HTMLSelectElement;

export type GradeGridNavOptions = {
  rowIndex: number;
  rowCount: number;
  columnIndex: number;
  columnCount: number;
  valueOptions?: string[];
  onCommit: (value: string) => void;
  onFocusCell: (rowIndex: number, columnIndex: number) => void;
};

function resolveShortcut(key: string, options: string[]): string | undefined {
  const maxKey = String(Math.min(options.length, 9));
  if (options.length === 0 || key < "1" || key > maxKey) return undefined;
  const index = Number(key) - 1;
  return options[index] ?? key;
}

export function useGradeGridNavigation() {
  return useCallback((event: KeyboardEvent<GradeCellElement>, options: GradeGridNavOptions) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const { rowIndex, rowCount, columnIndex, columnCount, valueOptions = [], onCommit, onFocusCell } = options;

    const advance = () => {
      const nextColumn = columnIndex + 1;
      if (nextColumn < columnCount) onFocusCell(rowIndex, nextColumn);
      else if (rowIndex + 1 < rowCount) onFocusCell(rowIndex + 1, 0);
    };

    const maxKey = String(Math.min(valueOptions.length, 9));
    if (valueOptions.length > 0 && event.key >= "1" && event.key <= maxKey) {
      event.preventDefault();
      const value = resolveShortcut(event.key, valueOptions);
      onCommit(value ?? event.key);
      advance();
      return;
    }

    if (event.key === "Backspace" || event.key === "Delete") {
      event.preventDefault();
      onCommit("");
      return;
    }

    if ((event.key === "ArrowDown" || event.key === "ArrowUp") && event.currentTarget instanceof HTMLInputElement && event.currentTarget.type === "number") {
      event.preventDefault();
      const input = event.currentTarget;
      const parsedMinimum = input.min === "" ? 0 : Number(input.min);
      const parsedMaximum = input.max === "" ? 100 : Number(input.max);
      const minimum = Number.isFinite(parsedMinimum) ? parsedMinimum : 0;
      const maximum = Number.isFinite(parsedMaximum) ? parsedMaximum : 100;
      const empty = input.value === "";
      const parsedCurrent = empty ? minimum : Number(input.value);
      const currentValue = Number.isFinite(parsedCurrent) ? parsedCurrent : minimum;
      const nextValue = empty
        ? event.key === "ArrowUp"
          ? Math.min(maximum, Math.max(minimum, minimum === 0 ? 1 : minimum + 1))
          : minimum
        : Math.min(maximum, Math.max(minimum, currentValue + (event.key === "ArrowUp" ? 1 : -1)));
      if (!Number.isFinite(nextValue)) return;
      if (nextValue !== currentValue || empty) {
        input.value = String(nextValue);
        input.dispatchEvent(new Event("input", { bubbles: true }));
        input.dispatchEvent(new Event("change", { bubbles: true }));
        onCommit(String(nextValue));
      }
      input.focus();
      event.stopPropagation();
      return;
    }

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const delta = event.key === "ArrowDown" ? 1 : -1;
      const targetRow = (rowIndex + delta + rowCount) % rowCount;
      onFocusCell(targetRow, columnIndex);
      return;
    }

    if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
      event.preventDefault();
      const delta = event.key === "ArrowRight" ? 1 : -1;
      const targetColumn = (columnIndex + delta + columnCount) % columnCount;
      onFocusCell(rowIndex, targetColumn);
    }
  }, []);
}
