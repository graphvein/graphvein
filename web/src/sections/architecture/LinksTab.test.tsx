// The ledger's links between repositories: what they rest on is said once
// in the opened row, with a marker on the row itself.
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";

import { LinksTab } from "@/sections/architecture/LinksTab";
import { archGolden, projectArchGolden } from "@/test/architectureFixtures";

beforeEach(() => {
  window.localStorage.clear();
});

it("marks a link across repositories and says its assumption in words when opened", () => {
  render(<LinksTab data={projectArchGolden("frontend-overview")} />);
  const across = screen.getAllByTestId("link-across")[0] as HTMLElement;
  expect(across.textContent).toBe("linked across repositories");
  expect(across.querySelector('[data-marker="assumption"]')?.getAttribute("aria-label")).toContain("Assumes that the base URL leads to the matched repository");
  const row = across.closest("tr") as HTMLElement;
  fireEvent.click(within(row).getAllByRole("button")[0] as HTMLElement);
  expect(screen.getByTestId("assumption-line").textContent).toMatch(/^This connection (assumes that the base URL leads to that repository and adds no path\.|rests on \d assumptions · Show)$/);
});

it("names whose calls are not linked, and says when there is no link at all", () => {
  const data = archGolden("components");
  const { rerender } = render(<LinksTab data={data} />);
  fireEvent.click(within(screen.getByTestId("not-proven-section")).getByRole("button"));
  expect(screen.getByTestId("not-proven").textContent).toMatch(/\S+: 2 HTTP calls not linked to a route/);
  rerender(<LinksTab data={{ ...data, links: [], not_proven: [] }} />);
  expect(screen.getByText("No stored link between components.")).toBeDefined();
  expect(screen.getByText("Not proven · 0")).toBeDefined();
});
