// The "framework found, not read" lines (T084): counts only, from the
// server's golden answer, never "used".
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { parseNotRead } from "@/api/architecture";
import { API_AREAS, DATA_AREAS, NotReadLines, notReadFrameworks, notReadText, notReadTitle } from "@/components/NotReadLine";
import servlets from "../../../internal/server/testdata/servlets-not-read.golden.json";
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
      "Javalin",
      "Jersey",
      "Sanic",
      "Slim",
      "Spring WebFlux functional routes",
      "Symfony",
      "gRPC",
      "tonic",
    ]);
    expect(notReadFrameworks(production, DATA_AREAS).map((f) => f.framework)).toEqual(["Doctrine ORM", "Hibernate", "Mongoose", "MyBatis", "Peewee", "Spring Data JPA"]);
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

  it("counts servlets and JSP pages in files, and names the first of them", () => {
    const [jsp, servlet] = notReadFrameworks(parseNotRead(structuredClone(servlets.production), "servlets"), API_AREAS);
    if (jsp === undefined || servlet === undefined) throw new Error("fixture changed");
    expect(notReadText(jsp)).toBe("JSP pages found in 2 files, not read");
    expect(notReadTitle(jsp)).toBe("Found in mapped/src/main/webapp/WEB-INF/views/list.jspx, mapped/src/main/webapp/index.jsp. Graphvein doesn't read JSP pages, so their addresses aren't shown.");
    expect(notReadText(servlet)).toBe("Servlets found in 4 files, not read");
    expect(notReadTitle(servlet)).toMatch(/^Found in annotated\/.*\. Graphvein doesn't read servlets, so their routes aren't shown\.$/);
    expect(notReadText({ ...servlet, file_count: 1 })).toBe("Servlets found in 1 file, not read");
    expect(notReadTitle({ ...jsp, files: ["a", "b", "c", "d", "e", "f"], file_count: 40 })).toMatch(/^Found in a, b, c, d, e and 35 more\. /);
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
