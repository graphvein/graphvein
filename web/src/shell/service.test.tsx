import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { setRequestRepository } from "@/api/client";
import { NOT_KNOWN, parseServices, selects, serviceTitle, withService } from "@/api/services";
import { replaceHash } from "@/router";
import { fileServiceOptions, forgetServices, SERVICE_KEY, ServiceAbsent, serviceLabel, serviceOptions, ServiceSelect, useServiceChoice, withServiceParam } from "@/shell/service";
import golden from "../../../internal/server/testdata/services.golden.json";

const services = parseServices(golden);
const options = serviceOptions(services.services.map((owner) => ({ owner, n: owner.routes })));

function Page({ available = true, repository = null }: { available?: boolean; repository?: string | null }) {
  const [service, set] = useServiceChoice(available, repository);
  return (
    <>
      <output data-testid="chosen">{service ?? "all"}</output>
      <ServiceSelect options={options} service={service} onService={set} title="t" />
    </>
  );
}

const select = () => screen.getByRole("combobox", { name: /^Service/ });

beforeEach(() => {
  window.sessionStorage.clear();
  forgetServices();
  setRequestRepository(null);
  window.history.replaceState(null, "", "#/api?tests=1");
});

describe("the service choice (ADR 0116)", () => {
  it("tells a service without a route from one that is gone", async () => {
    const web = { ...services.services[0], key: "web", id: "compose:web@web", label: "web" } as (typeof services.withoutRoutes)[number];
    const fetcher = () => Promise.resolve({ ...services, withoutRoutes: [web] });
    const page = render(<ServiceAbsent service="web" run="r" onAll={() => undefined} fetcher={fetcher} />);
    expect((await screen.findByTestId("service-gone")).textContent).toContain("No route belongs to web.");
    page.rerender(<ServiceAbsent service="basket" run="r" onAll={() => undefined} fetcher={fetcher} />);
    expect(screen.getByTestId("service-gone").textContent).toContain("There is no service basket any more.");
  });

  it("lists the known services with counts and one last entry for every folder", () => {
    render(<Page />);
    expect([...select().querySelectorAll("option")].map((o) => o.textContent)).toEqual(["All services · 15", "cart · 3", "jobs · 1", "pay · 2", "user · 2", "Service not known · 7"]);
    expect(fileServiceOptions(services).map((o) => o.label)).toEqual(["cart", "jobs", "pay", "user", "Service not known"]);
  });

  it("writes the choice in the address and the tab, and × clears both", () => {
    render(<Page />);
    const box = screen.getByTestId("service-filter-box");
    expect(box.dataset.on).toBe("false");
    // The clear button keeps its place while nothing is chosen.
    expect(screen.getByTestId("service-clear").className).toContain("invisible");
    fireEvent.change(select(), { target: { value: "cart" } });
    expect(window.location.hash).toBe("#/api?tests=1&service=cart");
    expect(window.sessionStorage.getItem(`${SERVICE_KEY}..`)).toBe("cart");
    expect(box.dataset.on).toBe("true");
    expect(box.className).toContain("bg-brand-soft");
    fireEvent.click(screen.getByRole("button", { name: "Show all services" }));
    // The button is gone, so the focus stays in the select.
    expect(document.activeElement).toBe(select());
    expect(window.location.hash).toBe("#/api?tests=1");
    expect(window.sessionStorage.getItem(`${SERVICE_KEY}..`)).toBeNull();
    expect(screen.getByTestId("chosen").textContent).toBe("all");
  });

  it("keeps the choice when a section rewrites its address or another section opens", () => {
    render(<Page />);
    fireEvent.change(select(), { target: { value: "user" } });
    act(() => {
      replaceHash("#/explorer?q=health");
    });
    expect(screen.getByTestId("chosen").textContent).toBe("user");
    expect(window.location.hash).toBe("#/explorer?q=health&service=user");
  });

  it("takes the service a link names over the stored one", () => {
    window.sessionStorage.setItem(`${SERVICE_KEY}..`, "cart");
    window.history.replaceState(null, "", "#/explorer?service=pay");
    render(<Page />);
    expect(screen.getByTestId("chosen").textContent).toBe("pay");
    expect(window.sessionStorage.getItem(`${SERVICE_KEY}..`)).toBe("pay");
  });

  it("does nothing while the routes are not split by service", () => {
    window.sessionStorage.setItem(`${SERVICE_KEY}..`, "cart");
    render(<Page available={false} />);
    expect(screen.getByTestId("chosen").textContent).toBe("all");
    expect(window.location.hash).toBe("#/api?tests=1");
  });

  it("keeps one choice per repository of a project", () => {
    const page = render(<Page repository="shop" />);
    fireEvent.change(select(), { target: { value: "cart" } });
    page.unmount();
    window.history.replaceState(null, "", "#/api");
    render(<Page repository="other" />);
    expect(screen.getByTestId("chosen").textContent).toBe("all");
  });

  it("shows a chosen service without routes as one, with 0", () => {
    window.history.replaceState(null, "", "#/api?service=web");
    render(<Page />);
    expect((select() as HTMLSelectElement).selectedOptions[0]?.textContent).toBe("web · 0");
  });

  it("words owners, folders and addresses", () => {
    const pay = services.services.find((s) => s.key === "pay");
    const tools = services.services.find((s) => s.key === "folder:tools");
    if (pay === undefined || tools === undefined) throw new Error("fixture changed");
    expect(serviceTitle(pay)).toBe(
      "Service pay: compose.yaml:8 builds it from apps/pay/. Assumes SI-V7: service pay is built from the folder of its Dockerfile apps/pay/Dockerfile (its build context apps is shared with other services)",
    );
    expect(serviceTitle(tools)).toBe("Folder tools/: service not known");
    expect(serviceLabel("folder:.", [])).toBe("./");
    expect(serviceLabel("folder:apps/web", [])).toBe("apps/web/");
    expect(selects(NOT_KNOWN, "folder:x")).toBe(true);
    expect(selects(NOT_KNOWN, "cart")).toBe(false);
    expect(selects("cart", "cart2")).toBe(false);
    expect(withService("/a?b=1", "folder:x y")).toBe("/a?b=1&service=folder%3Ax%20y");
    expect(withServiceParam("#/api", null)).toBe("#/api");
  });
});
