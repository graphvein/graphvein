// "What Graphvein couldn't read" (ADR 0145): the causes on the left, the
// chosen one on the right, each scrolling on its own. The server groups what
// is missing by cause and writes the words (rows CR-53 to CR-60 of the claim
// contract couldnt-read). Three layers: the row says what is missing and what
// that means, the first view the few items that matter most with the
// questions that help, the switch the whole list with the stored codes.
// Project mode shows every member's causes, or one member's.

import { useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import type { IdeStatus } from "@/api/endpoints";
import { fetchQuestions, httpHelpersClient, httpQuestionsClient, type HelpersClient, type Question, type QuestionRef, type QuestionsAnswer, type QuestionsClient, type QuestionsFetcher } from "@/api/questions";
import type { SchemaSummary } from "@/api/schema";
import { fetchServicesOf, NO_SERVICES, type Services } from "@/api/services";
import type { SourceClient } from "@/api/source";
import { fetchUnread, type CauseGroup, type CauseItem, type UnreadFetcher } from "@/api/unread";
import { CodeText } from "@/components/CodeText";
import { VerticalSplit } from "@/components/VerticalSplit";
import { ParseFailedNotice, ProjectParseFailedNotice } from "@/components/ParseFailedNotice";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";
import type { StatusView } from "@/hooks/useStatus";
import { copyText } from "@/lib/clipboard";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { replaceHash, useHash } from "@/router";
import { apiHash, parseApiParams } from "@/sections/api/params";
import { Method } from "@/sections/api/parts";
import { explorerPrefixHash } from "@/sections/explorer/params";
import { chosenRow, CLIENT_CALLS, helpText, keptItems, leadText, LEFT_OUT, memberRows, pageText, parseUnreadParams, questionOf, rowText, schemaCause, underText, unreadHash, type MemberRows, type Row } from "@/sections/unread/model";
import { PlaceCode, PlacePair, usePeek, type Peek } from "@/components/PlacePair";
import { AddHelper, declaredColumns, Environments, QuestionRow, StepBox, type Mode } from "@/sections/unread/Questions";
import { useProject } from "@/shell/project";
import { fileServiceOptions, isUnknownService, ServiceGone, serviceLabel, ServiceSelect, useServiceChoice, useServicesVersion } from "@/shell/service";

const BUTTON = "h-[30px] flex-none rounded-md border bg-card px-3 text-[13px] font-medium whitespace-nowrap outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50";

const PEEK_ID = "unread-code";

/** FILTER_AT: a whole list longer than this gets a search field. */
const FILTER_AT = 20;

/** CauseButton is one row on the left: what is missing, and what it means. */
function CauseButton({ row, current, onChoose }: { row: Row; current: boolean; onChoose: () => void }) {
  const also = row.cause?.also === true;
  const help = helpText(row);
  return (
    <button
      type="button"
      aria-current={current ? "true" : undefined}
      onClick={onChoose}
      className={cn(
        "block w-full border-l-[3px] border-l-transparent pr-3.5 pl-3.5 text-left text-[13px] leading-[19px] outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset max-[1100px]:pr-2 max-[1100px]:pl-2.5",
        also ? "py-[5px]" : "border-b py-[11px]",
        current && "border-l-brand bg-brand-soft hover:bg-brand-soft",
      )}
      data-testid="unread-cause"
      data-cause={row.id}
    >
      <span className={cn("block", also ? current ? "text-brand-text" : "text-muted-foreground" : cn("text-[14px] leading-5 font-semibold max-[1100px]:text-[13px]", current && "text-brand-text"))}>{row.title}</span>
      {!also && (
        <span className="block text-muted-foreground">
          {row.meaning}
          {help !== "" && <span className="font-medium text-brand-text"> {help}</span>}
        </span>
      )}
    </button>
  );
}

/** CauseList is the left area. The arrow keys move between the rows. */
function CauseList({ members, chosen, onChoose }: { members: readonly MemberRows[]; chosen: Row | null; onChoose: (r: Row) => void }) {
  const ref = useRef<HTMLElement>(null);
  const several = members.length > 1;
  const button = (r: Row) => (
    <CauseButton
      key={r.key}
      row={r}
      current={r.key === chosen?.key}
      onChoose={() => {
        onChoose(r);
      }}
    />
  );
  const move = (e: KeyboardEvent) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (step === undefined) return;
    const rows = [...(ref.current?.querySelectorAll<HTMLButtonElement>("button[data-cause]") ?? [])];
    const next = rows[rows.findIndex((b) => b === document.activeElement) + step];
    e.preventDefault();
    next?.focus();
    next?.click();
  };
  const also = (m: MemberRows) =>
    m.also.length > 0 && (
      <div className="flex-none border-t py-1.5" data-testid="unread-also">
        <h3 className="m-0 px-[17px] pb-0.5 text-[12px] leading-[18px] font-medium text-muted-foreground max-[1100px]:px-[13px]">Also not read</h3>
        {m.also.map(button)}
      </div>
    );
  const only = members[0];
  return (
    <nav ref={ref} aria-label="What could not be read" onKeyDown={move} className="flex min-h-0 flex-col overflow-hidden rounded-[calc(var(--radius)+2px)] border bg-card" data-testid="unread-causes">
      <div className="min-h-0 flex-1 overflow-y-auto">
        {members.map((m) => (
          <div key={m.page.repository} data-testid="unread-member-part" data-repository={m.page.repository}>
            {several && <h2 className="m-0 border-b bg-muted px-[17px] py-1.5 text-[13px] font-semibold max-[1100px]:px-[13px]">{m.page.repository}</h2>}
            {m.rows.map(button)}
            {m.rows.length === 0 && <p className="m-0 px-[17px] py-3 text-[13px] text-muted-foreground">{m.page.lead}</p>}
            {several && also(m)}
          </div>
        ))}
      </div>
      {!several && only !== undefined && also(only)}
    </nav>
  );
}

/** Mark is the stored code of an item or a list. */
function Mark({ code }: { code: string }) {
  if (code === "") return null;
  return <code className="flex-none rounded-[4px] border px-1.5 font-mono text-[11.5px] leading-4 text-muted-foreground">{code}</code>;
}

/** oneLine says whether one line is enough for a row: nothing but its place
 * stands beside its name. The rows of a list are all of one height. */
function oneLine(i: CauseItem): boolean {
  return (i.code === "" || i.text === "") && i.detail === "" && i.more === 0;
}

/** ItemRow is one line of a list, two when more is known than its place. */
function ItemRow({ item: i, flat, ide, tests, marks, wrap, repository, peek, action, children }: { peek: Peek; item: CauseItem; flat: boolean; ide: IdeStatus; tests: boolean; marks: boolean; wrap: boolean; repository: string; action?: ReactNode; children?: ReactNode }) {
  const project = useProject();
  const name = i.code === "" ? i.text : i.code;
  const under = underText(i);
  const title = i.full === "" ? name : i.full;
  // The end of a long path names the file or folder: it is cut on the left.
  const path = i.code.includes("/") && i.method === "" && i.route === "" && (i.file === "" || i.file === i.code);
  const text = (
    <span dir={path ? "rtl" : undefined} className={cn("min-w-0 truncate", i.code !== "" && "font-mono text-[12.5px]")}>
      {path ? <bdi dir="ltr">{name}</bdi> : name}
    </span>
  );
  const linked =
    i.route === "" ? (
      <span className="flex min-w-0 items-baseline" title={title}>{text}</span>
    ) : (
      <a href={apiHash({ ...parseApiParams(""), sel: i.route, tests })} title={title} className="flex min-w-0 rounded-[3px] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
        {text}
      </a>
    );
  return (
    <li className={cn("border-t text-[13px] leading-[19px] [content-visibility:auto]", flat ? "[contain-intrinsic-size:auto_31px]" : "[contain-intrinsic-size:auto_49px]")} data-testid="unread-item">
      <div className={cn("flex min-w-0 items-center gap-2.5", flat ? "h-[30px]" : "min-h-12 py-[5px]")}>
        {i.method !== "" && <Method method={i.method} className="w-[50px] flex-none" />}
        <div className="min-w-0 flex-1">
          {linked}
          {!flat && under !== "" && (
            <span className={cn("block text-muted-foreground", wrap ? "[overflow-wrap:anywhere]" : "truncate")} title={under}>
              {under}
            </span>
          )}
          {marks && i.include !== "" && action === undefined && (
            <span className="block truncate text-muted-foreground">
              Line for .graphveinignore: <code className="font-mono text-[12.5px]">{i.include}</code>
            </span>
          )}
        </div>
        {i.test && <span className="flex-none rounded-[4px] border px-1 text-[11px] text-muted-foreground">test</span>}
        {i.mount !== "" && (
          <a
            href={explorerPrefixHash(i.mount)}
            onClick={() => {
              // The Explorer shows one member's document.
              if (project !== null && project.repository !== repository && project.project.members.some((m) => m.repository === repository)) project.select(repository);
            }}
            className="flex-none text-[12.5px] font-medium text-brand-text outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
            data-testid="enter-missing-part-link"
          >
            Enter the missing part
          </a>
        )}
        {i.right !== "" && <span className="flex-none text-muted-foreground tabular-nums">{i.right}</span>}
        {flat && under !== "" && (
          <span className="max-w-[50%] flex-none truncate text-muted-foreground" title={under}>
            {under}
          </span>
        )}
        {marks && <Mark code={i.mark} />}
        {i.file !== "" && <PlacePair place={i} ide={ide} peek={peek} />}
        {action}
      </div>
      {children}
    </li>
  );
}

function GroupHead({ title, note, code = "", count, children }: { title: string; note: string; code?: string; count?: ReactNode; children?: ReactNode }) {
  if (title === "" && note === "" && code === "" && children === undefined) return null;
  return (
    <div className="mb-1.5 flex items-start gap-2.5">
      <div className="min-w-0 flex-1">
        {title !== "" && <h3 className="m-0 text-[13.5px] leading-5 font-semibold">{title}{count}</h3>}
        {note !== "" && <p className="m-0 mt-px text-muted-foreground">{note}</p>}
      </div>
      <Mark code={code} />
      {children}
    </div>
  );
}

interface DetailProps {
  source?: SourceClient | undefined;
  row: Row;
  ide: IdeStatus;
  tests: boolean;
  questions: QuestionsAnswer | null;
  client: QuestionsClient;
  helpers: HelpersClient;
  /** An answer was written; its row stays as it is until onAnswered. */
  onWritten: () => void;
  onAnswered: () => void;
  all: boolean;
  onAll: (all: boolean) => void;
}

/** Detail is the right area: one cause, first what matters most, then all. */
function Detail({ source, row, ide, tests, questions, client, helpers, onWritten, onAnswered, all: wantsAll, onAll }: DetailProps) {
  const [active, setActive] = useState<{ ref: QuestionRef; mode: Mode } | null>(null);
  const [written, setWritten] = useState(false);
  const [adding, setAdding] = useState(false);
  const [filter, setFilter] = useState("");
  const [copied, setCopied] = useState("");
  const { cause } = row;
  const project = useProject();
  const peek = usePeek(PEEK_ID);
  const look = { ide, peek, source };
  const whole = cause?.all ?? null;
  const all = wantsAll && whole !== null;
  // A short list has one view: it shows the stored codes and whole reasons.
  const single = cause !== null && whole === null;

  // An answer just written keeps its row, with what to do next, until its box
  // is closed; then the lists are read again.
  const open = (next: { ref: QuestionRef; mode: Mode } | null) => {
    setActive(next);
    if (written) {
      setWritten(false);
      onAnswered();
    }
  };
  const isActive = (ref: QuestionRef): Mode | null => (active !== null && active.ref.kind === ref.kind && active.ref.key === ref.key ? active.mode : null);
  const box = {
    onDone: () => {
      setWritten(true);
      onWritten();
    },
    onClose: () => {
      open(null);
    },
  };
  // A list without a heading starts without a line above it.
  const questionRows = (list: Question[], bare: boolean) => (
    <ol className={cn("m-0 list-none p-0", bare && "[&>li:first-child]:border-t-0 [&>li:first-child]:pt-0")}>
      {list.map((q) => (
        <QuestionRow
          key={`${q.kind} ${q.key}`}
          q={q}
          columns={declaredColumns(list)}
          active={isActive(q)}
          client={client}
          look={look}
          onAnswer={(mode) => {
            open(isActive(q) === mode ? null : { ref: { kind: q.kind, key: q.key }, mode });
          }}
          {...box}
        />
      ))}
    </ol>
  );
  const found = (refs: QuestionRef[]) => refs.map((r) => questionOf(questions, r)).filter((q) => q !== null);

  const asked = row.questions;
  const answered = found(asked?.answered ?? []);
  // A place a question asks about stands in the question. An answer places
  // the routes for the other places in front of them too (row HR-55).
  const inQuestion = new Set([...(asked?.groups ?? []).flatMap((g) => g.questions), ...(asked?.answered ?? [])].map((q) => q.key));
  const includeOf = (i: CauseItem): Question | null => (i.include === "" ? null : questionOf(questions, { kind: "include_folder", key: `${i.code}/` }));
  const groups = (cause === null ? [] : all ? whole.groups : cause.first.groups).map((g): CauseGroup => (all ? { ...g, items: keptItems(g, filter) } : { ...g, items: g.items.filter((i) => i.mount === "" || (!inQuestion.has(i.mount) && !answered.some((q) => q.kind === "route_prefix"))) }));
  const total = whole?.groups.reduce((n, g) => n + g.items.length, 0) ?? 0;
  const canAdd = row.id === CLIENT_CALLS && questions?.helpers === true;

  const list = (g: CauseGroup, i: number, head?: ReactNode) => {
    const flat = g.items.every((it) => oneLine(it) && (all || single || underText(it) === ""));
    return (
    <section key={`${g.title}${String(i)}`} data-testid="unread-group">
      <GroupHead title={g.title} note={g.note} code={g.code} count={filter !== "" && all ? <span className="font-normal text-muted-foreground"> · {formatCount(g.items.length)} shown</span> : undefined}>
        {head}
      </GroupHead>
      <ul className={cn("m-0 list-none p-0", g.title === "" && g.note === "" && g.code === "" && "[&>li:first-child]:border-t-0")}>
        {g.items.map((it, j) => {
          const q = includeOf(it);
          const mode = q === null ? null : isActive(q);
          return (
            <ItemRow
              key={`${it.file}${String(it.line)}${it.code}${String(j)}`}
              item={it}
              flat={flat}
              ide={ide}
              tests={tests}
              marks={all || single}
              wrap={single}
              repository={row.repository}
              peek={peek}
              action={
                q === null || q.declared !== null ? undefined : (
                  <button type="button" aria-expanded={mode !== null} title={`Adds the line ${it.include} to .graphveinignore, after a preview`} className="h-7 min-w-[70px] flex-none rounded-md border bg-background px-2.5 text-[13px] font-medium outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring" onClick={() => { open(mode === null ? { ref: { kind: q.kind, key: q.key }, mode: "include" } : null); }} data-testid="read-folder">
                    {mode === null ? "Read it" : "Close"}
                  </button>
                )
              }
            >
              {q !== null && mode === "include" && (
                <div className="pb-2">
                  <StepBox q={q} mode="include" client={client} look={look} {...box} />
                </div>
              )}
            </ItemRow>
          );
        })}
      </ul>
      {g.truncated && <p className="m-0 border-t pt-1.5 text-muted-foreground">The first {formatCount(g.items.length)} of {formatCount(g.total)} are listed.</p>}
    </section>
    );
  };

  const addButton = canAdd && !adding && (
    <button
      type="button"
      onClick={() => {
        setAdding(true);
      }}
      className={BUTTON}
      data-testid="help-add"
    >
      Add a helper
    </button>
  );
  const shownGroups = groups.filter((g) => g.items.length > 0 || (g.total === 0 && g.note !== "" && filter === ""));
  const openGroups = row.id === LEFT_OUT && cause !== null ? [] : (asked?.groups ?? []).map((g) => ({ ...g, list: found(g.questions) })).filter((g) => g.list.length > 0);
  const questionParts = openGroups.map((g, i) => (
    <section key={`q${String(i)}`} data-testid="unread-questions">
      <GroupHead title={g.title} note={g.note}>{cause === null && i === 0 ? addButton : undefined}</GroupHead>
      {questionRows(g.list, g.title === "" && g.note === "")}
    </section>
  ));
  const itemParts = shownGroups.map((g, i) => list(g, i, i === 0 && !all ? addButton || undefined : undefined));

  const copyList = (
    <span className="flex flex-none items-center gap-2.5">
      <span role="status" className={cn("text-muted-foreground", copied === "" && "sr-only")}>{copied}</span>
      <button
        type="button"
        className={BUTTON}
        onClick={() => {
          void copyText(rowText(row, questions).join("\n")).then((ok) => {
            setCopied(ok ? "Copied" : "Could not copy: select the text on the page");
          });
        }}
        data-testid="unread-copy-list"
      >
        Copy this list
      </button>
    </span>
  );

  return (
    <section aria-label={row.title} className="flex min-h-0 min-w-0 flex-col overflow-hidden rounded-[calc(var(--radius)+2px)] border bg-card text-[13px] leading-[19px]" data-testid="unread-detail" data-cause={row.id}>
      <header className="flex-none border-b px-[18px] pt-[13px] pb-3">
        <div className="flex items-start gap-2.5">
          <div className="min-w-0 flex-1">
            <h2 className="m-0 text-[16px] leading-[22px] font-semibold">{row.title}</h2>
            <p className="m-0 mt-0.5 text-muted-foreground">
              <CodeText text={row.about} />
            </p>
          </div>
          {single && cause.first.groups.some((g) => g.total > 0) && copyList}
        </div>
        {whole !== null && cause !== null && (
          <div className="mt-2.5 flex flex-wrap items-center gap-2.5">
            <div role="group" aria-label="How much to show" className="inline-flex rounded-[7px] border bg-muted p-px">
              {[
                { on: !all, label: cause.first.label, all: false },
                { on: all, label: whole.label, all: true },
              ].map((s) => (
                <button
                  key={s.label}
                  type="button"
                  aria-pressed={s.on}
                  onClick={() => {
                    setFilter("");
                    open(null);
                    peek.show(null);
                    onAll(s.all);
                  }}
                  className={cn("h-[26px] rounded-[5px] px-3 font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring", s.on ? "bg-brand text-brand-foreground" : "text-muted-foreground hover:text-foreground")}
                  data-testid={s.all ? "unread-show-all" : "unread-show-first"}
                >
                  {s.label}
                </button>
              ))}
            </div>
            <span className="flex-1" />
            {all && total > FILTER_AT && (
              <input
                type="search"
                value={filter}
                onChange={(e) => {
                  setFilter(e.target.value);
                }}
                placeholder="Filter this list"
                aria-label="Filter this list"
                className="h-[30px] w-[180px] rounded-md border bg-background px-2.5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
                data-testid="unread-filter"
              />
            )}
            {all && copyList}
          </div>
        )}
      </header>
      <VerticalSplit
        storageKey="graphvein.unread.peekHeight"
        label="Resize the code"
        defaultFraction={0.45}
        top={
          <div className="grid min-h-0 flex-1 auto-rows-max grid-cols-[minmax(0,1fr)] content-start gap-[18px] overflow-y-auto px-[18px] pt-3 pb-4" data-testid="unread-detail-list">
            {asked !== null && questions?.settings?.state === "changed" && (
              <p className="m-0 font-medium" data-testid="unread-settings-changed">
                graphvein.yaml changed since this index ({questions.settings.changed_keys.join(", ")}). Index again to apply your answers.
              </p>
            )}
            {adding && canAdd && (
              <AddHelper
                asked={new Set(questions.questions.items.map((q) => q.key))}
                helpers={helpers}
                client={client}
                source={source}
                onDone={onAnswered}
                onClose={() => {
                  setAdding(false);
                }}
              />
            )}
            {/* An answer that places routes says more than the list of places. */}
            {row.id === CLIENT_CALLS || all ? itemParts : null}
            {!all && questionParts}
            {row.id === CLIENT_CALLS || all ? null : itemParts}
            {!all && answered.length > 0 && (
              <section data-testid="unread-answered">
                {cause !== null || openGroups.length > 0 ? <GroupHead title={`${formatCount(answered.length)} ${answered.length === 1 ? "answer" : "answers"}, declared by you`} note="" /> : null}
                {questionRows(answered, cause === null && openGroups.length === 0)}
              </section>
            )}
            {!all && row.id === CLIENT_CALLS && questions !== null && <Environments a={questions} />}
            {all && filter !== "" && shownGroups.length === 0 && <p className="m-0 text-muted-foreground">Nothing in this list matches the filter.</p>}
          </div>
        }
        bottom={peek.place === null ? null : <PlaceCode place={peek.place} client={source} repository={project === null ? undefined : row.repository} panelId={PEEK_ID} onClose={peek.close} className="flex-1" />}
      />
    </section>
  );
}

const PANES = "grid min-h-[300px] flex-1 grid-cols-[400px_minmax(0,1fr)] grid-rows-[minmax(0,1fr)] gap-3.5 max-[1100px]:grid-cols-[330px_minmax(0,1fr)] max-[1100px]:gap-2.5";

/** UnreadSection is the page. fetcher, questions, client and helpers are
 * replaced in tests. */
export function UnreadSection({
  status,
  fetcher = fetchUnread,
  schema = null,
  services: servicesFetcher,
  questionsFetcher = fetchQuestions,
  client = httpQuestionsClient,
  helpers = httpHelpersClient,
  source,
}: {
  status: StatusView;
  fetcher?: UnreadFetcher;
  schema?: SchemaSummary | null;
  services?: (repository: string | null, options: { signal?: AbortSignal }) => Promise<Services>;
  questionsFetcher?: QuestionsFetcher;
  client?: QuestionsClient;
  helpers?: HelpersClient;
  source?: SourceClient;
}) {
  const hash = useHash();
  const params = parseUnreadParams(hash);
  const project = useProject();
  const editor = useEditor();
  const [copied, setCopied] = useState("");
  const [answers, setAnswers] = useState(0);
  // An answer was written and the lists are not read again yet.
  const written = useRef(false);
  const readAgain = () => {
    written.current = false;
    setAnswers((n) => n + 1);
  };
  const member = project === null ? undefined : params.member !== null && project.project.members.some((m) => m.repository === params.member) ? params.member : "all";
  const scope = params.tests ? "all" : "production";
  const requestEditor = editor.requestEditor;
  const ok = status.kind === "ok" ? status.status : null;
  const run = ok?.index.last_run?.finished_at ?? "";
  // The services of the shown repository or member (ADR 0116); the project
  // scope shows every member and is not filtered. A test's fetcher without
  // services reads as not split.
  const version = useServicesVersion();
  const load0 = servicesFetcher ?? (fetcher === fetchUnread ? fetchServicesOf : undefined);
  const of = member === "all" ? undefined : (member ?? null);
  const listed = useApiRequest(load0 === undefined || of === undefined || ok === null ? null : JSON.stringify(["unread-services", of, run, version]), (signal) => load0?.(of ?? null, { signal }) ?? Promise.resolve(NO_SERVICES));
  const services = listed.state.kind === "ok" ? listed.state.data : NO_SERVICES;
  const [service, setService] = useServiceChoice(services.several, of ?? null);
  const subject = JSON.stringify(["unread", scope, member ?? null, service]);
  const request = useApiRequest(
    JSON.stringify([subject, requestEditor ?? null, run, version, answers]),
    (signal) => fetcher({ scope, ...(member !== undefined ? { member } : {}), ...(service !== null ? { service } : {}), ...withEditor(requestEditor) }, { signal }),
    requestEditor === undefined || listed.state.kind === "loading",
  );
  // What the page shows stays while it is read again, so nothing moves.
  const load = useKept(request.state, subject);
  const gone = service !== null && load.kind === "failed" && isUnknownService(load.error);
  // Questions are asked about one repository; a failed request leaves the
  // causes without them.
  const askedState = useKept(useApiRequest(project !== null || ok === null ? null : JSON.stringify(["unread-questions", run, answers, requestEditor ?? null]), (signal) => questionsFetcher({ signal, ...withEditor(requestEditor) }), requestEditor === undefined).state, "questions");
  const questions = askedState.kind === "ok" && askedState.data.available ? askedState.data : null;

  // The rows wait for the questions too: an answer no longer used stands
  // first, and a row that came later would move the others.
  const waiting = load.kind === "loading" || load.kind === "idle" || (load.kind === "ok" && askedState.kind === "loading");
  const answer = load.kind === "ok" && !waiting ? load.data : null;
  const members = useMemo(() => {
    if (answer === null) return null;
    const refused = service === null ? schemaCause(schema) : null;
    if (answer.kind === "page") return [memberRows(answer.page, questions, refused)];
    return answer.members.map((m) => memberRows(m, null, m.repository === schema?.repository ? refused : null));
  }, [answer, questions, schema, service]);
  const chosen = members === null ? null : chosenRow(members, params);
  const chosenPage = members?.find((m) => m.page.repository === chosen?.repository)?.page;
  const notIndexed = members?.length === 1 && members[0]?.page.index === null;
  const go = (p: Parameters<typeof unreadHash>[0]) => {
    replaceHash(unreadHash(p, hash));
  };

  const copy = () => {
    if (members === null) return;
    const text = pageText(members, questions);
    if (service !== null) text.splice(2, 0, `Service: ${serviceLabel(service, [...services.services, ...services.withoutRoutes])}`);
    void copyText(text.join("\n")).then((done) => {
      setCopied(done ? "Copied" : "Could not copy: select the text on the page");
    });
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3" data-testid="unread-page">
      <div className="flex flex-none items-start gap-2.5">
        <div className="min-w-0 flex-1">
          <h1 className="m-0 text-[22px] leading-7 font-semibold tracking-[-0.01em]">What Graphvein couldn&apos;t read</h1>
          <p className="m-0 mt-0.5 min-h-[19px] text-[13px] leading-[19px] text-muted-foreground" data-testid="unread-lead">
            {members !== null ? leadText(members) : ""}
            {members !== null && chosenPage?.config === "error" && " Graphvein can't load graphvein.yaml, so it can't tell which files are tests: every file is listed."}
          </p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2.5">
          <span role="status" className="text-[12.5px] text-muted-foreground">
            {copied}
          </span>
          {project !== null && (
            <label className="inline-flex items-center gap-1.5 text-[13px]">
              <span className="text-muted-foreground">Show</span>
              <select
                value={member}
                onChange={(e) => {
                  go({ member: e.target.value === "all" ? null : e.target.value, cause: null, in: null, all: false });
                }}
                className="h-[30px] rounded-md border bg-card px-2 text-[13px]"
                data-testid="unread-member"
              >
                <option value="all">Project scope (all members)</option>
                {project.project.members.map((m) => (
                  <option key={m.repository} value={m.repository}>
                    {m.repository}
                  </option>
                ))}
              </select>
            </label>
          )}
          {services.several && <ServiceSelect options={fileServiceOptions(services)} service={service} onService={setService} title="Show what was not read in one service's folder" />}
          <label className="inline-flex h-[30px] items-center gap-1.5 rounded-md border bg-card px-3 text-[13px] font-medium whitespace-nowrap">
            <input
              type="checkbox"
              checked={params.tests}
              onChange={(e) => {
                go({ tests: e.target.checked });
              }}
            />
            Include tests
          </label>
          <button type="button" onClick={copy} disabled={members === null || notIndexed} className={BUTTON} data-testid="unread-copy">
            Copy as text
          </button>
        </div>
      </div>
      {project === null && ok !== null && <ParseFailedNotice count={ok.index.parse_failed ?? 0} onPage className="rounded-md border bg-dynamic-soft px-3 py-2" />}
      {project !== null && (
        <ProjectParseFailedNotice
          members={project.project.members.filter((m) => member === "all" || m.repository === member).map((m) => ({ repository: m.repository, count: m.parse_failed }))}
          className="rounded-md border bg-dynamic-soft px-3 py-2"
        />
      )}
      {gone && (
        <ServiceGone
          service={service}
          onAll={() => {
            setService(null);
          }}
        />
      )}
      {load.kind === "failed" && !gone && <p className="m-0 text-[13px] text-destructive">The page could not be loaded: {load.error.message}</p>}
      {waiting && (
        <div className={PANES} aria-busy="true" data-testid="unread-loading">
          <div className="animate-pulse rounded-[calc(var(--radius)+2px)] border bg-muted/40" />
          <div className="animate-pulse rounded-[calc(var(--radius)+2px)] border bg-muted/40" />
        </div>
      )}
      {members !== null && !notIndexed && chosen !== null && chosenPage !== undefined && (
        <div className={PANES}>
          <CauseList
            members={members}
            chosen={chosen}
            onChoose={(r) => {
              if (written.current) readAgain();
              go({ cause: r.id, in: members.length > 1 ? r.repository : null, all: false });
            }}
          />
          <Detail
            key={chosen.key}
            row={chosen}
            ide={chosenPage.ide}
            tests={params.tests}
            questions={questions}
            client={client}
            helpers={helpers}
            source={source}
            onWritten={() => {
              written.current = true;
            }}
            onAnswered={readAgain}
            all={params.all}
            onAll={(all) => {
              go({ cause: chosen.id, in: members.length > 1 ? chosen.repository : null, all });
            }}
          />
        </div>
      )}
    </div>
  );
}
