// The middleware of a link (T145): what runs before the routes the link's
// calls reach. The server sends it as a list; at rest the cell names the
// first one (a declared login leads) and how many more there are.

import { useState } from "react";

import type { Middleware, MiddlewareItem } from "@/api/architecture";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";

/** The entries an opened list shows before "Show all". */
const FIRST = 8;
const INLINE = "inline function";
const LINK = "underline decoration-foreground/30 underline-offset-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** shortCode keeps a long call's name: "excludeRumBodyParser(…)". */
function shortCode(code: string): string {
  if (code.length <= 34) return code;
  const open = code.indexOf("(");
  return open > 0 && open <= 34 ? `${code.slice(0, open)}(…)` : `${code.slice(0, 32)}…`;
}

function Name({ item }: { item: MiddlewareItem }) {
  return (
    <span className={cn(item.name !== INLINE && "font-mono text-[12.5px]")} title={item.name}>
      {shortCode(item.name)}
    </span>
  );
}

/** entries counts a list's entries: an inline function that one route has
 * twice is two. */
const entries = (m: Middleware) => m.items.reduce((n, i) => n + i.times, 0);

/** middlewareNote is the line under the names. */
export function middlewareNote(m: Middleware): string {
  const n = entries(m);
  const parts: string[] = [];
  if (n > 0) parts.push(`${n === 1 ? "runs" : "run"} before the route`);
  if (m.unread > 0) parts.push(`${formatCount(m.unread)}${n > 0 ? " more" : ""} ${m.unread === 1 ? "place" : "places"} couldn't be read`);
  return parts.join("; ");
}

/** middlewareHead is the cell's first line when the list names nothing. */
export function middlewareHead(m: Middleware): string {
  const login = m.documented.filter((d) => d !== "none");
  if (login.length > 0) return "Listed in the OpenAPI file only";
  if (m.unread > 0 || m.earlier > 0 || m.unknown === m.calls) return "Not known";
  if (m.documented.length > 0) return "The OpenAPI file lists no login";
  return "None";
}

/** MiddlewareList is the cell's content. */
export function MiddlewareList({ list: m }: { list: Middleware }) {
  const [open, setOpen] = useState(false);
  const [all, setAll] = useState(false);
  const first = m.items[0];
  const n = entries(m);
  const note = middlewareNote(m);
  const documented = m.documented.filter((d) => d !== "none");
  return (
    <div data-testid="middleware">
      <div>
        {first === undefined ? middlewareHead(m) : <Name item={first} />}
        {n > 1 && (
          <>
            {` and ${formatCount(n - 1)} more · `}
            <button type="button" className={LINK} aria-expanded={open} onClick={() => { setOpen((o) => !o); }}>
              {open ? "Hide" : "Show"}
            </button>
          </>
        )}
      </div>
      {open && (
        <ul className="my-1 grid gap-0.5 text-xs">
          {m.items.slice(0, all ? undefined : FIRST).map((i) => (
            <li key={`${i.name}|${i.at}`}>
              <Name item={i} />
              <span className="text-muted-foreground">
                {i.times > 1 && ` ×${formatCount(i.times)}`}
                {i.at !== "" && ` for ${i.at}`}
                {i.login && " · login"}
                {m.calls > 1 && ` · ${formatCount(i.calls)} of ${formatCount(m.calls)} calls`}
              </span>
            </li>
          ))}
          {m.items.length > FIRST && !all && (
            <li>
              <button type="button" className={LINK} onClick={() => { setAll(true); }}>
                Show all
              </button>
            </li>
          )}
          {m.unknown > 0 && <li className="text-muted-foreground">Not known for {formatCount(m.unknown)} of {formatCount(m.calls)} calls.</li>}
          {m.earlier > 0 && <li className="text-muted-foreground">{m.earlier === 1 ? "An earlier route" : `Up to ${formatCount(m.earlier)} earlier routes`} may run first.</li>}
          {documented.length > 0 && <li className="text-muted-foreground">Listed in the OpenAPI file: {documented.join(", ")}</li>}
        </ul>
      )}
      {note !== "" && <div className="text-xs text-muted-foreground">{note.charAt(0).toUpperCase() + note.slice(1)}.</div>}
      {first === undefined && documented.length > 0 && <div className="text-xs text-muted-foreground">{documented.join(", ")}</div>}
    </div>
  );
}
