// The Explorer's try-it state for the whole page (T029 part B, the
// developer's variant B): the environments of the repository or member,
// the selected one, and the decisions that go with a switch. Every guard
// is the server's (TI-8..TI-10, TI-12, TI-30, TI-48): this provider only
// asks the user and forwards the answer, so nothing here can let a
// request through that the server would refuse.
//
// Dialogs live here so any part of the page can open them: the production
// warning (one per switch to a production-labelled environment), adding an
// environment from a typed URL or a suggestion (preview, then one explicit
// confirmation), the environment settings (TLS pins, CA file, system
// proxy, limits; the same guarded edit), and a value typed for the
// session.

import { createContext, useCallback, useContext, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";

import { ApiError } from "@/api/client";
import type { ServiceOwner } from "@/api/services";
import { DESTINATION_CHANGED, isDestinationChange } from "@/api/tryit";
import type { EditAnswer, Environment, Environments, Pin, TryItClient } from "@/api/tryit";
import { useProject } from "@/shell/project";
import { announceServices } from "@/shell/service";
import { AddEnvironmentDialog, ProductionDialog, SessionAuthDialog, SettingsDialog, type SettingsPreset } from "@/sections/explorer/tryit/dialogs";

export type AddPrefill = { url: string; name?: string; label?: string; source?: string | null; /** The unused entry of base_urls whose address is confirmed for the service. */ from?: { id: string; label: string; auth: { header: string; env: string } | null }; then?: (environmentId: string, envs: Environments | null) => void };

type Dialog =
  | { kind: "add"; prefill: AddPrefill }
  | { kind: "settings"; env: Environment; preset: SettingsPreset | null; then: (() => void) | null }
  | { kind: "production"; env: Environment; then: Then | null; reason?: string }
  | { kind: "session-auth"; env: Environment; then: Then | null };

/** Then runs after a switch or an edit, with the environments read after
 * it. It never sends by itself what the page has not shown: it opens the
 * confirmation of a followed redirect, or says that a login is kept. */
type Then = (envs: Environments | null) => void;

/** TryItScope is what the page's try-it state is about while the routes
 * are split by service (ADR 0116): one service (or folder), or with
 * service null every one of parts. */
export interface TryItScope {
  service: ServiceOwner | null;
  parts: readonly ServiceOwner[];
}

export interface TryItContextValue {
  /** Null while the repository's routes are not split by service. */
  scope: TryItScope | null;
  client: TryItClient;
  envs: Environments | null;
  loadError: string | null;
  selected: Environment | null;
  /** Reads the environments again (the files are read on every request,
   * so an edit applies at once). */
  reload: () => Promise<Environments | null>;
  /** select switches the page to env (null: none). A production-labelled
   * environment first shows the warning; then runs after the server
   * recorded the switch. ask shows the warning even when the listing
   * says it was acknowledged (the server just said it was not). */
  select: (env: Environment | null, then?: Then, ask?: boolean) => void;
  openAdd: (prefill: AddPrefill) => void;
  openSettings: (env: Environment, preset?: SettingsPreset | null, then?: () => void) => void;
  openSessionAuth: (env: Environment, then?: Then) => void;
  /** A request was refused because the page showed another destination:
   * reads the services, the documents and the environments again. Nothing
   * is selected and nothing is sent. */
  readAgain: () => void;
  clearSessionAuth: (env: Environment) => void;
  /** The last error of a switch or an edit, shown in the bar. */
  notice: string | null;
}

const TryItContext = createContext<TryItContextValue | null>(null);

// A refused request whose operation is no longer where it was: its panel is
// gone, so the page says it.
let refused: { method: string; path: string } | null = null;
const refusedListeners = new Set<() => void>();

/** noteRefused is called when a panel goes away while it says that nothing
 * was sent. */
export function noteRefused(r: typeof refused): void {
  refused = r;
  for (const l of refusedListeners) l();
}

/** DestinationNotice says at the top of the page that a request was not
 * sent although its panel is gone. */
export function DestinationNotice() {
  const r = useSyncExternalStore((l) => {
    refusedListeners.add(l);
    return () => {
      refusedListeners.delete(l);
    };
  }, () => refused);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = box.current;
    // jsdom has no scrollIntoView.
    if (r !== null && el !== null && "scrollIntoView" in el) el.scrollIntoView({ block: "nearest" });
  }, [r]);
  if (r === null) return null;
  return (
    <div ref={box} role="alert" className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-dynamic/50 bg-dynamic-soft px-3 py-2 text-[13px]" data-testid="destination-notice">
      <span>
        <span className="font-mono">
          {r.method} {r.path}
        </span>
        {" "}wasn&apos;t sent because its service or address has changed. Open it again and check the address.
      </span>
      <button
        type="button"
        className="rounded underline underline-offset-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onClick={() => {
          noteRefused(null);
        }}
      >
        Dismiss
      </button>
    </div>
  );
}

/** useTryIt is the page's try-it state; null outside the Explorer. */
export function useTryIt(): TryItContextValue | null {
  return useContext(TryItContext);
}

/** errorText is an error's message for the UI. */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  return err instanceof Error ? err.message : String(err);
}

// Project mode keeps one selection per server process (TI-8), and the
// shell remounts the page when the member changes. The UI remembers the
// project environment the user chose (and acknowledged), so switching
// member selects the same project environment for the new member without a
// second dialog: the one production dialog covered every member it
// listed, and the server records an acknowledgement for each member as
// the UI selects it there. The memory keeps what the dialog listed
// ({member: base URL}) and the manifest's hash: a member that was not
// listed, a base URL that changed since, or any edit of the manifest asks
// again, so an acknowledgement never covers a destination the warning did
// not show.
interface ProjectChoice {
  project: string;
  /** The member it was selected for last: only another member selects it
   * again, never a page that reads the same member's environments anew. */
  member: string;
  id: string;
  acknowledged: boolean;
  /** The members and base URLs the production dialog listed. */
  listed: Record<string, string> | null;
  /** The manifest's hash when the choice was made. */
  manifest: string | null;
}
let projectChoice: ProjectChoice | null = null;

/** manifestHash is the project manifest's content hash in a listing. */
function manifestHash(list: Environments): string | null {
  return list.files.find((f) => f.target === "project")?.hash ?? null;
}

/** coveredBy says whether a remembered acknowledgement covers env for
 * member: the dialog listed this member with this base URL and the
 * manifest has not changed. Otherwise it says why the warning is shown
 * again. */
export function coveredBy(c: Pick<ProjectChoice, "listed" | "manifest">, member: string, env: Environment, list: Environments): { covered: true } | { covered: false; reason: string } {
  const listedUrl = c.listed?.[member];
  if (listedUrl === undefined) return { covered: false, reason: `The warning you confirmed did not list ${member}; ${env.name} sends its requests to ${env.baseUrl}.` };
  if (listedUrl !== env.baseUrl) return { covered: false, reason: `${env.name}'s base URL for ${member} changed since you confirmed: it was ${listedUrl}, it is now ${env.baseUrl}.` };
  if (c.manifest === null || c.manifest !== manifestHash(list)) return { covered: false, reason: "The project manifest changed since you confirmed this environment." };
  return { covered: true };
}

/** resetProjectChoice forgets the remembered project environment (tests). */
export function resetProjectChoice(): void {
  projectChoice = null;
}

/** editFile is the file an edit of target goes to, with its base hash. */
export function editFile(envs: Environments, target: string) {
  return envs.files.find((f) => f.target === target) ?? null;
}

/** pinsFor lists the pins an options edit keeps, in the API's form. */
export function pinsOf(env: Environment): Pin[] {
  return env.options.tls?.pins ?? [];
}

export function TryItProvider({ client, children, reloadKey, scope = null, onChanged }: { client: TryItClient; children: ReactNode; reloadKey: string; scope?: TryItScope | null; /** Called after this provider changed the selection, an environment or a typed value: the other providers of the page read theirs again. */ onChanged?: () => void }) {
  const project = useProject();
  const [envs, setEnvs] = useState<Environments | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const mounted = useRef(true);

  const reload = useCallback(async () => {
    try {
      const e = await client.environments({});
      if (mounted.current) {
        setEnvs(e);
        setLoadError(null);
      }
      return e;
    } catch (err) {
      if (mounted.current) setLoadError(errorText(err));
      return null;
    }
  }, [client]);

  // changed tells the page's other providers, then reads the list again.
  const changed = useCallback(async () => {
    onChanged?.();
    return reload();
  }, [onChanged, reload]);

  const send = useCallback(
    async (env: Environment | null, acknowledge: boolean, list: Environments, listed: Record<string, string> | null = null) => {
      // An acknowledgement is for the addresses the warning showed (TI-54).
      const shown = env === null || !acknowledge ? {} : { listed: (env.addresses ?? []).length > 0 ? (env.addresses ?? []).map((a) => ({ id: a.id, base_url: a.baseUrl })) : [{ id: "", base_url: (project !== null ? listed?.[project.repository] : undefined) ?? env.baseUrl }] };
      await client.select({ environment: env?.id ?? "", acknowledge_production: acknowledge, ...shown }, list.token);
      if (project !== null) {
        projectChoice = env !== null && env.source === "project" ? { project: project.project.project, member: project.repository, id: env.id, acknowledged: acknowledge, listed, manifest: manifestHash(list) } : null;
      }
      return changed();
    },
    [client, project, changed],
  );

  const select = useCallback(
    (env: Environment | null, then?: Then, ask = false) => {
      if (envs === null) return;
      setNotice(null);
      if (env !== null && env.production && (ask || !(env.selected && env.acknowledged))) {
        setDialog({ kind: "production", env, then: then ?? null });
        return;
      }
      send(env, false, envs).then(
        (now) => {
          then?.(now);
        },
        (err: unknown) => {
          setNotice(errorText(err));
        },
      );
    },
    [envs, send],
  );

  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    client.environments({ signal: controller.signal }).then(
      (e) => {
        setEnvs(e);
        setLoadError(null);
        // Project mode: the member changed (the page remounted); select
        // the project environment the user chose for the other member.
        const c = projectChoice;
        if (project === null || c === null || c.project !== project.project.project || c.member === project.repository || e.selected !== null) return;
        const env = e.environments.find((x) => x.id === c.id);
        if (env === undefined || (env.production && !c.acknowledged)) return;
        if (env.production) {
          const cover = coveredBy(c, project.repository, env, e);
          if (!cover.covered) {
            setDialog({ kind: "production", env, then: null, reason: cover.reason });
            return;
          }
        }
        send(env, env.production, e, c.listed).catch((err: unknown) => {
          setNotice(errorText(err));
        });
      },
      (err: unknown) => {
        if (!controller.signal.aborted) setLoadError(errorText(err));
      },
    );
    return () => {
      mounted.current = false;
      controller.abort();
    };
    // reloadKey: a new index run or an applied edit reads the list again.
  }, [client, reloadKey, project, send]);

  const selected = envs?.environments.find((e) => e.selected) ?? null;

  const value: TryItContextValue = {
    scope,
    client,
    envs,
    loadError,
    selected,
    reload,
    select,
    openAdd: (prefill) => {
      setDialog({ kind: "add", prefill });
    },
    openSettings: (env, preset = null, then) => {
      setDialog({ kind: "settings", env, preset, then: then ?? null });
    },
    openSessionAuth: (env, then) => {
      setDialog({ kind: "session-auth", env, then: then ?? null });
    },
    clearSessionAuth: (env) => {
      if (envs === null) return;
      client.auth({ environment: env.id, clear: true }, envs.token).then(
        async () => {
          await changed();
        },
        (err: unknown) => {
          setNotice(errorText(err));
        },
      );
    },
    readAgain: () => {
      announceServices();
      void changed();
    },
    notice,
  };

  const close = () => {
    setDialog(null);
  };

  // An options edit (pins, CA file, proxy) changes the environment's
  // identity: the server drops the selection, so it is selected again,
  // through the production warning when it is one.
  const afterOptions = async (env: Environment, then: (() => void) | null) => {
    const e = await changed();
    const now = e?.environments.find((x) => x.id === env.id);
    if (e === null || now === undefined) return;
    if (env.selected && !now.selected) {
      if (now.production) {
        setDialog({ kind: "production", env: now, then });
        return;
      }
      await send(now, false, e);
    }
    then?.();
  };

  return (
    <TryItContext.Provider value={value}>
      {children}
      {dialog?.kind === "production" && envs !== null && (
        <ProductionDialog
          env={dialog.env}
          client={client}
          reason={dialog.reason ?? null}
          onCancel={close}
          onConfirm={(listed) => {
            const then = dialog.then;
            close();
            send(dialog.env, true, envs, listed).then(
              (now) => {
                then?.(now);
              },
              (err: unknown) => {
                setNotice(isDestinationChange(err) ? DESTINATION_CHANGED : errorText(err));
                void changed();
              },
            );
          }}
        />
      )}
      {dialog?.kind === "add" && envs !== null && (
        <AddEnvironmentDialog
          service={scope?.service ?? null}
          shared={scope !== null && scope.service === null}
          envs={envs}
          client={client}
          prefill={dialog.prefill}
          onCancel={close}
          onApplied={(answer: EditAnswer) => {
            const then = dialog.prefill.then;
            close();
            void changed().then((e) => {
              const env = e?.environments.find((x) => x.id === answer.environment);
              if (env === undefined || e === null) return;
              // The new environment is the one the user wants to use.
              if (env.production) {
                setDialog({ kind: "production", env, then: then !== undefined ? (now) => { then(env.id, now); } : null });
                return;
              }
              send(env, false, e).then(
                (now) => {
                  then?.(env.id, now);
                },
                (err: unknown) => {
                  setNotice(errorText(err));
                },
              );
            });
          }}
        />
      )}
      {dialog?.kind === "settings" && envs !== null && (
        <SettingsDialog
          env={dialog.env}
          envs={envs}
          client={client}
          preset={dialog.preset}
          onCancel={close}
          onApplied={() => {
            const { env, then } = dialog;
            close();
            afterOptions(env, then).catch((err: unknown) => {
              setNotice(errorText(err));
            });
          }}
        />
      )}
      {dialog?.kind === "session-auth" && envs !== null && (
        <SessionAuthDialog
          env={dialog.env}
          service={scope?.service?.label ?? null}
          client={client}
          token={envs.token}
          onCancel={close}
          onSaved={() => {
            const then = dialog.then;
            close();
            void changed().then((now) => {
              then?.(now);
            });
          }}
        />
      )}
    </TryItContext.Provider>
  );
}
