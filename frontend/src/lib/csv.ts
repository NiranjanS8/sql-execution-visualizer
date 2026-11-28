import type { Cell } from "../types/dataset";

// RFC 4180-style CSV. NULL is an empty unquoted field; the empty string is
// quoted as "" so the two remain distinguishable in the text.
function escapeField(value: string): string {
  if (value === "") {
    return '""';
  }
  if (/[",\r\n]/.test(value) || value !== value.trim()) {
    return `"${value.replaceAll('"', '""')}"`;
  }
  return value;
}

export function resultToCsv(columns: readonly { name: string }[], rows: readonly Cell[][]): string {
  const header = columns.map((column) => escapeField(column.name)).join(",");
  const lines = rows.map((row) =>
    row
      .map((cell) => {
        if (cell === null) {
          return "";
        }
        if (typeof cell === "boolean") {
          return cell ? "true" : "false";
        }
        return escapeField(cell);
      })
      .join(","),
  );

  return [header, ...lines].join("\r\n") + "\r\n";
}

export function csvFilename(tableName: string): string {
  const safe = tableName
    .trim()
    .replace(/[^A-Za-z0-9_-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `querylens-${safe || "results"}.csv`;
}

export function downloadCsv(filename: string, csv: string): void {
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}
