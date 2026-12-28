// A decision record's text, drawn from the blocks of lib/recordText. The
// text belongs to other people: it becomes React text nodes only, no picture
// or address is loaded, a link inside the repository opens in the app, and an
// address outside it is shown as text.

import { createContext, useContext, useMemo, type ReactNode } from "react";

import { parseRecordText, plainInline, resolveLink, type Block, type Inline } from "@/lib/recordText";

/** Opener opens a file of the repository in the app, or is null for a file
 * the app cannot open. */
export type Opener = (path: string) => (() => void) | null;

const Links = createContext<{ path: string; open: Opener }>({ path: "", open: () => null });

const code = "rounded-[4px] bg-muted px-1 py-px font-mono text-[12px] [overflow-wrap:anywhere]";

function LinkView({ href, c }: { href: string; c: Inline[] }) {
  const { path, open } = useContext(Links);
  const to = resolveLink(path, href);
  const words = <Inlines c={c} />;
  if (to.kind === "here") return words;
  if (to.kind === "outside") {
    const shown = plainInline(c);
    return shown === to.address || shown === "" ? (
      <span className="[overflow-wrap:anywhere]">{to.address}</span>
    ) : (
      <>
        {words} <span className="text-[12px] text-muted-foreground [overflow-wrap:anywhere]">({to.address})</span>
      </>
    );
  }
  const go = open(to.path);
  if (go === null) return <span title={to.path}>{words}</span>;
  return (
    <button type="button" onClick={go} title={to.path} data-testid="record-link" className="inline cursor-pointer rounded-[3px] text-left text-brand-text underline decoration-brand-text/35 underline-offset-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring">
      {words}
    </button>
  );
}

function Inlines({ c }: { c: readonly Inline[] }): ReactNode {
  return c.map((x, i) => {
    switch (x.t) {
      case "text":
        return x.v;
      case "code":
        return (
          <code key={i} className={code}>
            {x.v}
          </code>
        );
      case "strong":
        return (
          <strong key={i} className="font-semibold">
            <Inlines c={x.c} />
          </strong>
        );
      case "em":
        return (
          <em key={i}>
            <Inlines c={x.c} />
          </em>
        );
      case "strike":
        return (
          <s key={i}>
            <Inlines c={x.c} />
          </s>
        );
      case "break":
        return <br key={i} />;
      case "link":
        return <LinkView key={i} href={x.href} c={x.c} />;
      case "image":
        return (
          <span key={i} className="text-muted-foreground [overflow-wrap:anywhere]" data-testid="record-image">
            [Picture{x.alt === "" ? "" : `: ${x.alt}`}] ({x.href})
          </span>
        );
    }
  });
}

function Blocks({ list }: { list: readonly Block[] }): ReactNode {
  return list.map((b, i) => {
    switch (b.t) {
      case "heading": {
        // The record's title above is the page's h2.
        const Tag = b.level <= 2 ? "h3" : b.level === 3 ? "h4" : "h5";
        return (
          <Tag key={i} className={b.level <= 2 ? "m-0 mt-2 text-[15px] font-semibold" : "m-0 mt-1 text-[13.5px] font-semibold"}>
            <Inlines c={b.c} />
          </Tag>
        );
      }
      case "paragraph":
        return (
          <p key={i} className="m-0 [overflow-wrap:anywhere]">
            <Inlines c={b.c} />
          </p>
        );
      case "code":
        return (
          <pre key={i} tabIndex={0} className="m-0 max-w-full overflow-x-auto rounded-md border bg-code-bg px-3 py-2 font-mono text-[12px] leading-[1.5]">
            {b.v}
          </pre>
        );
      case "quote":
        return (
          <blockquote key={i} className="m-0 grid gap-2 border-l-2 pl-3 text-muted-foreground">
            <Blocks list={b.blocks} />
          </blockquote>
        );
      case "rule":
        return <hr key={i} className="m-0 border-t" />;
      case "list": {
        const items = b.items.map((it, j) => (
          <li key={j} className={it.done === null ? "[&>*+*]:mt-1.5" : "list-none [&>*+*]:mt-1.5"}>
            {it.done !== null && <span className="float-left -ml-5" aria-label={it.done ? "Done" : "Not done"} role="img">{it.done ? "☑" : "☐"}</span>}
            <Blocks list={it.blocks} />
          </li>
        ));
        return b.ordered ? (
          <ol key={i} start={b.start} className="m-0 grid list-decimal gap-1 pl-6">
            {items}
          </ol>
        ) : (
          <ul key={i} className="m-0 grid list-disc gap-1 pl-5">
            {items}
          </ul>
        );
      }
      case "table":
        return (
          <div key={i} tabIndex={0} className="max-w-full overflow-x-auto rounded-md border">
            <table className="w-full border-collapse text-[12.5px]">
              <thead className="bg-muted">
                <tr>
                  {b.head.map((c, j) => (
                    <th key={j} className="px-2.5 py-1.5 text-left align-top font-semibold">
                      <Inlines c={c} />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((r, j) => (
                  <tr key={j} className="border-t">
                    {r.map((c, k) => (
                      <td key={k} className="px-2.5 py-1.5 align-top">
                        <Inlines c={c} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
    }
  });
}

/** FRONT_MATTER is the block of fields at the start of a file. */
const FRONT_MATTER = /^\s*---[ \t]*\n([\s\S]*?)\n---[ \t]*(?:\n|$)/;

/** RecordText draws the text of the record at path. AsciiDoc is shown as it
 * is written. */
export function RecordText({ path, text, open }: { path: string; text: string; open: Opener }) {
  const markdown = !/\.(adoc|asciidoc)$/i.test(path);
  const { fields, blocks } = useMemo(() => {
    const m = markdown ? FRONT_MATTER.exec(text) : null;
    return { fields: m?.[1] ?? null, blocks: markdown ? parseRecordText(m === null ? text : text.slice(m[0].length)) : [] };
  }, [text, markdown]);
  const links = useMemo(() => ({ path, open }), [path, open]);
  if (!markdown) return <pre className="m-0 max-w-[720px] font-mono text-[12.5px] leading-[1.6] whitespace-pre-wrap [overflow-wrap:anywhere]" data-testid="record-text">{text}</pre>;
  return (
    <Links.Provider value={links}>
      <div className="grid max-w-[720px] min-w-0 grid-cols-[minmax(0,1fr)] gap-2.5 text-[13.5px] leading-[1.6]" data-testid="record-text">
        {fields !== null && <pre className="m-0 overflow-x-auto rounded-md border bg-code-bg px-3 py-2 font-mono text-[12px] leading-[1.5]">{fields}</pre>}
        <Blocks list={blocks} />
      </div>
    </Links.Provider>
  );
}
