// Project mode in the shell (T022 B9; P8: one project per server, with a
// repository filter). ProjectRoot asks the server whether it serves a
// project; a single-repository server renders the shell exactly as before.
// Under `serve --project` the selected member is named on every request
// (api/client.ts withRepository), and the whole shell (sidebar included)
// remounts when it changes, so no section shows one member's data
// under another member's name.
//
// The selection is never silent: without a stored choice the first member
// is selected and the sidebar's member list says so beside it ("shown by
// default: choose a repository", ProjectMembers.tsx).

import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { isOlderIndex, setRequestRepository } from "@/api/client";
import { fetchProject, type Project, type ProjectFetcher } from "@/api/project";
import { useHash } from "@/router";
import { readLocation, WHOLE_MEMBER, writeLocation } from "@/shell/workspace/location";
import { useWorkspace } from "@/shell/workspace/WorkspaceRoot";

/** REPOSITORY_KEY prefixes the localStorage key of the chosen member, per
 * project name (localStorage is per server address already). */
export const REPOSITORY_KEY = "graphvein.repository.v1";

function storageKey(project: string): string {
  return `${REPOSITORY_KEY}.${project}`;
}

/** readChoice returns the stored member of project when it is still a
 * member; anything else reads as no choice. Blocked storage too. */
export function readChoice(project: Project): string | null {
  try {
    const v = window.localStorage.getItem(storageKey(project.project));
    return v !== null && project.members.some((m) => m.repository === v) ? v : null;
  } catch {
    return null;
  }
}

function writeChoice(project: string, repository: string): void {
  try {
    window.localStorage.setItem(storageKey(project), repository);
  } catch {
    // Blocked storage: the choice lasts for this page.
  }
}

/** WHOLE_KEY prefixes the localStorage key of "All", per project name: "0"
 * once a member was chosen, else the whole project. */
export const WHOLE_KEY = "graphvein.whole.v1";

function readWhole(project: Project): boolean {
  if (project.members.length < 2) return false;
  try {
    return window.localStorage.getItem(`${WHOLE_KEY}.${project.project}`) !== "0";
  } catch {
    return true;
  }
}

function writeWhole(project: string, whole: boolean): void {
  try {
    window.localStorage.setItem(`${WHOLE_KEY}.${project}`, whole ? "1" : "0");
  } catch {
    // Blocked storage: the choice lasts for this page.
  }
}

/** PROJECT_POLL_MS is how often the project document is asked again, the
 * status's cadence. */
export const PROJECT_POLL_MS = 30_000;

/** OLDER_POLL_MS is how often an index of an earlier version is asked again
 * whether it can be read now. */
const OLDER_POLL_MS = 2_000;

/** ProjectState is what the shell knows in project mode. */
export interface ProjectState {
  project: Project;
  /** The member every request names. */
  repository: string;
  /** False while the first member is shown by default (no choice made). */
  explicit: boolean;
  select: (repository: string) => void;
  /** The Architecture section shows the whole project ("All"), where a
   * project opens; choosing a member ends it. Every other section answers
   * for one member. */
  whole: boolean;
  selectWhole: () => void;
  /** The member the pointer or the focus rests on in the list: its
   * components light up on the map of the whole project. */
  pointed: string | null;
  point: (repository: string | null) => void;
  /** Requests /api/v0/project again (after a re-index, or on demand). */
  refresh: () => void;
}

const ProjectContext = createContext<ProjectState | null>(null);

/** isArchitecture reports the section that can show a whole project. */
const isArchitecture = (hash: string): boolean => /^#\/architecture(?:$|[?/])/.test(hash);

/** useWholeShown reports that the page shows the whole project now: "All" is
 * the scope and the Architecture section is open. */
export function useWholeShown(state: ProjectState | null): boolean {
  const hash = useHash();
  return state !== null && state.whole && isArchitecture(hash);
}

/** useProject is the project state, or null on a single-repository
 * server (and in component tests). */
export function useProject(): ProjectState | null {
  return useContext(ProjectContext);
}

/** ProjectProvider holds the project document and the selected member. It
 * sets the request repository during render, before any section below it
 * renders and requests. */
export function ProjectProvider({ initial, fetcher = fetchProject, children }: { initial: Project; fetcher?: ProjectFetcher; children: (repository: string) => ReactNode }) {
  const [project, setProject] = useState(initial);
  // A member named by the page URL (a copied link or a workspace switch,
  // T038) wins over the stored choice.
  // Only under a workspace list does the page URL carry the member.
  const inWorkspace = useWorkspace() !== null;
  const [choice, setChoice] = useState<string | null>(() => {
    const named = inWorkspace ? readLocation().member : null;
    return named !== null && initial.members.some((m) => m.repository === named) ? named : readChoice(initial);
  });
  // A link names one member or the whole project; on the Architecture section
  // it decides over this browser's choice.
  const hash = useHash();
  const mapped = isArchitecture(hash);
  const [whole, setWhole] = useState(() => {
    const named = inWorkspace ? readLocation().member : null;
    if (named === WHOLE_MEMBER) return true;
    return named !== null && mapped ? false : readWhole(initial);
  });
  const [tick, setTick] = useState(0);
  const first = project.members[0]?.repository ?? "";
  const many = project.members.length > 1;
  const repository = choice !== null && project.members.some((m) => m.repository === choice) ? choice : first;
  // Every request below names this member (api/client.ts).
  setRequestRepository(repository);
  // The URL names the shown member, so a copied link opens it (WS-50).
  useEffect(() => {
    if (!inWorkspace) return;
    const loc = readLocation();
    const shown = whole && mapped && many ? WHOLE_MEMBER : repository;
    if (loc.member !== shown) writeLocation({ ws: loc.ws, member: shown }, window.location.hash, "replace");
  }, [repository, inWorkspace, whole, mapped, many]);
  // The page is drawn before the members' files are compared; then it asks for
  // the result.
  const unchecked = initial.members.some((m) => m.freshness.state === "checking");
  const asking = useRef(false);
  useEffect(() => {
    if (tick === 0 && !unchecked) return;
    asking.current = true;
    const controller = new AbortController();
    fetcher({ signal: controller.signal })
      .then((probe) => {
        if (probe.kind === "project") setProject(probe.project);
      })
      .catch(() => {
        // The member list keeps the last answer; the sections report failures.
      })
      .finally(() => {
        if (!controller.signal.aborted) asking.current = false;
      });
    return () => {
      controller.abort();
    };
  }, [tick, fetcher, unchecked]);
  // Freshness and the link pass change with re-indexes (this server's or
  // another process's): ask again at the status cadence while the tab is
  // visible, and when it becomes visible.
  useEffect(() => {
    const tickIfVisible = () => {
      if (document.visibilityState === "visible" && !asking.current) setTick((t) => t + 1);
    };
    const timer = window.setInterval(tickIfVisible, PROJECT_POLL_MS);
    document.addEventListener("visibilitychange", tickIfVisible);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", tickIfVisible);
    };
  }, []);
  const [pointed, setPointed] = useState<string | null>(null);
  const select = useCallback(
    (name: string) => {
      writeChoice(project.project, name);
      writeWhole(project.project, false);
      setChoice(name);
      setWhole(false);
      setPointed(null);
    },
    [project.project],
  );
  const selectWhole = useCallback(() => {
    writeWhole(project.project, true);
    setWhole(true);
  }, [project.project]);
  const refresh = useCallback(() => {
    setTick((t) => t + 1);
  }, []);
  const value = useMemo<ProjectState>(() => ({ project, repository, explicit: choice === repository, select, refresh, whole: whole && many, selectWhole, pointed, point: setPointed }), [project, repository, choice, select, refresh, whole, many, selectWhole, pointed]);
  return <ProjectContext.Provider value={value}>{children(repository)}</ProjectContext.Provider>;
}

/** ProjectRoot is the page: it asks whether the server serves a project
 * and renders shell(null) for a single-repository server (or when the
 * question cannot be answered: the shell's own status request then shows
 * the failure), or the project provider around shell(repository). */
export function ProjectRoot({
  fetcher = fetchProject,
  shell,
  single = false,
  placeholder,
}: {
  fetcher?: ProjectFetcher;
  shell: (repository: string | null) => ReactNode;
  /** single: the workspace list already says the index is a repository,
   * so the shell renders at once without asking (T038). */
  single?: boolean;
  /** placeholder is shown while the question is open (the workspace's
   * skeleton shell); a blank page otherwise. */
  placeholder?: ReactNode;
}) {
  const [probe, setProbe] = useState<{ kind: "loading" } | { kind: "single" } | { kind: "project"; project: Project }>(single ? { kind: "single" } : { kind: "loading" });
  useEffect(() => {
    if (single) return;
    const controller = new AbortController();
    let timer: number | undefined;
    const ask = () => {
      fetcher({ signal: controller.signal, wait: false })
        .then((p) => {
          setProbe(p);
        })
        .catch((err: unknown) => {
          if (controller.signal.aborted) return;
          setProbe({ kind: "single" });
          // An index of an earlier version answers once a re-index upgraded
          // it: only then is it known to be a project.
          if (err instanceof Error && isOlderIndex(err)) timer = window.setTimeout(ask, OLDER_POLL_MS);
        });
    };
    ask();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [fetcher, single]);
  if (probe.kind === "loading") return placeholder ?? <div aria-busy="true" className="h-screen bg-background" />;
  if (probe.kind === "single") {
    setRequestRepository(null);
    return shell(null);
  }
  if (probe.project.members.length === 0) {
    return <p className="p-6 text-sm">Project {probe.project.project} has no members.</p>;
  }
  return (
    <ProjectProvider initial={probe.project} fetcher={fetcher}>
      {(repository) => shell(repository)}
    </ProjectProvider>
  );
}
