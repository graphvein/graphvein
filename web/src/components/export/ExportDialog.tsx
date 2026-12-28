// The one export dialog (ADR 0143): the format, the rows, the first rows of
// each sheet and the name of the file. The server makes the file. A native
// <dialog> (Modal), as the page's CSP needs.

import { useState } from "react";

import { EXPORT_FORMATS, type ExportClient, type ExportFormat, type ExportPreview, type ExportRequest, type ExportWorkbook } from "@/api/export";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { copyText } from "@/lib/clipboard";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { Modal } from "@/sections/explorer/tryit/Modal";

/** ShownRows are the rows the view shows, when it offers them apart. */
export interface ShownRows {
  /** What they are, with their number: "The 13 routes shown". */
  label: string;
  rows: Record<string, string[]>;
  tests?: boolean;
}

export interface ExportDialogProps {
  workbook: ExportWorkbook;
  /** The dialog's heading and the button's name: "Export routes". */
  title: string;
  /** What "all" holds: "All routes". */
  all: string;
  shown: ShownRows | null;
  /** The view includes tests, or documentation examples. */
  tests?: boolean;
  docs?: boolean;
  client: ExportClient;
  onClose: () => void;
}

const FORMAT_NAME: Record<ExportFormat, string> = { xlsx: "Excel", csv: "CSV", json: "JSON" };

const FORMAT_TEXT: Record<ExportFormat, string> = {
  xlsx: "Each tab is a sheet. “About” explains the words and says what was not read.",
  csv: "A zip with one CSV file per tab. “About” explains the words and says what was not read.",
  json: "Each tab is a list. “about” explains the words and says what was not read.",
};

const ABOUT = "about";

const SEGMENT = "h-7 rounded-[5px] border border-transparent px-3 text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** download saves a file of the browser. */
export function download(file: Blob, name: string): void {
  const url = URL.createObjectURL(file);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export function ExportDialog({ workbook, title, all, shown, tests = false, docs = false, client, onClose }: ExportDialogProps) {
  const [format, setFormat] = useState<ExportFormat>("xlsx");
  const [filtered, setFiltered] = useState(shown !== null);
  const [sheet, setSheet] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState<{ text: string; failed: boolean } | null>(null);
  const request: ExportRequest = {
    workbook,
    ...(tests || (filtered && shown?.tests === true) ? { tests: true } : {}),
    ...(docs ? { docs: true } : {}),
    ...(filtered && shown !== null ? { rows: shown.rows } : {}),
  };
  const answer = useApiRequest(JSON.stringify(request), (signal) => client.preview(request, { signal }));
  // The old rows stay until the new ones are here, so that nothing jumps.
  const state = useKept(answer.state, workbook);
  const preview: ExportPreview | null = state.kind === "ok" ? state.data : null;
  const sheets = preview?.sheets ?? [];
  // The first sheet with rows is what the user came for; "About" stands first.
  const chosen = sheets.find((s) => s.key === sheet) ?? sheets.find((s) => s.key !== ABOUT && s.total > 0) ?? sheets[1] ?? sheets[0];
  const ready = preview !== null && answer.state.kind === "ok" && !busy;
  const pick = (change: () => void) => {
    change();
    setSaid(null);
  };
  const run = async (work: () => Promise<string>) => {
    setBusy(true);
    setSaid(null);
    try {
      setSaid({ text: await work(), failed: false });
    } catch (err) {
      setSaid({ text: err instanceof Error ? err.message : String(err), failed: true });
    } finally {
      setBusy(false);
    }
  };
  const save = () =>
    run(async () => {
      if (preview === null) return "";
      download(await client.file(request, format), preview.names[format]);
      return "Saved";
    });
  const copy = () =>
    run(async () => {
      const file = await client.file(request, format, format === "csv" ? chosen?.key : undefined);
      // A saved CSV file starts with a byte order mark for Excel; copied text
      // has none.
      if (await copyText((await file.text()).replace(/^\uFEFF/, ""))) return "Copied";
      throw new Error("The browser didn't allow copying. Save the file instead.");
    });
  return (
    <Modal title={title} onClose={onClose} testId="export-dialog" className="w-[min(1160px,calc(100vw-32px))]">
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
        <div role="group" aria-label="Format" className="flex flex-none rounded-md bg-muted p-0.5">
          {EXPORT_FORMATS.map((f) => (
            <button key={f} type="button" aria-pressed={format === f} className={cn(SEGMENT, format === f ? "border-border bg-background" : "text-muted-foreground")} onClick={() => { pick(() => { setFormat(f); }); }}>
              {FORMAT_NAME[f]}
            </button>
          ))}
        </div>
        {shown !== null && (
          <fieldset className="m-0 flex flex-wrap gap-x-5 gap-y-1 border-0 p-0">
            <legend className="sr-only">Rows in the file</legend>
            {[true, false].map((v) => (
              <label key={String(v)} className="flex cursor-pointer items-center gap-2">
                <input type="radio" name="export-rows" checked={filtered === v} onChange={() => { pick(() => { setFiltered(v); }); }} />
                {v ? shown.label : all}
              </label>
            ))}
          </fieldset>
        )}
      </div>
      {state.kind === "failed" ? (
        <p role="alert" className="m-0 text-unmatched">
          {state.error.message}{" "}
          <button type="button" className="cursor-pointer text-brand-text hover:underline" onClick={answer.retry}>
            Try again
          </button>
        </p>
      ) : (
        <div className="grid gap-0" aria-busy={answer.state.kind !== "ok"}>
          <div role="group" aria-label="Sheets" className="flex h-8 gap-1 overflow-x-auto" data-testid="export-sheets">
            {sheets.map((s) => (
              <button
                key={s.key}
                type="button"
                aria-pressed={s.key === chosen?.key}
                className={cn("flex-none rounded-t-md border border-b-0 px-3 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset", s.key === chosen?.key ? "bg-muted font-medium" : "border-transparent text-muted-foreground hover:text-foreground")}
                onClick={() => {
                  setSheet(s.key);
                }}
              >
                {s.title} {s.key !== ABOUT && <span className="font-normal text-muted-foreground tabular-nums">{formatCount(s.total)}</span>}
              </button>
            ))}
          </div>
          <div tabIndex={0} role="region" aria-label={`First rows of ${chosen?.title ?? "the file"}`} className="h-[256px] overflow-auto rounded-md rounded-tl-none border outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <table className="w-full border-collapse text-left text-[12.5px]">
              <thead className="sticky top-0">
                <tr className="bg-muted">
                  {chosen?.columns.map((c) => (
                    <th key={c.key} className="border-b px-2.5 py-1.5 font-medium whitespace-nowrap">
                      {c.title}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {chosen?.rows.map((r, i) => (
                  <tr key={i} data-testid="export-row">
                    {r.map((cell, j) => (
                      <td key={chosen.columns[j]?.key ?? j} className={cn("truncate border-b px-2.5 py-1.5", chosen.key === ABOUT ? "max-w-[720px]" : "max-w-[260px]")} title={cell === "" ? undefined : cell}>
                        {cell}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {chosen?.total === 0 && <p className="m-0 px-2.5 py-2 text-muted-foreground">No rows.</p>}
          </div>
          <p className="m-0 mt-2 text-muted-foreground" data-testid="export-note">
            {chosen === undefined ? "Reading the rows…" : `${chosen.total > chosen.rows.length ? `The first ${String(chosen.rows.length)} of ${formatCount(chosen.total)} rows. ` : ""}${FORMAT_TEXT[format]}`}
          </p>
        </div>
      )}
      <div className="flex min-h-8 items-center gap-2">
        <span className="min-w-0 flex-1 font-medium" data-testid="export-warning">
          {preview?.note}
        </span>
        <span role={said?.failed === true ? "alert" : "status"} className={cn("text-right", said?.failed === true ? "text-unmatched" : "text-muted-foreground")}>
          {said?.text}
        </span>
        <button
          type="button"
          disabled={!ready || format === "xlsx"}
          title={format === "xlsx" ? "Choose CSV or JSON to copy" : format === "csv" ? `Copy the sheet ${chosen?.title ?? ""}` : "Copy the whole file"}
          className="h-8 flex-none rounded-md border border-input bg-background px-3 font-medium outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
          onClick={() => {
            void copy();
          }}
        >
          Copy
        </button>
        <button
          type="button"
          disabled={!ready}
          className="h-8 flex-none rounded-md border bg-primary px-3 font-medium text-primary-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
          onClick={() => {
            void save();
          }}
          data-testid="export-save"
        >
          {preview === null ? "Save" : `Save ${preview.names[format]}`}
        </button>
      </div>
    </Modal>
  );
}
