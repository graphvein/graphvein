// Which of the Overview's two views this browser shows: the facts Graphvein
// read from the code, or the page the user's own agent wrote. The address
// (#/overview?view=agent) wins over the remembered choice, so that a link
// opens what it was copied from.

export type OverviewView = "code" | "agent";

/** OVERVIEW_VIEW_KEY is the localStorage key of the chosen view. */
export const OVERVIEW_VIEW_KEY = "graphvein.overview.view.v1";

/** parseOverviewView reads a view from the address or from storage. */
export function parseOverviewView(value: string | null): OverviewView | null {
  return value === "code" || value === "agent" ? value : null;
}

/** readOverviewView is the remembered view, null without one and where
 * storage is blocked. */
export function readOverviewView(): OverviewView | null {
  try {
    return parseOverviewView(window.localStorage.getItem(OVERVIEW_VIEW_KEY));
  } catch {
    return null;
  }
}

/** writeOverviewView remembers the view; blocked storage keeps it in the
 * address only. */
export function writeOverviewView(view: OverviewView): void {
  try {
    window.localStorage.setItem(OVERVIEW_VIEW_KEY, view);
  } catch {
    // The address still holds the choice for this page.
  }
}
