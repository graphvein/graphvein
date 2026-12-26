// The comparison as the Changes section shows it (ADR 0116): the compare
// chip's own answer, or while a service is chosen the same comparison with
// that service's changes only. The shell's sidebar and the section read
// one state; the chip and the other views' markers stay the whole
// comparison's.

import { createContext, useContext, useMemo, type ReactNode } from "react";

import type { ChangesSummary } from "@/api/changes";
import { useApiRequest, type RequestState } from "@/hooks/useApiRequest";
import { useCheckedAnswer, useCompare } from "@/shell/compare";
import { serviceOptions, ServiceSelect, useServiceChoice, useServicesVersion, type ServiceOption } from "@/shell/service";

export interface ChangesView {
  /** The summary to show: of the chosen service, or of every one. */
  state: RequestState<ChangesSummary>;
  /** Empty while the routes are not split by service. */
  options: ServiceOption[];
  /** The whole comparison's total ("All services"). */
  total: number;
  service: string | null;
  setService: (service: string | null) => void;
}

const ViewContext = createContext<ChangesView | null>(null);

/** useChangesViewState computes the view; active while the Changes section
 * is shown, the only one it writes the address of. */
export function useChangesViewState(active: boolean): ChangesView {
  const c = useCompare();
  const version = useServicesVersion();
  const all = c.summary.state;
  const data = all.kind === "ok" ? all.data : null;
  const owners = data?.services;
  const [service, setService] = useServiceChoice(active && (owners ?? []).length > 0);
  const scoped = useApiRequest(service === null || c.comparison === null ? null : `summary-of#${c.comparison}#${service}#${String(version)}`, (signal) => c.client.summary(c.choice.base, { signal }, service));
  const checked = useCheckedAnswer(c, scoped.state);
  return useMemo(
    () => ({
      state: service === null ? all : checked,
      options: serviceOptions((owners ?? []).map((owner) => ({ owner, n: owner.changes }))),
      total: data?.summary.total ?? 0,
      service,
      setService,
    }),
    [all, checked, owners, data, service, setService],
  );
}

export function ChangesViewProvider({ view, children }: { view: ChangesView; children: ReactNode }) {
  return <ViewContext.Provider value={view}>{children}</ViewContext.Provider>;
}

/** useChangesView is the shell's view, or the compare chip's answer
 * without one (component tests). */
export function useChangesView(): ChangesView {
  const c = useCompare();
  return useContext(ViewContext) ?? { state: c.summary.state, options: [], total: 0, service: null, setService: () => undefined };
}

/** ChangesServiceSelect is the view's select; nothing while the routes are
 * not split by service. */
export function ChangesServiceSelect() {
  const v = useChangesView();
  if (v.options.length === 0) return null;
  return <ServiceSelect options={v.options} service={v.service} onService={v.setService} title="Show the changes in one service's folder" all={v.total} />;
}
