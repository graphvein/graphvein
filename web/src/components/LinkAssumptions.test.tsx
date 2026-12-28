import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { parseLinkAssumptions } from "@/api/architecture";
import { LinkAssumptionLine, LinkAssumptionMark } from "@/components/LinkAssumptions";
import { assumption, changeHash } from "@/lib/assumptions";

const WRAPPER = { id: "user_declared_wrapper", text: "graphvein.yaml declares fetchData (web/utils/apis.ts) an HTTP client wrapper (clients.wrappers): the source does not prove it sends this request" };

beforeEach(() => {
  window.localStorage.clear();
});

describe("LinkAssumptions", () => {
  it("opens to a declaration's own sentence with the link that changes it (ADR 0097, row HR-36)", () => {
    render(<LinkAssumptionLine lists={[[WRAPPER], []]} />);
    expect(screen.getByTestId("assumption-line").textContent).toBe("1 of 2 links rests on 1 assumption · Show");
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    expect(screen.getByTestId("assumption-item").textContent).toBe(`${WRAPPER.text}. change or remove`);
    expect(screen.getByTestId("declared-change").getAttribute("href")).toBe("#/unread?cause=client_calls");
  });

  it("leads from an address you gave to its service's panel (ADR 0121)", () => {
    const text = "user:8080 is the address of user, as you declared in graphvein.yaml";
    render(<LinkAssumptionLine lists={[[{ id: "user_declared_service_address", text }]]} />);
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    expect(screen.getByTestId("assumption-item").textContent).toBe(`${text}. change or remove`);
    expect(screen.getByTestId("declared-change").getAttribute("href")).toBe("#/explorer?named=user%3A8080");
    expect(changeHash("user_declared_service_address", `Assumption: ${text.replace("user:8080", "[fd00::1]:80")}`)).toBe("#/explorer?named=%5Bfd00%3A%3A1%5D%3A80");
    expect(changeHash("user_declared_env_base", text)).toBe("#/unread?cause=client_calls");
    expect(changeHash("user_declared_route_prefix_shadowing", text)).toBe("#/unread?cause=route_paths");
    expect(assumption({ id: "user_declared_service_folder", text: "the code in user/ runs as the service user, as you declared in graphvein.yaml" })).toMatchObject({ declared: true, change: "#/explorer" });
  });

  it("never puts a sentence of its own after 'assumes that'", () => {
    const text = "this call is in the documentation copy docs/versioned_docs/version-1.9.0 for version 1.9.0 (Docusaurus versioned docs): it is matched against today's routes, which that version's server may not have had";
    render(<LinkAssumptionMark list={[{ id: "versioned_docs", text }]} />);
    expect(screen.getByRole("img").getAttribute("aria-label")).toBe(`T${text.slice(1)}.`);
  });

  it("shows no id of a row, and nothing for a link without assumptions", () => {
    const { container, rerender } = render(<LinkAssumptionLine lists={[[{ id: "UP-V1", text: "The route is served below a prefix the code does not fix." }]]} />);
    expect(container.textContent).toBe("This link assumes that the route is served below a prefix the code does not fix.");
    rerender(<LinkAssumptionLine lists={[[], []]} />);
    expect(container.textContent).toBe("");
  });
  it("writes names of the code as code in the line and plain in the tooltip", () => {
    const text = "the environment variable `USER_HOST` is unset where `payment` runs";
    const { container } = render(<LinkAssumptionLine lists={[[{ id: "SI-V3", text }]]} />);
    expect(container.textContent).toBe("This link assumes that the environment variable USER_HOST is unset where payment runs.");
    expect([...container.querySelectorAll("code")].map((c) => c.textContent)).toEqual(["USER_HOST", "payment"]);
    render(<LinkAssumptionMark list={[{ id: "SI-V3", text }]} />);
    expect(screen.getByRole("img", { name: "Assumes that the environment variable USER_HOST is unset where payment runs." })).toBeDefined();
  });

  it("starts every opened assumption with a capital letter, but a name of the code as written", () => {
    const texts = ["port `8080` is the port service `cart` listens on", "gateway `web` routes `/api` to service `cart`", "`axios` sends it", "user:8080 is the address of user"];
    render(<LinkAssumptionLine lists={[texts.map((text, i) => ({ id: `SI-V${String(i)}`, text }))]} />);
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    expect(screen.getAllByTestId("assumption-item").map((x) => x.textContent)).toEqual(["Port 8080 is the port service cart listens on.", "Gateway web routes /api to service cart.", "axios sends it.", "user:8080 is the address of user."]);
  });

  it("opens the places the server sends", () => {
    const text = "the code at a.ts:1, b.ts:2, c.ts:3 and 2 more, which Graphvein could not follow, does not change the address of requests made with axios";
    const places = ["a.ts:1", "b.ts:2", "c.ts:3", "d.ts:4", "e.ts:5"];
    const list = parseLinkAssumptions([{ id: "AX-V1", text, short: "5 places Graphvein couldn't follow don't change where axios sends requests", places }], "list");
    render(<LinkAssumptionLine lists={[list]} />);
    fireEvent.click(screen.getByTestId("assumptions-toggle"));
    fireEvent.click(screen.getByTestId("places-button"));
    expect(screen.getByTestId("places").textContent).toBe("a.ts:1, b.ts:2, c.ts:3, d.ts:4, e.ts:5");
    expect(() => parseLinkAssumptions([{ id: "AX-V1", text, places: [1] }], "list")).toThrow("list[0].places[0]");
  });
});
