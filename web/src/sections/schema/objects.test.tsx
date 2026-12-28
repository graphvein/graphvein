// ADR 0130: what a Supabase project has besides tables, from the server's
// golden (fixture supabase-calls): the groups under the tables, a
// function's detail with its users, and the filter.
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { parseSchemaObjects } from "@/api/schema";
import type { Status } from "@/api/status";
import { groupUses, objectGroups, reasonText, usesText } from "@/sections/schema/Objects";
import { AppShell } from "@/shell/AppShell";
import { fakeClient } from "@/test/apiFixtures";
import { goldenStatus } from "@/test/fixtures";
import { fakeSchemaClient, setsGolden, summaryGolden } from "@/test/schemaFixtures";
import objectsJson from "../../../../internal/server/testdata/schema-objects-supabase.golden.json";

const objects = parseSchemaObjects(objectsJson);
const ADD = "db_function:supabase/migrations/20240102000000_changes.sql#public.add%28integer%2Cinteger%29";
const enc = encodeURIComponent;

function show(sel: string | null) {
  const client = { ...fakeSchemaClient({ summary: summaryGolden("supabase"), sets: setsGolden("supabase"), tables: {} }), objects: () => Promise.resolve(objects) };
  window.history.replaceState(null, "", sel === null ? "#/schema" : `#/schema?sel=${enc(sel)}`);
  render(<AppShell fetcher={() => Promise.resolve<Status>(goldenStatus("fresh"))} client={fakeClient()} schemaClient={client} />);
}

describe("Supabase functions, buckets and edge functions", () => {
  beforeEach(() => {
    window.history.replaceState(null, "", "#/schema");
    window.localStorage.clear();
  });

  it("lists the groups that have something, in order", () => {
    expect(objectGroups(objects, false).map((g) => [g.label, g.objects.length])).toEqual([
      ["Functions", objects.functions.length],
      ["Storage buckets", objects.buckets.length],
      ["Edge functions", objects.edge_functions.length],
    ]);
    expect(objectGroups({ ...objects, buckets: [] }, false).map((g) => g.label)).toEqual(["Functions", "Edge functions"]);
    expect(objectGroups(null, false)).toEqual([]);
  });

  it("shows a function with its arguments, current definition and users", async () => {
    show(ADD);
    const detail = await screen.findByTestId("object-detail", undefined, { timeout: 5000 });
    expect(detail.textContent).toContain("Database function");
    expect(detail.textContent).toContain("a int4");
    // The body in force is in the later migration.
    expect(detail.textContent).toContain("supabase/migrations/20240102000000_changes.sql:1");
    const users = within(detail).getAllByTestId("object-user");
    expect(users.length).toBeGreaterThan(3);
    expect(users[0]?.textContent).toContain("load");
    expect(users[0]?.textContent).toContain("apps/web/lib");
    // The assumptions of every link stand once, in the section's header.
    expect(within(detail).getAllByTestId("object-rests-on")).toHaveLength(1);
    // The open calls are one closed line with their count and reason.
    const possible = within(detail).getByTestId("object-possible-users");
    expect(possible.textContent).toContain("May also be used by 3 calls");
    expect(possible.textContent).toContain("The call names this function, but where its client is created could not be followed.");
    expect(possible.textContent).toContain("The name or schema is decided when the code runs.");
    expect(within(detail).queryByTestId("possible-user")).toBeNull();
    fireEvent.click(within(possible).getByRole("button"));
    expect(within(detail).getAllByTestId("possible-user")).toHaveLength(3);
    // The link opened the group of the function; the others stay closed.
    expect(screen.getAllByTestId("object-group-header").map((h) => h.getAttribute("aria-expanded"))).toEqual(["true", "false", "false"]);
  });

  it("filters the rows with the tables and opens a row", async () => {
    show(null);
    await screen.findAllByTestId("object-group", undefined, { timeout: 5000 });
    expect(screen.queryByTestId("object-row")).toBeNull();
    fireEvent.change(screen.getByLabelText("Filter tables and columns"), { target: { value: "avatars" } });
    const rows = screen.getAllByTestId("object-row");
    expect(rows).toHaveLength(1);
    fireEvent.click(rows[0] as HTMLElement);
    expect((await screen.findByTestId("object-detail")).textContent).toContain("public: files can be read without a login");
  });

  it("keeps the groups closed at rest and remembers an opened one", async () => {
    show(null);
    const headers = await screen.findAllByTestId("object-group-header", undefined, { timeout: 5000 });
    expect(headers.map((h) => h.textContent)).toEqual(objectGroups(objects, false).map((g) => `${g.label}${String(g.objects.length)}${groupUses(g)}`));
    expect(headers.every((h) => h.getAttribute("aria-expanded") === "false")).toBe(true);
    fireEvent.click(headers[1] as HTMLElement);
    expect(screen.getAllByTestId("object-row")).toHaveLength(objects.buckets.length);
    expect(JSON.parse(window.localStorage.getItem("graphvein.folds") ?? "{}")).toEqual({ "schema.buckets": true });
    fireEvent.click(headers[1] as HTMLElement);
    expect(screen.queryByTestId("object-row")).toBeNull();
  });

  it("says nothing about uses of a trigger function and counts possible ones", () => {
    const one = (name: string) => objects.functions.filter((o) => o.node.name === name);
    expect(one("touch").map(usesText)).toEqual([""]);
    expect(one("may_change").map(usesText)).toEqual([expect.stringMatching(/^\d+ possible uses?$/)]);
    expect(groupUses({ key: "functions", label: "Functions", objects: one("touch") })).toBe("");
  });

  it("words every reason of a possible user", () => {
    for (const g of objectGroups(objects, true)) for (const o of g.objects) for (const u of o.possible_users) expect(reasonText(u.reason, o.node.kind)).toMatch(/^([A-Z]|config\.toml).*\.$/);
  });
});
