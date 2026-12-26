// Open and closed parts of a page, in one place: a part names itself with
// an id and its default, and the reader's choice is kept in this browser
// when it is worth keeping (a section, not one response). A FoldScope adds
// "Expand all / Collapse all" for the parts below it; a part outside of a
// scope keeps its own state.

import { createContext, useContext, useMemo, useState, type ReactNode } from "react";

/** FOLDS_KEY is the localStorage key of the choices: {id: open}. */
export const FOLDS_KEY = "graphvein.folds";

function readFolds(): Record<string, boolean> {
  try {
    const v: unknown = JSON.parse(window.localStorage.getItem(FOLDS_KEY) ?? "{}");
    if (typeof v !== "object" || v === null) return {};
    return Object.fromEntries(Object.entries(v).filter((e): e is [string, boolean] => typeof e[1] === "boolean"));
  } catch {
    // Blocked storage or a value another program wrote: the defaults.
    return {};
  }
}

function writeFold(id: string, open: boolean): void {
  try {
    window.localStorage.setItem(FOLDS_KEY, JSON.stringify({ ...readFolds(), [id]: open }));
  } catch {
    // Blocked storage: the choice lasts for this page.
  }
}

interface Scope {
  isOpen: (id: string, byDefault: boolean) => boolean;
  set: (id: string, open: boolean) => void;
  /** What the last "all" button did; null before the first. */
  all: boolean | null;
  setAll: (open: boolean) => void;
}

const ScopeContext = createContext<Scope | null>(null);

/** FoldScope gives the parts below it a shared "Expand all". That button
 * is not remembered: the next page starts with the reader's own choices. */
export function FoldScope({ children }: { children: ReactNode }) {
  const [stored] = useState(readFolds);
  const [here, setHere] = useState<Record<string, boolean>>({});
  const [all, setAll] = useState<boolean | null>(null);
  const scope = useMemo<Scope>(
    () => ({
      isOpen: (id, byDefault) => here[id] ?? all ?? stored[id] ?? byDefault,
      set: (id, open) => {
        setHere((h) => ({ ...h, [id]: open }));
      },
      all,
      setAll: (open) => {
        setAll(open);
        setHere({});
      },
    }),
    [here, all, stored],
  );
  return <ScopeContext.Provider value={scope}>{children}</ScopeContext.Provider>;
}

/** useFoldAll is the scope's "all" state and its setter; null outside. */
export function useFoldAll(): Pick<Scope, "all" | "setAll"> | null {
  return useContext(ScopeContext);
}

/** useFold is one part's state and its setter. */
export function useFold(id: string, { open: byDefault = false, remember = true }: { open?: boolean; remember?: boolean } = {}): [boolean, (open: boolean) => void] {
  const scope = useContext(ScopeContext);
  const [own, setOwn] = useState(() => (remember ? readFolds()[id] : undefined));
  const open = scope !== null ? scope.isOpen(id, byDefault) : (own ?? byDefault);
  return [
    open,
    (next) => {
      if (scope !== null) scope.set(id, next);
      else setOwn(next);
      if (remember) writeFold(id, next);
    },
  ];
}
