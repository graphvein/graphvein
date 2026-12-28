// The Decisions section's words and pure rules (T170): how records are
// grouped, ordered and searched, and what a row says. Every status is shown
// as the file writes it; a group exists only where the text has one agreed
// meaning (rows DR-M1 to DR-M4).

import type { DecisionFolder, DecisionList, DecisionRecord, RecordRef } from "@/api/decisions";
import { formatCount } from "@/lib/count";
import { parseHashQuery } from "@/router";

export type Group = "accepted" | "proposed" | "replaced" | "rejected" | "deprecated" | "as_written" | "not_read";

/** GROUPS in the order of the filters and the bar. */
export const GROUPS: readonly Group[] = ["accepted", "proposed", "replaced", "rejected", "deprecated", "as_written", "not_read"];

export const GROUP_WORD: Record<Group, string> = {
  accepted: "Accepted",
  proposed: "Proposed",
  replaced: "Replaced",
  rejected: "Rejected",
  deprecated: "Deprecated",
  as_written: "Other wording",
  not_read: "Status not read",
};

/** GROUP_DOT colours a group. The word always stands beside it. */
export const GROUP_DOT: Record<Group, string> = {
  accepted: "bg-linked-bar",
  // Never amber: amber says inferred.
  proposed: "bg-http-bar",
  replaced: "bg-other-bar",
  rejected: "bg-unmatched-bar",
  deprecated: "bg-other-bar opacity-60",
  as_written: "bg-never-bar",
  not_read: "border border-muted-foreground bg-transparent",
};

export const NOT_READ = "This file states no status in a form Graphvein reads. Open it to see.";
export const AS_WRITTEN = "The status is shown as the file writes it. It is not grouped with accepted, proposed or other states.";

/** groupOf is a record's group. One that another record replaces is in
 * "Replaced", whatever its own file still says. */
export function groupOf(r: DecisionRecord): Group {
  if (r.replaced_by.length > 0 || r.status_group === "superseded") return "replaced";
  return GROUPS.find((g) => g === r.status_group) ?? "as_written";
}

/** groupCounts are the groups that have records, in the order of GROUPS. */
export function groupCounts(records: readonly DecisionRecord[]): [Group, number][] {
  const n = new Map<Group, number>();
  for (const r of records) n.set(groupOf(r), (n.get(groupOf(r)) ?? 0) + 1);
  return GROUPS.flatMap((g): [Group, number][] => (n.has(g) ? [[g, n.get(g) ?? 0]] : []));
}

/** commonGroup is the group that more than half of the records are in: the
 * header names it with its count, so its rows carry the dot alone and only the
 * others say what they are. */
export function commonGroup(records: readonly DecisionRecord[]): Group | null {
  const [top] = groupCounts(records).sort((a, b) => b[1] - a[1]);
  return top !== undefined && top[0] !== "as_written" && top[1] >= 3 && top[1] * 2 > records.length ? top[0] : null;
}

/** groupTitle explains a group in the header, with the wording most of its
 * records share. */
export function groupTitle(g: Group, records: readonly DecisionRecord[]): string {
  if (g === "as_written") return AS_WRITTEN;
  if (g === "not_read") return "These files state no status in a form Graphvein reads. Open one to see.";
  if (g === "replaced") return "Another record replaces these, or their own status says so.";
  const own = records.filter((r) => groupOf(r) === g && r.status.declared === null);
  const n = new Map<string, number>();
  for (const r of own) n.set(statusWords(r), (n.get(statusWords(r)) ?? 0) + 1);
  const [top] = [...n].sort((a, b) => b[1] - a[1]);
  if (top === undefined) return "Declared by you in graphvein.yaml.";
  if (n.size === 1) return `Written as "${top[0]}".`;
  return `The files write this status in ${formatCount(n.size)} ways, most often "${top[0]}" (${formatCount(top[1])} of ${formatCount(own.length)}).`;
}

/** rowWords is what a row says beside its dot: nothing for the group most
 * records are in, the group's word for an agreed status, and the file's own
 * words where there is no group for them. */
export function rowWords(r: DecisionRecord, common: Group | null): string | null {
  const g = groupOf(r);
  if (g === "as_written") return statusWords(r);
  return g === common ? null : GROUP_WORD[g];
}

/** withoutNumber takes the record's own number off a title's start ("ADR
 * 0067: ", "4. "): the row shows the number in its own place. */
export function withoutNumber(title: string, number: string | null): string {
  if (number === null) return title;
  const m = /^(?:[A-Za-z]{2,5}[ -]?)?#?(\d+)\s*[-:.—–]\s*(?=\S)/.exec(title);
  return m !== null && Number(m[1]) === Number(number) ? title.slice(m[0].length) : title;
}

export function titleOf(r: DecisionRecord): string {
  return withoutNumber(r.title.text ?? r.path.slice(r.path.lastIndexOf("/") + 1), r.number);
}

/** refTitle names another record by its number and title. */
export function refTitle(ref: RecordRef, records: readonly DecisionRecord[]): string {
  const r = records.find((x) => x.id === ref.id);
  if (r === undefined) return ref.title === "" ? ref.path : ref.title;
  return r.number === null ? titleOf(r) : `${r.number} ${titleOf(r)}`;
}

const DAY = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });

/** dayWords writes a day as 27 Dec 2026. */
export function dayWords(day: string): string {
  const d = new Date(`${day}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? day : DAY.format(d);
}

export function dateOf(r: DecisionRecord): string {
  return r.date.day !== null ? dayWords(r.date.day) : (r.date.text ?? "");
}

/** dateTitle says where a date stands. */
export function dateTitle(r: DecisionRecord, reasons: Record<string, string>): string | undefined {
  if (r.date.reason !== null) return reasons[r.date.reason];
  if (r.date.line === null) return undefined;
  return `${r.date.label ?? "Date"}, written in line ${String(r.date.line)}`;
}

/** statusWords is a record's own status: declared, as written, or not read. */
export function statusWords(r: DecisionRecord): string {
  if (r.status.declared !== null) return "accepted, declared by you";
  return r.status.text !== null && r.status.text !== "" ? r.status.text : "Status not read";
}

/** statusTitle is the tooltip of a status. */
export function statusTitle(r: DecisionRecord, reasons: Record<string, string>): string {
  if (r.status.declared !== null) return declaredTitle(r.status.declared);
  if (r.status_group === "not_read") return r.status.reason === null || r.status.reason === "no_status" ? NOT_READ : (reasons[r.status.reason] ?? NOT_READ);
  const why = r.status.reason === null ? undefined : reasons[r.status.reason];
  return why === undefined ? statusWords(r) : `${statusWords(r)}\n${why}`;
}

export function declaredTitle(d: { folder: string; line: number | null }): string {
  return `graphvein.yaml${d.line === null ? "" : `:${String(d.line)}`}: records in ${d.folder} count as accepted`;
}

/** codeNamed is the number of files, routes and services a record names. */
export function codeNamed(r: DecisionRecord): number {
  return (r.names.file ?? 0) + (r.names.route ?? 0) + (r.names.service ?? 0);
}

export function codeNamedTitle(n: number): string {
  return n === 1 ? "Names 1 file, route or service" : `Names ${formatCount(n)} files, routes or services`;
}

/** newestFirst orders by number or file name, the last one first. */
function newestFirst(a: DecisionRecord, b: DecisionRecord): number {
  return b.path.localeCompare(a.path, "en", { numeric: true });
}

/** newest are the records with a day, the latest first. */
export function newest(records: readonly DecisionRecord[], n: number): DecisionRecord[] {
  return records
    .filter((r) => r.date.day !== null)
    .sort((a, b) => (b.date.day ?? "").localeCompare(a.date.day ?? "") || newestFirst(a, b))
    .slice(0, n);
}

export function proposed(records: readonly DecisionRecord[]): DecisionRecord[] {
  return records.filter((r) => groupOf(r) === "proposed").sort((a, b) => (b.date.day ?? "").localeCompare(a.date.day ?? "") || newestFirst(a, b));
}

/** matches is the search over number, title and status. */
export function matches(r: DecisionRecord, q: string): boolean {
  const text = `${r.number ?? ""} ${titleOf(r)} ${statusWords(r)}`.toLowerCase();
  return text.includes(q.trim().toLowerCase());
}

/** Item is one line of the list: a folder or a record. */
export type Item = { key: string; kind: "header"; folder: string; shown: number; records: number; closed: boolean } | { key: string; kind: "row"; record: DecisionRecord };

/** listItems are the rows of the list. Folders are headings only when there
 * are several; a closed one keeps its heading. */
export function listItems(d: DecisionList, f: { group: Group | null; q: string; closed: ReadonlySet<string> }): Item[] {
  const byFolder = new Map<string, DecisionRecord[]>();
  for (const r of d.records) {
    if ((f.group !== null && groupOf(r) !== f.group) || !matches(r, f.q)) continue;
    const list = byFolder.get(r.folder);
    if (list === undefined) byFolder.set(r.folder, [r]);
    else list.push(r);
  }
  const out: Item[] = [];
  for (const g of d.folders) {
    const records = (byFolder.get(g.folder) ?? []).sort(newestFirst);
    if (records.length === 0) continue;
    const closed = d.folders.length > 1 && f.closed.has(g.folder);
    if (d.folders.length > 1) out.push({ key: `folder:${g.folder}`, kind: "header", folder: g.folder, shown: records.length, records: g.records, closed });
    if (!closed) for (const r of records) out.push({ key: r.path, kind: "row", record: r });
  }
  return out;
}

/** foldersWords names the folders of the records. */
export function foldersWords(folders: readonly DecisionFolder[]): string {
  const names = folders.map((f) => f.folder);
  return names.length <= 4 ? names.join(", ") : `${names.slice(0, 3).join(", ")} and ${formatCount(names.length - 3)} more folders`;
}

/** withoutStatus is the first folder with at least two records of which none
 * has a status field: the one the page asks about (row HR-51). */
export function withoutStatus(d: DecisionList): DecisionFolder | null {
  return d.folders.find((f) => f.records >= 2 && f.statuses.not_read === f.records && d.records.every((r) => r.folder !== f.folder || r.status.reason === "no_status")) ?? null;
}

/** declaredFolders are the declarations records rest on, once each, with the
 * number of records. */
export function declaredFolders(records: readonly DecisionRecord[]): { folder: string; line: number | null; records: number }[] {
  const out = new Map<string, { folder: string; line: number | null; records: number }>();
  for (const r of records) if (r.status.declared !== null) out.set(r.status.declared.folder, { ...r.status.declared, records: (out.get(r.status.declared.folder)?.records ?? 0) + 1 });
  return [...out.values()];
}

/** DecisionParams is the section's state in its address:
 *   #/decisions?sel=<path>&status=<group>&q=<text> */
export interface DecisionParams {
  sel: string | null;
  group: Group | null;
  q: string;
}

export function parseDecisionParams(hash: string): DecisionParams {
  const q = parseHashQuery(hash);
  return { sel: q.get("sel") || null, group: GROUPS.find((g) => g === q.get("status")) ?? null, q: q.get("q") ?? "" };
}

export function decisionsHash(p: Partial<DecisionParams>): string {
  const q: string[] = [];
  if (p.sel !== undefined && p.sel !== null) q.push(`sel=${encodeURIComponent(p.sel)}`);
  if (p.group !== undefined && p.group !== null) q.push(`status=${p.group}`);
  if (p.q !== undefined && p.q !== "") q.push(`q=${encodeURIComponent(p.q)}`);
  return `#/decisions${q.length === 0 ? "" : `?${q.join("&")}`}`;
}

/** shownText is a record's text without what stands above it already: the
 * lines of its title, status and date, when each is one whole line. */
export function shownText(r: DecisionRecord, text: string): string {
  const lines = text.split("\n");
  const plain = (s: string) => s.replace(/[*_`#[\]]/g, "").replace(/\([^()\s]*\)/g, "").replace(/\s+/g, " ").trim();
  for (const f of [r.title, r.status, r.date]) {
    if (f.text === null || f.line === null || f.file !== r.path || !/^DR-(T[34]|[SD][23])$/.test(f.row)) continue;
    const line = lines[f.line - 1];
    const next = lines[f.line] ?? "";
    // A status that goes on in the next line is one text: it stays whole.
    if (line === undefined || /^\s+\S/.test(next) || !plain(line).endsWith(plain(f.text)) || (f !== r.title && /^\S/.test(next) && !/^(?:[-*+] |\*\*|[A-Z][A-Za-z ]*:)/.test(next))) continue;
    lines[f.line - 1] = "";
  }
  return lines.join("\n");
}
