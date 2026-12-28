// The Overview's second view: a page in words that the user's own agent
// wrote from what Graphvein gave it (ADR 0132, ADR 0133). It chooses between
// the states of the page; the sentences about a file that cannot be read, a
// page left aside and changed code are the server's and are shown as sent.
//
// The page's text comes from a model that read the repository, which may be
// hostile: it is drawn as characters, with names in code marks and nothing
// else. No address in it becomes a link and no picture is loaded.

import { useRef, useState, type KeyboardEvent } from "react";

import { fetchOverviewPage, type OverviewPage, type OverviewPageFetcher } from "@/api/overviewPage";
import type { SourceClient } from "@/api/source";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";
import { AgentBubble } from "@/lib/markers";
import { useWideWindow } from "@/shell/sidebarMode";
import { LeftAside, PageHeader, WrittenBy } from "@/sections/overview/agent/PageHeader";
import { LINK } from "@/sections/overview/agent/look";
import { CopyInstruction, Failed } from "@/sections/overview/agent/parts";
import { ReferencesBelow, SideReferences } from "@/sections/overview/agent/References";
import { listStatements, REFERENCES_ID, Statements } from "@/sections/overview/agent/Statements";
import { TextSheet } from "@/sections/overview/agent/TextSheet";

export interface AgentPageProps {
  /** Changes with every status answer: a page is handed in without an index
   * run, so the run alone does not say that there is a new one. */
  poll: number;
  /** The index run the shell knows. */
  run: string;
  /** The project's member, null for a single repository. */
  member: string | null;
  fetcher?: OverviewPageFetcher | undefined;
  source?: SourceClient | undefined;
}

export function AgentPage({ poll, run, member, fetcher = fetchOverviewPage, source }: AgentPageProps) {
  const { requestEditor } = useEditor();
  const [previous, setPrevious] = useState(false);
  const request = useApiRequest(
    JSON.stringify(["overview-page", member, run, poll, previous, requestEditor ?? null]),
    (signal) => fetcher({ previous, ...withEditor(requestEditor) }, { signal }),
    requestEditor === undefined,
  );
  const state = useKept(request.state, JSON.stringify([member, previous]));
  if (state.kind === "failed") return <Failed what="The page" error={state.error} retry={request.retry} />;
  if (state.kind !== "ok") return <Loading />;
  const page = state.data;
  if (page.index === null) return <NotIndexed page={page} />;
  if (page.state === "written") {
    return <Written key={String(previous)} page={page} previous={previous} onPrevious={setPrevious} source={source} />;
  }
  if (previous && page.state === "none") {
    // The earlier page left the file while it was shown.
    setPrevious(false);
    return <Loading />;
  }
  if (page.state === "none") return <NoPage page={page} fetcher={fetcher} />;
  return (
    <div className="grid max-w-[720px] gap-3" data-testid="page-unreadable">
      <p className="m-0 text-[14px] [overflow-wrap:anywhere]">{page.reason ?? `This version of the web page does not know the state "${page.state}".`}</p>
      {page.instruction !== null ? <CopyInstruction instruction={page.instruction} missing={null} label="Copy instruction" /> : page.no_instruction !== null && <p className="m-0 text-[13px] text-muted-foreground [overflow-wrap:anywhere]">{page.no_instruction}</p>}
      {page.left_aside !== null && <LeftAside text={page.left_aside} />}
    </div>
  );
}

function Loading() {
  return (
    <div className="grid max-w-[720px] gap-3 pt-2" aria-busy="true" data-testid="page-loading">
      <span className="sr-only">Loading the page</span>
      <Skeleton className="h-5 w-2/3" />
      <Skeleton className="h-28" />
    </div>
  );
}

function NotIndexed({ page }: { page: OverviewPage }) {
  return (
    <div className="grid max-w-[720px] gap-2 text-[14px]" data-testid="page-not-indexed">
      <p className="m-0">This repository is not indexed yet.</p>
      {page.written !== null ? (
        <p className="m-0">
          <WrittenBy written={page.written} /> Graphvein shows the page again after the next index run.
        </p>
      ) : (
        page.no_instruction !== null && <p className="m-0">{page.no_instruction}</p>
      )}
      {page.left_aside !== null && <LeftAside text={page.left_aside} />}
    </div>
  );
}

/** about rounds the length of the package to hundreds, for a sentence. */
function about(characters: number): string {
  return (characters < 100 ? characters : Math.round(characters / 100) * 100).toLocaleString("en-US");
}

function NoPage({ page, fetcher }: { page: OverviewPage; fetcher: OverviewPageFetcher }) {
  const [sheet, setSheet] = useState(false);
  const see = page.characters !== null && (
    <button
      type="button"
      className={LINK}
      onClick={() => {
        setSheet(true);
      }}
    >
      See what your agent gets
    </button>
  );
  return (
    <div className="grid max-w-[640px] gap-3 pt-2" data-testid="page-none">
      <h2 className="m-0 flex items-center gap-2 text-[17px] font-semibold">
        <AgentBubble aria-hidden="true" className="size-5 flex-none text-agent" />
        An overview in words, written by your own agent
      </h2>
      <p className="m-0 text-[14px] leading-relaxed">Graphvein gives your agent the main facts and the documents that mention them. Your agent writes the page and names the code behind every statement. Graphvein checks that this code exists.</p>
      {page.instruction === null && page.no_instruction !== null && <p className="m-0 text-[13px] [overflow-wrap:anywhere]">{page.no_instruction}</p>}
      <div className="flex flex-wrap items-center gap-4">
        {page.instruction === null ? (
          see
        ) : (
          <CopyInstruction instruction={page.instruction} missing={null} label="Copy instruction" primary>
            {see}
          </CopyInstruction>
        )}
      </div>
      {page.characters !== null && (
        <p className="m-0 text-[12.5px] text-muted-foreground">Graphvein sends nothing itself. Your agent uses its own model and plan. It gets about {about(page.characters)} characters from Graphvein.</p>
      )}
      {page.left_aside !== null && <LeftAside text={page.left_aside} />}
      {sheet && (
        <PackageSheet
          fetcher={fetcher}
          onClose={() => {
            setSheet(false);
          }}
        />
      )}
    </div>
  );
}

/** PackageSheet asks for the text the agent would get, only once it is
 * opened. */
function PackageSheet({ fetcher, onClose }: { fetcher: OverviewPageFetcher; onClose: () => void }) {
  const { state, retry } = useApiRequest("package", (signal) => fetcher({ package: true }, { signal }));
  return (
    <TextSheet title="What your agent gets" text={state.kind === "ok" ? state.data.package : null} onClose={onClose}>
      {state.kind === "failed" ? <Failed what="The text" error={state.error} retry={retry} /> : <Skeleton className="min-h-0 flex-1" />}
    </TextSheet>
  );
}

/** Written is a page: the statements at the left, the references of the
 * chosen one beside them. The statements keep their width and place whether
 * the panel is open or not. */
function Written({ page, previous, onPrevious, source }: { page: OverviewPage; previous: boolean; onPrevious: (previous: boolean) => void; source?: SourceClient | undefined }) {
  const [open, setOpen] = useState<string | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const side = useWideWindow();
  const items = listStatements(page);
  // A statement that a newer page no longer has closes its references.
  const chosen = open === null ? undefined : items.flat().find((x) => x.key === open);
  const close = () => {
    setOpen(null);
    opener.current?.focus();
  };
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    // Not for a popover opened from here, which closes itself.
    if (event.key !== "Escape" || chosen === undefined || !(event.target instanceof Node) || !event.currentTarget.contains(event.target)) return;
    event.preventDefault();
    close();
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3" onKeyDown={onKeyDown} data-testid="page-written">
      <PageHeader page={page} previous={previous} onPrevious={onPrevious} />
      <div className="grid min-h-0 flex-1 grid-cols-[min(720px,calc(100%-400px))_minmax(0,1fr)] gap-5 max-[1100px]:grid-cols-[minmax(0,1fr)]">
        <div className="grid min-h-0 grid-cols-[minmax(0,1fr)] content-start gap-4 overflow-y-auto border-t-[2.5px] border-dotted border-agent/60 pt-3 pr-2 pb-3" data-testid="statements">
          <Statements
            page={page}
            items={items}
            open={chosen?.key ?? null}
            side={side}
            onToggle={(key, button) => {
              opener.current = button;
              setOpen(chosen?.key === key ? null : key);
            }}
            below={(statement) => <ReferencesBelow page={page} statement={statement} id={REFERENCES_ID} source={source} />}
          />
        </div>
        {side && chosen !== undefined && <SideReferences key={chosen.key} page={page} statement={chosen.statement} id={REFERENCES_ID} source={source} onClose={close} />}
      </div>
    </div>
  );
}
