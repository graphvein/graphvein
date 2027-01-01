// The calls a function makes that could not be followed (row CH17): one line
// under that function, whole in its tooltip, beside the notes of other rows.
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { LabelProvider } from "@/hooks/useLabels";
import { chainView } from "@/sections/architecture/chain";
import { ChainPanel } from "@/sections/architecture/ChainPanel";
import { chainGolden } from "@/test/architectureFixtures";

const ROUTE = "route:api/items.py#GET%20%2Fitems";
const TEXT = "2 more calls in this function could not be followed: notifier.Push (line 20), send (line 24).";

describe("calls that could not be followed", () => {
  it("stands once, under the function that makes them", () => {
    const answer = chainGolden(ROUTE);
    const member = answer.down?.steps[1]?.members.find((m) => m.kind === "function") ?? answer.down?.steps[0]?.members[0];
    if (answer.down === null || member === undefined) throw new Error("fixture changed");
    answer.down.ends = [...answer.down.ends, { member: member.id, row: "CH17", text: TEXT }];
    const noop = () => undefined;
    render(
      <LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: null, error: null })}>
        <ChainPanel state={{ kind: "ok", view: chainView(answer) }} startName="GET /items" dir="both" depth={6} depthTitle="" selected={null} peekStart={false} onSelect={noop} onDirection={noop} onDepth={noop} onRestart={noop} onLinks={noop} onClear={noop} />
      </LabelProvider>,
    );
    const lines = screen.getAllByTestId("chain-missing");
    expect(lines).toHaveLength(1);
    expect(lines[0]?.textContent).toBe("2 calls not followed: notifier.Push (line 20), send (line 24).");
    expect(lines[0]?.getAttribute("title")).toBe(TEXT);
    expect(screen.queryAllByTestId("chain-end").some((e) => e.textContent.includes("notifier.Push"))).toBe(false);
  });
});
