// The files a user hands on (ADR 0143, docs/contract/claims/export.md): the
// server makes them, a preview shows their first rows.

import { ApiError, fetchDocument, fetchJSON } from "@/api/client";

export type ExportWorkbook = "security" | "routes" | "tables" | "decisions" | "links";

export type ExportFormat = "xlsx" | "csv" | "json";

export const EXPORT_FORMATS: readonly ExportFormat[] = ["xlsx", "csv", "json"];

/** ExportRequest says what a file holds. */
export interface ExportRequest {
  workbook: ExportWorkbook;
  /** The rows a view shows, by sheet and key; left out for all. */
  rows?: Record<string, string[]>;
  tests?: boolean;
  docs?: boolean;
}

export interface ExportSheet {
  key: string;
  title: string;
  columns: { key: string; title: string }[];
  total: number;
  /** The first rows, every cell as text. */
  rows: string[][];
}

export interface ExportPreview {
  /** What a user reads before saving; "" when there is nothing to say. */
  note: string;
  names: Record<ExportFormat, string>;
  sheets: ExportSheet[];
}

export interface ExportClient {
  preview: (r: ExportRequest, options?: { signal?: AbortSignal }) => Promise<ExportPreview>;
  /** file is the file as it is saved; sheet asks for one sheet as CSV. */
  file: (r: ExportRequest, format: ExportFormat, sheet?: string) => Promise<Blob>;
}

export const EXPORT_PATH = "/api/v0/export";

function fail(what: string): never {
  throw new ApiError("format", `the export's ${what} is not as expected`);
}

function record(v: unknown, what: string): Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : fail(what);
}

function text(v: unknown, what: string): string {
  return typeof v === "string" ? v : fail(what);
}

function list<T>(v: unknown, what: string, each: (x: unknown) => T): T[] {
  return Array.isArray(v) ? (v as unknown[]).map(each) : fail(what);
}

export function parseExportPreview(value: unknown): ExportPreview {
  const o = record(value, "preview");
  const names = record(o.names, "names");
  return {
    note: text(o.note, "note"),
    names: { xlsx: text(names.xlsx, "name"), csv: text(names.csv, "name"), json: text(names.json, "name") },
    sheets: list(o.sheets, "sheets", (x) => {
      const s = record(x, "sheet");
      return {
        key: text(s.key, "sheet"),
        title: text(s.title, "sheet"),
        total: typeof s.total === "number" ? s.total : fail("count"),
        columns: list(s.columns, "columns", (c) => ({ key: text(record(c, "column").key, "column"), title: text(record(c, "column").title, "column") })),
        rows: list(s.rows, "rows", (r) => list(r, "row", (c) => text(c, "cell"))),
      };
    }),
  };
}

export const httpExportClient: ExportClient = {
  preview: async (r, o) => parseExportPreview(await fetchJSON(EXPORT_PATH, { method: "POST", body: { ...r, format: "preview" }, timeoutMs: 60_000, ...o })),
  file: async (r, format, sheet) => (await fetchDocument(EXPORT_PATH, { body: { ...r, format, ...(sheet === undefined ? {} : { sheet }) } })).blob(),
};
