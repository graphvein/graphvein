import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import type { IdeStatus } from "@/api/endpoints";
import type { UiFetcher } from "@/api/ui";
import { EditorProvider } from "@/hooks/useEditor";
import { LabelProvider } from "@/hooks/useLabels";
import { EDITOR_KEY } from "@/lib/editorChoice";
import { LABELS_KEY } from "@/lib/labelChoice";
import { ProjectCallers } from "@/sections/api/ProjectCallers";
import { ideFetcher, ideInfo } from "@/test/ideFixtures";
import { ASSUME, projectEndpoint } from "@/test/projectFixtures";

afterEach(() => {
  window.localStorage.clear();
});

const noDefault: UiFetcher = () => Promise.resolve({ api_version: 0, labels: null, error: null });

describe("cross-repository callers (T022 B9)", () => {
  it("lists other repositories' callers with repository, assumption, inferred wording and stale marking", () => {
    render(<ProjectCallers project={projectEndpoint()} repository="express" />);
    const rows = screen.getAllByTestId("project-caller");
    expect(rows).toHaveLength(2);
    expect(within(rows[0] as HTMLElement).getByTestId("repo-badge").textContent).toBe("react");
    // Both callers share the tier (T117 A') and the assumption: each is
    // said once above, each row carries the two markers.
    const legend = screen.getByTestId("project-legend-chip");
    expect(legend.textContent).toBe("Inferred · 0.7");
    expect(legend.getAttribute("title")).toBe("Inferred across repositories: calls_route project link, inferred 0.7. Higher numbers mean stronger evidence for a link. The number isn't a probability.");
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("Both links assume that the base URL leads to the matched repository.");
    expect(document.body.textContent).not.toContain(ASSUME);
    expect(within(rows[0] as HTMLElement).queryByTestId("project-link-label")).toBeNull();
    expect(rows[0]?.querySelector('[data-marker="inferred_link"]')?.getAttribute("aria-label")).toContain("Inferred · 0.7: Inferred across repositories");
    expect(rows[0]?.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label")).toBe("Assumes that the base URL leads to the matched repository, which the code doesn't show.");
    expect(rows[0]?.textContent).toContain("src/shared/api/api.gen.ts:40");
    expect(rows[1]?.getAttribute("data-stale")).toBe("true");
    expect(within(rows[1] as HTMLElement).getByTestId("stale-link").getAttribute("title")).toContain("react was indexed again after the link pass");
    expect(rows[1]?.textContent).toContain("react no longer stores this call");
    const possible = screen.getByTestId("project-possible");
    expect(possible.textContent).toContain("May be called by 2 calls of other repositories");
    const items = screen.getAllByTestId("project-possible-caller");
    expect(items[0]?.textContent).toContain("may call it (ambiguous across repositories; 3 candidate routes in axum, express)");
    expect(items[1]?.textContent).toContain("may call it (not linked: a candidate provider had no stored index; no stored index: ghost)");
    expect(screen.queryByTestId("project-declaration-conflicts")).toBeNull();
  });

  it("marks in-repository callers that conflict with a scope declaration", () => {
    const p = projectEndpoint();
    p.declaration_conflicts = [{ call: "client_call:web", consumer: "mono/web", declared: ["`mono/web` consumes `mono/orders`"], target: "route:x", target_scope: "users" }];
    render(<ProjectCallers project={p} repository="mono" />);
    const box = screen.getByTestId("project-declaration-conflicts");
    expect(box.textContent).toContain("1 caller is linked to a different part of this repository than your project file says");
    expect(box.textContent).toContain("Linked to: users.");
  });

  it("uses the technical label style", async () => {
    window.localStorage.setItem(LABELS_KEY, "technical");
    render(
      <LabelProvider fetcher={noDefault}>
        <ProjectCallers project={projectEndpoint()} repository="express" />
      </LabelProvider>,
    );
    const labels = await screen.findAllByTestId("project-legend-chip");
    expect(labels[0]?.textContent).toBe("inferred 0.7");
  });

  it("keeps the chip on each row when the callers differ, and says two assumptions in one closed line", () => {
    const p = projectEndpoint();
    const second = p.callers[1];
    if (second === undefined) throw new Error("fixture: two callers");
    second.confidence = 0.6;
    second.assumption = "declared in graphvein-project.yaml: `react` consumes `express`";
    render(<ProjectCallers project={p} repository="express" />);
    const rows = screen.getAllByTestId("project-caller");
    for (const r of rows) {
      expect(within(r).getByTestId("project-link-label")).toBeTruthy();
      expect(r.querySelector('[data-marker="inferred_link"]')).toBeNull();
    }
    expect(rows.map((r) => r.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label"))).toEqual([
      "Assumes that the base URL leads to the matched repository, which the code doesn't show.",
      "Declared in graphvein-project.yaml: react consumes express.",
    ]);
    expect(screen.queryByTestId("marker-legend")).toBeNull();
    expect(screen.getAllByTestId("assumption-line")[0]?.textContent).toBe("Both links rest on 2 assumptions · Show");
  });

  it("renders nothing on a single-repository server", () => {
    const { container } = render(<ProjectCallers project={null} repository="express" />);
    expect(container.textContent).toBe("");
  });
});

// Project-caller links follow the browser's and the repository's choice
// like every other editor link: the server builds them with editor= and
// the member's graphvein.yaml and says how (ide_status); the view uses that
// status and the shared first-click chooser.
describe("API descriptions without a known server", () => {
  it("names them where the linked ones stand, with a shared reason once", () => {
    const reason = "No call generated from this API description is linked to another repository.";
    const op = (repository: string) => ({ repository, identity: `api_operation:${repository}`, file: "openapi.yaml", name: "GET /customers", reason });
    render(<ProjectCallers project={{ ...projectEndpoint(), unplaced_operations: [op("user"), op("cards")] }} repository="express" />);
    expect(screen.getByTestId("unplaced-operations").textContent).toBe(`Same method and path, not linked: useropenapi.yamlcardsopenapi.yaml${reason}`);
  });
});

describe("project caller editor links", () => {
  function withLink(link: string, status: IdeStatus) {
    const p = projectEndpoint();
    const first = p.callers[0];
    if (first?.node === null || first === undefined) throw new Error("fixture: the first caller has no node");
    first.node.ide = { link, line: 40, column: 1, exact: true, line_only: false, caveat: null };
    first.ide_status = status;
    return p;
  }

  it("names the browser's choice the server applied, never 'ignored'", async () => {
    window.localStorage.setItem(EDITOR_KEY, "zed");
    const p = withLink("zed://file/r/src/shared/api/api.gen.ts:40:1", { available: true, error: null, label: "Open in Zed", editor: "zed", source: "request" });
    render(
      <EditorProvider fetcher={ideFetcher(ideInfo())}>
        <ProjectCallers project={p} repository="express" />
      </EditorProvider>,
    );
    const button = await screen.findByTestId("ide-button");
    await waitFor(() => {
      expect(button.getAttribute("aria-label")).toContain("your choice in this browser");
    });
    expect(button.getAttribute("aria-label")).not.toContain("ignored");
    expect(button.getAttribute("href")).toBe("zed://file/r/src/shared/api/api.gen.ts:40:1");
    expect(button.getAttribute("aria-haspopup")).toBeNull();
  });

  it("names the member repository's editor from its graphvein.yaml", async () => {
    const p = withLink("cursor://file/r/src/shared/api/api.gen.ts:40:1", { available: true, error: null, label: "Open in Grok Build", editor: "cursor", source: "repository" });
    render(
      <EditorProvider fetcher={ideFetcher(ideInfo({ source: "repository", editor: "cursor", label: "Open in Grok Build" }))}>
        <ProjectCallers project={p} repository="express" />
      </EditorProvider>,
    );
    const button = await screen.findByTestId("ide-button");
    await waitFor(() => {
      expect(button.getAttribute("aria-label")).toContain("the repository default from graphvein.yaml");
    });
    expect(button.getAttribute("aria-haspopup")).toBeNull();
  });

  it("asks with the shared chooser while nothing chose an editor", async () => {
    const p = withLink("vscode://file/r/src/shared/api/api.gen.ts:40:1", { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "builtin" });
    render(
      <EditorProvider fetcher={ideFetcher(ideInfo())}>
        <ProjectCallers project={p} repository="express" />
      </EditorProvider>,
    );
    const button = await screen.findByTestId("ide-button");
    await waitFor(() => {
      expect(button.getAttribute("aria-haspopup")).toBe("dialog");
    });
    fireEvent.click(button);
    expect(await screen.findByTestId("editor-chooser")).toBeTruthy();
  });
});
