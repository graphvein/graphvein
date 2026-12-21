// The "framework found, not read" lines (T084): counts only, from the
// server's golden answer, never "used".
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { parseNotRead } from "@/api/architecture";
import { API_AREAS, DATA_AREAS, NotReadLines, notReadFrameworks, notReadText, notReadTitle } from "@/components/NotReadLine";
import golden from "../../../internal/server/testdata/architecture-frameworks-not-read.golden.json";

const production = parseNotRead(structuredClone(golden.production), "production");
const all = parseNotRead(structuredClone(golden.all), "all");

describe("NotReadLine", () => {
  it("parses the server's answer and keeps the test manifest only in scope all", () => {
    expect(production.known).toBe(true);
    expect(production.frameworks.map((f) => f.framework)).not.toContain("Koa");
    expect(all.frameworks.map((f) => f.framework)).toContain("Koa");
  });

  it("splits the frameworks by area for the Interfaces and Data cards", () => {
    expect(notReadFrameworks(production, API_AREAS).map((f) => f.framework)).toEqual([
      "Actix Web",
      "Django REST framework",
      "Fiber",
      "Flask",
      "Hono",
      "Jersey",
      "Sanic",
      "Slim",
      "Spring Web MVC",
      "Spring WebFlux",
      "Symfony",
      "gRPC",
      "tonic",
    ]);
    expect(notReadFrameworks(production, DATA_AREAS).map((f) => f.framework)).toEqual(["Doctrine ORM", "Hibernate", "Mongoose", "Peewee", "Spring Data JPA"]);
  });

  it("writes plain words and the number, and the tooltip names the manifests", () => {
    const hono = production.frameworks.find((f) => f.framework === "Hono");
    expect(hono).toBeDefined();
    if (hono === undefined) return;
    expect(notReadText(hono)).toBe("Hono found in 2 manifests, not read");
    expect(notReadTitle(hono)).toBe("Declared (hono) in api/package.json, web/package.json. Graphvein does not read Hono, so its routes are not shown. A declared package may be unused.");
    const flask = production.frameworks.find((f) => f.framework === "Flask");
    expect(flask && notReadText(flask)).toBe("Flask found in 1 manifest, not read");
    const mongoose = production.frameworks.find((f) => f.framework === "Mongoose");
    expect(mongoose && notReadTitle(mongoose)).toContain("its models and tables are not shown");
  });

  it("shows nothing when the list is not known, absent, or empty", () => {
    expect(notReadFrameworks({ known: false, reason: "before_pass", frameworks: production.frameworks }, API_AREAS)).toEqual([]);
    expect(notReadFrameworks(undefined, API_AREAS)).toEqual([]);
    expect(parseNotRead(undefined, "x")).toEqual({ known: false, reason: "not_served", frameworks: [] });
    // A list sent with known false is dropped, never shown.
    expect(parseNotRead({ known: false, reason: "external_indexer", frameworks: golden.production.frameworks }, "x").frameworks).toEqual([]);
    const { container } = render(<NotReadLines frameworks={[]} />);
    expect(container.innerHTML).toBe("");
  });

  it("renders one line per framework with its tooltip, and never says used", () => {
    render(<NotReadLines frameworks={notReadFrameworks(production, API_AREAS)} />);
    const items = screen.getByTestId("not-read-frameworks").querySelectorAll("li");
    expect(items).toHaveLength(13);
    for (const li of items) {
      expect(li.textContent).toMatch(/^.+ found in \d+ manifests?, not read$/);
      expect(li.getAttribute("title")).not.toMatch(/\bis used\b|\buses\b/);
    }
  });
});
