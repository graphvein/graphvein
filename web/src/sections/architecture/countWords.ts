// A component's call counts in words (T096 B), shared by the Overview's
// Parts card and the map's cards, so both say what the API page says. The
// architecture answer counts a component's client and IPC calls without
// the calls inside a recognized wrapper (status wrapper), which it counts
// apart; /api/endpoints counts those in calls.total and under Wrapper.
// The chips therefore name them next to the calls: "148 client calls",
// "11 more through wrappers". The words read the same in both label styles
// (ADR 0078): plain words and the number, no id to reword.

import type { ComponentCounts } from "@/api/architecture";
import { callNoun, endpointNoun } from "@/api/categories";
import { formatCount } from "@/lib/count";

function plural(n: number, one: string, many: string): string {
  return `${formatCount(n)} ${n === 1 ? one : many}`;
}

/** CountChip is one chip: its text and, for the wrapper chips, a tooltip. */
export interface CountChip {
  text: string;
  title?: string;
  /** wrapper marks a "through wrappers" chip, which the map's one-line
   * chip row places last (the calls chip's tooltip names it too). */
  wrapper?: boolean;
}

/** wrapperTitle says what the calls through wrappers are and where the API
 * page counts them. one and many name the component's calls ("client
 * call", "client calls"), apiOne and apiMany the API page's ("client call",
 * "invoke site"). */
export function wrapperTitle(wrapped: number, calls: number, one: string, many: string, apiOne: string, apiMany: string): string {
  const what = wrapped === 1 ? `1 ${one} inside a recognized wrapper that forwards its parameter` : `${formatCount(wrapped)} ${many} inside a recognized wrapper that forward its parameter`;
  const sites = calls > 0 ? `, already among the ${plural(calls, one, many)}` : "";
  return `${what}: the requests are the wrapper's call sites${sites}. The API page counts both, ${plural(calls + wrapped, apiOne, apiMany)} in all, and lists these under Wrapper.`;
}

/** ipcFrameworks are the frameworks of a component's IPC records. */
export function ipcFrameworks(k: ComponentCounts): string[] {
  if (k.ipc_framework === "electron") return ["electron"];
  if (k.ipc_framework === "mixed") return ["electron", "tauri"];
  return k.ipc_commands + k.ipc_calls > 0 ? ["tauri"] : [];
}

/** ipcCommands is "31 channels" for an Electron app, "3 IPC commands" for
 * Tauri, "34 commands and channels" for both. */
export function ipcCommands(k: ComponentCounts): string {
  const f = ipcFrameworks(k);
  return !f.includes("electron") ? plural(k.ipc_commands, "IPC command", "IPC commands") : `${formatCount(k.ipc_commands)} ${endpointNoun("tauri_ipc", k.ipc_commands, f)}`;
}

/** ipcCallWords name a component's IPC calls, here and on the API page. */
export function ipcCallWords(k: ComponentCounts): [string, string, string, string] {
  const f = ipcFrameworks(k);
  if (!f.includes("electron")) return ["IPC call", "IPC calls", "invoke site", "invoke sites"];
  const one = callNoun("tauri_ipc", 1, f), many = callNoun("tauri_ipc", 2, f);
  return [one, many, one, many];
}

/** callChips are the client and IPC call chips of a component: the calls,
 * then the calls through wrappers ("11 more through wrappers", or "3
 * client calls through wrappers" when the component has no other). Zero
 * counts are left out. ipc false leaves the IPC calls out (the Overview's
 * Parts rows show IPC commands only). */
export function callChips(k: ComponentCounts, ipc = true): CountChip[] {
  const out: CountChip[] = [];
  const add = (calls: number, wrapped: number, one: string, many: string, apiOne: string, apiMany: string) => {
    const title = wrapperTitle(wrapped, calls, one, many, apiOne, apiMany);
    if (calls > 0) out.push(wrapped > 0 ? { text: plural(calls, one, many), title: `${formatCount(wrapped)} more through wrappers: ${title}` } : { text: plural(calls, one, many) });
    if (wrapped > 0) {
      out.push({ text: calls > 0 ? `${formatCount(wrapped)} more through wrappers` : `${plural(wrapped, one, many)} through wrappers`, title, wrapper: true });
    }
  };
  add(k.client_calls, k.client_wrapper_calls, "client call", "client calls", "client call", "client calls");
  if (k.rpc_calls > 0) out.push({ text: plural(k.rpc_calls, "procedure call", "procedure calls") });
  if (ipc) add(k.ipc_calls, k.ipc_wrapper_calls, ...ipcCallWords(k));
  return out;
}
