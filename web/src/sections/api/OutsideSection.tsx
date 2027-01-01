// The closed line "Calls 2 outside systems" on the page of a route: the public
// addresses its handler leads to, with or without encryption. Nothing stands
// there when none was seen.

import type { IdeStatus, RouteOutside } from "@/api/endpoints";
import { RowActions } from "@/components/RowPair";
import { MarkerIcon } from "@/components/markers/Markers";
import { PathTail } from "@/components/PathTail";
import { PeekPopover } from "@/components/PeekPopover";
import { SideIcon, SideSection } from "@/components/SideSection";
import { TooltipProvider } from "@/components/ui/tooltip";
import { counted } from "@/lib/words";
import { IdeButton } from "@/sections/api/parts";
import { encryptionWord } from "@/sections/security/words";

export function OutsideSection({ list, ide }: { list: readonly RouteOutside[]; ide: IdeStatus }) {
  if (list.length === 0) return null;
  const hosts = [...new Set(list.map((c) => c.host))];
  const open = new Set(list.filter((c) => c.encryption === "not_encrypted").map((c) => c.host));
  const rest = hosts.map((h) => (open.has(h) ? `${h}, not encrypted` : h)).join(" · ");
  return (
    <SideSection fold="api:outside-systems" label="Outside systems" testId="outside" icon={<SideIcon kind="outside_system" />} title={`Calls ${counted(hosts.length, { one: "outside system", many: "outside systems" })}`} rest={rest} restTitle={rest}>
      <TooltipProvider delayDuration={200}>
      <ul className="m-0 grid list-none gap-px p-0">
        {list.map((c, i) => (
          <li key={i} className="group/mrow flex h-7 min-w-0 items-center gap-2" data-testid="outside-call">
            <span className="min-w-0 truncate font-mono text-[12.5px]" title={`${c.method} ${c.host}${c.path}`}>
              {c.method} {c.host}
              {c.path}
            </span>
            <span className="flex-none text-xs text-muted-foreground">{encryptionWord(c.encryption)}</span>
            {c.why !== null && <MarkerIcon hit={{ kind: "assumption", ...(c.why === "" ? {} : { text: c.why }) }} active />}
            <span className="ml-auto flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
              <PathTail file={c.file} line={c.line} />
              <RowActions className="w-14 justify-end">
                {c.id !== null && <PeekPopover id={c.id} of={`${c.method} ${c.host}${c.path}`} />}
                <IdeButton ide={c.ide} status={ide} place={`${c.file}:${String(c.line)}`} />
              </RowActions>
            </span>
          </li>
        ))}
      </ul>
      </TooltipProvider>
    </SideSection>
  );
}
