// Why a list may be incomplete (row SM-32): one line under the list,
// closed; opened, one sentence per cause of the server with its places.

import { useId, type ReactNode } from "react";

import type { ShapeGap } from "@/api/routeShape";
import { useFold } from "@/components/fold";
import { PlaceNames, TEXT_BUTTON, usePlaces } from "@/components/Places";
import { PLACE, type Place } from "@/lib/assumptions";
import { codeName, counted, namesText } from "@/lib/words";

/** Few names stand in the sentence; more are counted. */
const FEW_NAMES = 3;
/** Few places without a name stand in the sentence. */
const FEW_PLACES = 6;

/** gapText is a cause's sentence as the list shows it: the server's own,
 * with long pieces of code shortened to their name and many names counted.
 * The names themselves are then behind the places. */
export function gapText(g: ShapeGap): string {
  const joined = namesText(g.names);
  if (joined === "" || !g.text.includes(joined)) return g.text;
  if (g.names.length <= FEW_NAMES) return g.text.replace(joined, () => namesText([...new Set(g.names.map(codeName))]));
  if (g.places.length > 0 && g.text.endsWith(`: ${joined}`)) return g.text.slice(0, -joined.length - 2);
  return g.text.replace(joined, () => counted(g.names.length, g.cause === "package_build" ? { one: "package", many: "packages" } : { one: "middleware function", many: "middleware functions" }));
}

function Reason({ gap }: { gap: ShapeGap }) {
  const named = gap.names.length > 0;
  const list: Place[] = gap.places.map((p) => ({ file: p.file, line: p.line, name: named ? p.function : "" }));
  const inText = !named && list.length <= FEW_PLACES;
  const text = gapText(gap);
  const places = usePlaces(list, counted(list.length, PLACE));
  return (
    <li className="[overflow-wrap:anywhere]" title={text === gap.text ? undefined : gap.text} data-cause={gap.cause}>
      {text}
      {list.length === 0 ? (
        "."
      ) : inText ? (
        <>
          : <PlaceNames places={list} />.
        </>
      ) : (
        <>. {places.button}</>
      )}
      {!inText && places.list}
    </li>
  );
}

/** Incomplete is the line and its reasons. lead says what is not sure;
 * without a reason it stands alone. */
export function Incomplete({ id, gaps, reason, lead = "This list may be incomplete." }: { id: string; gaps: readonly ShapeGap[]; reason?: string | null | undefined; lead?: ReactNode }) {
  const [open, setOpen] = useFold(id, { remember: false });
  const region = useId();
  const own = reason === undefined || reason === null || reason === "" ? null : reason;
  const n = gaps.length + (own !== null ? 1 : 0);
  return (
    <div className="text-[12.5px] text-muted-foreground" data-testid="incomplete">
      <div className="leading-[22px]">
        {lead}
        {n > 0 && (
          <>
            {" "}
            <button
              type="button"
              aria-expanded={open}
              aria-controls={region}
              onClick={() => {
                setOpen(!open);
              }}
              className={`${TEXT_BUTTON} whitespace-nowrap`}
              data-testid="reasons-toggle"
            >
              {open ? "Hide" : "Show"} reasons ({n})
            </button>
          </>
        )}
      </div>
      <ul id={region} hidden={!open} className="mt-0.5 grid list-disc gap-0.5 pl-4 marker:text-border">
        {open && own !== null && <li className="[overflow-wrap:anywhere]">{own.replace(/\.?$/, ".")}</li>}
        {open && gaps.map((g, i) => <Reason key={`${g.cause}-${String(i)}`} gap={g} />)}
      </ul>
    </div>
  );
}
