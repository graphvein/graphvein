// How a view lets one look at a place it names: the code icon, which shows the
// lines, and the logo of the chosen editor. One pair with one tooltip and one
// name for every view; the code opens over the page or in the view's own panel.

import { useRef, useState } from "react";

import type { IdeLink, IdeStatus } from "@/api/endpoints";
import type { SourceClient } from "@/api/source";
import { CodeButton } from "@/components/CodeButton";
import { CodePeek } from "@/components/CodePeek";
import { PeekPopover } from "@/components/PeekPopover";
import { cn } from "@/lib/utils";
import { IdeButton } from "@/sections/api/parts";

/** CodePlace is a place in the code as the server names it. */
export interface CodePlace {
  file: string;
  line: number | null;
  /** What the source endpoint is asked with; empty or absent for a file the
   * index does not hold. */
  source?: string;
  /** source is the thing itself (a function): its own lines are shown. */
  ownLines?: boolean;
  ide?: IdeLink | null;
}

export const NOT_INDEXED = "This file is not in the index: open it in your editor";

export function placeName(p: { file: string; line: number | null }): string {
  return p.line === null ? p.file : `${p.file}:${String(p.line)}`;
}

/** Peek is the place whose code is shown, and how to show another. */
export interface Peek {
  place: CodePlace | null;
  panelId: string;
  show: (p: CodePlace | null) => void;
  close: () => void;
}

/** usePeek holds the shown place; closing it gives the focus back to the
 * button that opened it. */
export function usePeek(panelId: string): Peek {
  const [place, setPlace] = useState<CodePlace | null>(null);
  const opener = useRef<Element | null>(null);
  return {
    place,
    panelId,
    show: (p) => {
      opener.current = document.activeElement;
      setPlace(p);
    },
    close: () => {
      setPlace(null);
      if (opener.current instanceof HTMLElement && opener.current.isConnected) opener.current.focus();
    },
  };
}

/** ROW_ACTIONS is the class of the pair in a row of a list (class
 * group/mrow): it appears with the pointer, the focus or the open code, in room
 * that is always kept. A chosen row adds opacity-100. */
export const ROW_ACTIONS = "opacity-0 group-hover/mrow:opacity-100 focus-within:opacity-100 has-[[aria-expanded=true]]:opacity-100 has-[[aria-pressed=true]]:opacity-100";

/** PlacePair is the code icon and the editor's logo of one place. The code
 * opens over the page, or with peek in the panel the view has for it; with
 * peek null only the logo stands here, because the code itself is shown. of
 * names what stands at the place; without it the place names itself. */
export function PlacePair({ place, ide, peek, of, inRow = false }: { place: CodePlace; ide: IdeStatus; peek?: Peek | null | undefined; of?: string | undefined; /** The pair stands in a row of a list (class group/mrow). */ inRow?: boolean }) {
  const name = placeName(place);
  const source = place.source ?? "";
  const pressed = peek?.place != null && placeName(peek.place) === name;
  return (
    <span className={cn("inline-flex flex-none items-center gap-0.5", inRow && ROW_ACTIONS)} data-testid="place-pair">
      {peek === undefined && source !== "" && <PeekPopover id={source} line={place.ownLines === true ? undefined : place.line} of={of ?? name} />}
      {peek === undefined && source === "" && <CodeButton of={of ?? name} open={false} unavailable={NOT_INDEXED} />}
      {peek != null && (
        <CodeButton
          of={of ?? name}
          open={pressed}
          aria-pressed={pressed}
          aria-controls={pressed ? peek.panelId : undefined}
          unavailable={source === "" ? NOT_INDEXED : undefined}
          onClick={() => {
            if (pressed) peek.close();
            else peek.show(place);
          }}
          data-testid="peek-button"
          data-peek-opener={name}
        />
      )}
      <IdeButton ide={place.ide ?? null} status={ide} place={name} />
    </span>
  );
}

/** PlaceCode shows the lines around a place. */
export function PlaceCode({ place, client, repository, ...rest }: { place: CodePlace; client?: SourceClient | undefined; repository?: string | undefined; bare?: boolean; startContext?: number; panelId?: string; onClose?: () => void; className?: string }) {
  return <CodePeek key={placeName(place)} id={place.source ?? ""} line={place.line} repository={repository} client={client} title={place.file.split("/").at(-1) ?? place.file} {...rest} />;
}
