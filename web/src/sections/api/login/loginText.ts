// The words of the login checks (ADR 0131): one place, so the list, the
// route's page, the filter and the preview say the same.

import type { LoginAssumption, LoginBrief, LoginCheck, LoginCheckStep, LoginState, LoginStep, LoginTable, MarkedRoute } from "@/api/loginCheck";
import type { MarkerHit, MarkerKind } from "@/lib/markers";
import { assumption, sentence, type Assumption, type SharedWords } from "@/lib/assumptions";
import { codeName, counted, namesText, plainText, type Noun } from "@/lib/words";

/** STATE_TITLE heads the section and names the marker. */
export const STATE_TITLE: Record<LoginState, string> = {
  none_seen: "No login check seen",
  not_known: "Login check not known",
  seen: "Login check seen",
  declared: "Login check declared by you",
};

/** STATE_SHORT stands where "Login check" is said beside it. */
export const STATE_SHORT: Record<LoginState, string> = { none_seen: "None seen", not_known: "Not known", seen: "Seen", declared: "Declared by you" };

export const STATE_MARKER: Record<LoginState, MarkerKind> = { none_seen: "login_none", not_known: "login_unknown", seen: "login_seen", declared: "login_declared" };

/** BEHIND names the filter value of the routes without a login check that
 * nothing but routes with one were found to call. */
export const BEHIND = "None seen, but called only behind a check";

/** FRONT_ASSUMES is what the callers of a route rest on. */
export const FRONT_ASSUMES = "Assumes that the calls reach this service, as its name and address in the repository's files say.";

export const OPEN_BY_YOU = "Open on purpose, declared by you";

/** loginHit is a row's marker: the state with the name of the check, and
 * the reason as a second line. */
export function loginHit(b: LoginBrief): MarkerHit {
  const text = `${STATE_TITLE[b.state]}${b.name === null ? "" : `: ${codeName(b.name)}`}${b.open ? ". The route is open on purpose." : ""}`;
  const note = [b.why === null ? "" : `Why: ${b.why}`, b.front === null ? "" : `${sentence(b.front)}.`].filter((x) => x !== "").join(" ");
  return { kind: STATE_MARKER[b.state], text, ...(note === "" ? {} : { note }) };
}

/** loginAria is the state in a row's accessible name. */
export function loginAria(b: LoginBrief | undefined): string {
  return b === undefined ? "" : `, ${STATE_TITLE[b.state].toLowerCase()}`;
}

/** runsInHandler says whether a step runs in the handler, or is it. */
export function runsInHandler(s: LoginStep): boolean {
  return s.place === "handler" || s.own;
}

/** runsText says when a step runs, and where the code makes it run. */
export function runsText(s: LoginStep): string {
  if (runsInHandler(s)) return `In the handler at line ${String(s.line)}`;
  const set = s.place === "annotation" || s.place === "rules" || s.place === "file" || s.place === "spec";
  return `Before the handler, ${set ? "set" : "registered"} at ${s.file}:${String(s.line)}`;
}

/** answersText is what a request without a login gets; null when the code
 * does not show it. */
export function answersText(c: LoginCheckStep): string | null {
  if (c.answers.length === 0) return null;
  const statuses = c.answers.filter((a) => /^\d+$/.test(a));
  const others = c.answers.filter((a) => !/^\d+$/.test(a)).map((a) => (a.startsWith("redirect") ? a.replace(/^redirect/, "redirects") : `answers ${a}`));
  const all = [...(statuses.length > 0 ? [`answers ${statuses.join(" or ")}`] : []), ...others].join(" or ");
  return all.charAt(0).toUpperCase() + all.slice(1);
}

/** furtherOf are the further checks at another place than the check's own
 * call: what that asks is alsoAsksFor. */
export function furtherOf(c: LoginCheckStep): LoginCheckStep["further"] {
  return c.alsoAsksFor === null ? c.further : c.further.filter((f) => f.text !== c.name || f.file !== c.file || f.line !== c.line);
}

/** sharedBy is what several checks of a route have in common, which is said
 * once: the answer without a login, the assumptions and the function. */
export function sharedBy(checks: readonly LoginCheckStep[]): { answers: string | null; assumptions: LoginAssumption[]; function: LoginCheckStep | null } {
  const [first] = checks;
  if (first === undefined) return { answers: null, assumptions: [], function: null };
  const same = (of: (c: LoginCheckStep) => string) => checks.every((c) => of(c) === of(first));
  return {
    answers: same((c) => answersText(c) ?? "") ? answersText(first) : null,
    assumptions: same((c) => JSON.stringify(c.assumptions)) ? first.assumptions : [],
    function: first.defined !== null && same((c) => JSON.stringify([c.defined, c.func])) ? first : null,
  };
}

/** apartText is what tells one of several checks apart, below its call: for
 * which routes it stands and what it asks beyond a login. */
export function apartText(c: LoginCheckStep, sharesAnswer: boolean): string {
  const stands = runsInHandler(c) ? "in the handler" : c.standsFor;
  const answers = sharesAnswer ? null : answersText(c);
  const parts = [stands, c.alsoAsksFor === null ? null : `also asks for ${c.alsoAsksFor}`, answers === null ? null : answers.charAt(0).toLowerCase() + answers.slice(1)].filter((x) => x !== null);
  const all = parts.join(" · ");
  return all.charAt(0).toUpperCase() + all.slice(1);
}

/** nameOf is a step as the page names it. */
export function nameOf(s: LoginStep): string {
  return codeName(s.name);
}

/** placeOf is where the step's function is declared, else where the code
 * makes it run. */
export function placeOf(s: LoginStep): { file: string; line: number } {
  return s.defined ?? { file: s.file, line: s.line };
}

const tableText = (t: LoginTable) => `${t.name} (${t.operations.join(", ")})`;

const NOUNS: Record<string, Noun> = {
  route: { one: "route", many: "routes" },
  server_action: { one: "server action", many: "server actions" },
  rpc_procedure: { one: "procedure", many: "procedures" },
};

/** nounOf is what a list with these kinds holds; a node's id starts with its
 * kind. */
export function nounOf(kinds: readonly string[]): Noun {
  const all = new Set(kinds.map((k) => k.split(":", 1)[0] ?? k).filter((k) => k in NOUNS));
  const [first = "route"] = all;
  return (all.size > 1 ? undefined : NOUNS[first]) ?? { one: "entry point", many: "entry points" };
}

/** tablesText is what the route writes, apart from what only its login
 * check writes. */
export function tablesText(c: LoginCheck): string {
  const own = c.tables.map(tableText).join(", ");
  const check = c.tablesByCheck.length === 0 ? "" : `The login check itself writes to ${namesText(c.tablesByCheck.map(tableText))}.`;
  const rest = c.tablesComplete ? "" : c.tablesUnread !== null ? `${own === "" ? "Not known. " : ""}${c.tablesUnread}` : `Graphvein couldn't read every write of this ${nounOf([c.kind]).one}.`;
  const first = own !== "" ? `${own}.` : check !== "" || rest !== "" ? "" : "No table seen";
  return [first, check, rest].filter((x) => x !== "").join(" ");
}

/** declaredStep is the step the user's mark is on: the declaration says
 * where it runs, the step also where the function is declared. */
export function declaredStep(c: LoginCheck): LoginStep | null {
  const d = c.declared;
  if (d === null) return null;
  return c.steps.find((s) => s.func?.name === d.function && s.file === d.file && s.line === d.line) ?? null;
}

/** restText is the end of the section's closed line: the check and its
 * place, or the short reason. */
export function restText(c: LoginCheck): { count?: string; name: string | null; text: string } {
  const [check] = c.checks;
  if (c.state === "seen" && check !== undefined) {
    const p = placeOf(check);
    return { ...(c.checks.length > 1 ? { count: `${String(c.checks.length)} checks` } : {}), name: nameOf(check), text: `${p.file}:${String(p.line)}` };
  }
  if (c.state === "declared" && c.declared !== null) {
    const step = declaredStep(c);
    const p = step === null ? c.declared : placeOf(step);
    return { name: c.declared.function, text: `${p.file}:${String(p.line)}` };
  }
  if (c.state === "none_seen" && c.openByYou !== null) return { name: null, text: OPEN_BY_YOU };
  // Who calls the route says more than that nothing was found in it.
  if (c.state === "none_seen" && c.front !== null) return { name: null, text: sentence(c.front.line) };
  return { name: null, text: c.why ?? "" };
}

/** routesText is "This route" or "These 3 routes". */
export function routesText(routes: readonly { id: string }[]): string {
  const noun = nounOf(routes.map((r) => r.id));
  return routes.length === 1 ? `This ${noun.one}` : `These ${counted(routes.length, noun)}`;
}

/** changeGroups are the routes a mark changes, by what they show after. */
export function changeGroups(op: "mark" | "unmark" | "open" | "close", changes: readonly MarkedRoute[]): { title: string; routes: MarkedRoute[] }[] {
  if (changes.length === 0) return [];
  if (op === "open") return [{ title: `${routesText(changes)} will show “${OPEN_BY_YOU}”`, routes: [...changes] }];
  if (op === "close") return [{ title: `${routesText(changes)} will no longer show “${OPEN_BY_YOU}”`, routes: [...changes] }];
  const by = new Map<LoginState, MarkedRoute[]>();
  for (const c of changes) by.set(c.after, [...(by.get(c.after) ?? []), c]);
  return [...by].map(([state, routes]) => ({ title: `${routesText(routes)} will show “${STATE_TITLE[state]}”`, routes }));
}

/** assumptionOf is a login check's assumption as every page shows one. Two
 * checks may rest on the same kind with other values, so the text is part
 * of its id. */
export function assumptionOf(a: LoginAssumption): Assumption {
  return assumption({ id: `${a.id} ${a.text}`, rule: a.id, text: a.text });
}

/** assumedWords say above a list what its login checks rest on: "The login
 * check of 9 routes works only if settings.main.apiKey is not empty." */
export function assumedWords(noun: Noun): SharedWords {
  const of = (n: number) => `The login check of ${counted(n, noun)}`;
  return { before: (n) => `${of(n)} works only if `, several: (n) => `${of(n)} rests on`, longest: 120 };
}

/** worksOnlyIf is the same for the check of one route: its marker and its
 * opened section. */
export function worksOnlyIf(list: readonly LoginAssumption[], which = "This login check works"): string {
  return `${which} only if ${list.map((a) => assumptionOf(a).full).join(", and ")}.`;
}

/** assumedTitle is worksOnlyIf as a tooltip, without code marks. */
export function assumedTitle(list: readonly LoginAssumption[]): string {
  return plainText(worksOnlyIf(list));
}
