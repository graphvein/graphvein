// The Explorer of a repository of several services (ADR 0116), rendered
// from the server's own goldens (the route-services fixture) with a fake
// try-it server that keeps one address per service.
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { ApiError, setRequestRepository } from "@/api/client";
import { parseOpenApi, type ExplorerClient } from "@/api/openapi";
import { parseServices } from "@/api/services";
import type { EnvAddress, AddEnvironment, Environment, Environments, TryItClient } from "@/api/tryit";
import type { StatusView } from "@/hooks/useStatus";
import { ExplorerSection } from "@/sections/explorer/ExplorerSection";
import { sumCounts } from "@/sections/explorer/ServiceBlocks";
import { downloadName } from "@/sections/explorer/SpecView";
import { ProjectProvider } from "@/shell/project";
import { forgetServices } from "@/shell/service";
import { goldenStatus } from "@/test/fixtures";
import { project } from "@/test/projectFixtures";
import { env, prepared } from "@/test/tryitFixtures";
import documents from "../../../../internal/server/testdata/service-documents.golden.json";
import golden from "../../../../internal/server/testdata/services.golden.json";

const all = parseServices(golden);
const shown = ["cart", "user", "folder:legacy"];
const services = { ...all, services: all.services.filter((s) => shown.includes(s.key)), withoutRoutes: all.services.filter((s) => s.key === "pay") };
const docOf = (key: string) => parseOpenApi(structuredClone((documents as Record<string, unknown>)[key]));

function ok(): StatusView {
  return { kind: "ok", status: goldenStatus("fresh") };
}

function explorer(archives: [string, string | null][] = [], texts: string[] = []): ExplorerClient {
  const of = (key: string | null): ExplorerClient => ({
    document: () => (key === null ? Promise.reject(new Error("the repository's document was read")) : Promise.resolve({ kind: "document", document: docOf(key) })),
    memberDocument: () => Promise.reject(new Error("not used")),
    text: (format) => {
      texts.push(`${key ?? ""} ${format}`);
      return Promise.resolve("");
    },
    pathValues: () => Promise.reject(new Error("not used")),
    editPathValues: () => Promise.reject(new Error("not used")),
    operationTags: () => Promise.resolve(new Map()),
    ...(key !== null
      ? {}
      : {
          services: () => Promise.resolve(services),
          forService: (k: string) => of(k),
          archive: (format: "json" | "yaml", only: string | null) => {
            archives.push([format, only]);
            return Promise.resolve(new Blob([]));
          },
          memberOperations: () => Promise.resolve(9),
        }),
  });
  return of(null);
}

const CERTIFICATE = { environment: "repository:compose", origin: "https://localhost:8001", certificate: { subject: "CN=x", issuer: "CN=x", sans: [], not_before: "2026-01-01T00:00:00Z", not_after: "2027-01-01T00:00:00Z", sha256: "ab", self_signed: true }, reason: "", pinned_sha256: [] };

/** Server keeps one environment with an address per service, or one shared
 * address. */
class Server {
  addresses: Record<string, string> = { cart: "http://localhost:8001", user: "http://localhost:8002" };
  /** An entry no service uses now, for legacy. */
  old: EnvAddress | null = null;
  shared: string | null = null;
  selected = true;
  /** prepare answers that the page showed another destination. */
  refuse = false;
  /** select answers that the warning listed other addresses. */
  refuseSelect = false;
  /** send meets a certificate nothing trusts. */
  untrusted = false;
  production = false;
  calls: { name: string; service: string | null; body: unknown }[] = [];

  list(service: string | null): Environments {
    const baseUrl = this.shared ?? (service === null ? "" : (this.addresses[service] ?? ""));
    const e: Environment = env({
      id: "repository:compose",
      name: "compose",
      label: this.production ? "production" : "local",
      production: this.production,
      baseUrl,
      origin: baseUrl,
      selected: this.selected,
      auth: { header: null, env: null, envSet: false, prefix: null, sessionValue: false },
      ...(this.shared !== null ? { shared: true } : { addresses: Object.entries(this.addresses).map(([s, u]): EnvAddress => ({ service: s, id: `compose:${s}@${s}`, label: s, baseUrl: u, listed: true, auth: s === "cart" ? { header: "X-Key", env: "CART_KEY" } : null, mayBeFor: [] })).concat(this.old === null ? [] : [this.old]) }),
      ...(service !== null && baseUrl === "" ? { addressMissing: true } : {}),
    });
    return {
      repository: "services",
      token: "tok",
      selected: this.selected ? e.id : null,
      environments: this.shared === null && Object.keys(this.addresses).length === 0 ? [] : [e],
      files: [{ target: "repository", file: "graphvein.yaml", exists: true, hash: "h", writable: true }],
      configError: null,
      limits: { request_body_bytes: 1, response_body_bytes: 1, timeout_seconds: 30, confirmation_ttl_seconds: 120 },
      ceilings: { request_bytes: 1, response_bytes: 1, timeout_seconds: 1 },
    };
  }

  client(service: string | null = null): TryItClient {
    const record = (name: string, body: unknown) => this.calls.push({ name, service, body });
    return {
      environments: () => Promise.resolve(this.list(service)),
      memberEnvironments: () => Promise.resolve(this.list(null)),
      suggestions: () => {
        record("suggestions", null);
        return Promise.resolve({ repository: "services", notice: "", suggestions: [] });
      },
      edit: (body) => {
        record("edit", body);
        const e = (body as AddEnvironment).environment;
        if (body.apply && service !== null) this.addresses[service] = e.base_url;
        return Promise.resolve({ applied: body.apply, target: "repository", file: "graphvein.yaml", baseHash: "h", resultHash: "r", diff: "+x", valid: true, problems: [], change: "sets the address", environment: "repository:compose" });
      },
      select: (body) => {
        record("select", body);
        if (this.refuseSelect) return Promise.reject(new ApiError("http", "destination_changed: listed", 409, "destination_changed"));
        this.selected = body.environment !== "";
        return Promise.resolve({ selected: body.environment, production: this.production, acknowledged: false, acknowledgementRequired: false, remembered: false });
      },
      auth: (body) => {
        record("auth", body);
        return Promise.resolve({ environment: body.environment, header: null, sessionValue: true });
      },
      prepare: (body) => {
        record("prepare", body);
        if (this.refuse) return Promise.reject(new ApiError("http", "destination_changed: nothing was sent", 409, "destination_changed"));
        const key = /^route:([^/]+)\//.exec(body.route)?.[1] ?? "";
        return Promise.resolve(
          prepared({ environment: "repository:compose", method: body.method, url: `${this.shared ?? this.addresses[key] ?? ""}${body.path}`, service: key, authHeader: null, authSource: null, confirmationRequired: body.method !== "GET", confirmationReasons: body.method === "GET" ? [] : this.shared !== null ? ["method", "shared_address"] : ["method"], confirmation: body.method === "GET" ? null : "c1", ...(this.shared !== null ? { shared: true } : {}) }),
        );
      },
      send: (body) => {
        record("send", body);
        if (this.untrusted) return Promise.reject(new ApiError("http", "upstream_certificate_untrusted: no", 502, "upstream_certificate_untrusted", CERTIFICATE));
        return Promise.reject(new Error("stop here"));
      },
      ...(service === null ? { forService: (k: string) => this.client(k) } : {}),
    };
  }
}

const part = (key: string) => {
  const p = screen.getAllByTestId("service-part").find((x) => x.dataset.service === key);
  if (p === undefined) throw new Error(`no block ${key}`);
  return p;
};
const openOp = (box: HTMLElement, op: string) => {
  const row = within(box)
    .getAllByTestId("operation")
    .find((r) => r.dataset.op === op);
  const button = row?.querySelector("button");
  if (row === undefined || button === null || button === undefined) throw new Error(`no operation ${op}`);
  fireEvent.click(button);
  return row;
};

beforeEach(() => {
  window.sessionStorage.clear();
  forgetServices();
  setRequestRepository(null);
  window.history.replaceState(null, "", "#/explorer");
});

describe("the Explorer by service (ADR 0116)", () => {
  it("shows one block per service with its address, then the folders whose service is not known", async () => {
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    await screen.findAllByTestId("service-part");
    expect(screen.getAllByTestId("service-part").map((p) => p.dataset.service)).toEqual(["cart", "user", "folder:legacy"]);
    const unknown = screen.getByTestId("service-not-known");
    expect(within(unknown).getAllByTestId("service-part")).toHaveLength(1);
    expect(unknown.textContent).toContain("Service not known · by application folder");
    await waitFor(() => {
      expect(within(part("cart")).getByTestId("part-address").textContent).toBe("http://localhost:8001");
    });
    expect(within(part("user")).getByTestId("part-address").textContent).toBe("http://localhost:8002");
    expect(within(part("folder:legacy")).getByTestId("part-address").textContent).toBe("Set Try it address");
    expect(within(part("folder:legacy")).getByRole("button", { name: "Set the Try it address of legacy/" })).toBeTruthy();
    expect(screen.getByTestId("environment-trigger").textContent).toContain("an address for 2 of 3 services and folders");
    expect(screen.getByTestId("explorer-summary").textContent).toContain("7 operations generated");
    // Only rows with an address carry the environment's label.
    expect(within(part("cart")).getAllByTestId("row-env-label")).toHaveLength(3);
    expect(within(part("folder:legacy")).queryByTestId("row-env-label")).toBeNull();
  });

  it("finds the equal paths of every service, and lists a conflict inside a folder with its places and why", async () => {
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    await screen.findAllByTestId("service-part");
    fireEvent.change(screen.getByRole("textbox", { name: "Filter operations" }), { target: { value: "health" } });
    expect(screen.getAllByTestId("operation").map((o) => o.dataset.op)).toEqual(["GET /health", "GET /health"]);
    const c = within(part("folder:legacy")).getByTestId("part-conflicts").textContent;
    expect(c).toContain("Registered more than once in legacy/. Graphvein can't tell which one answers, so it isn't in the spec.");
    expect(c).toContain("legacy/admin/server.js:5 · legacy/server.js:5");
    expect(screen.getByTestId("filter-note").textContent).toBe("Showing 2 of 7 operations matching “health”, and 1 conflict.");
    // The rows' panels have ids of their own.
    openOp(part("cart"), "GET /health");
    openOp(part("user"), "GET /health");
    const ids = [...document.querySelectorAll("[id^=op-]")].map((e) => e.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("downloads one archive for all services and one document for a chosen one", async () => {
    const archives: [string, string | null][] = [];
    const texts: string[] = [];
    URL.createObjectURL = () => "blob:x";
    URL.revokeObjectURL = () => undefined;
    render(<ExplorerSection status={ok()} client={explorer(archives, texts)} tryItClient={new Server().client()} />);
    await screen.findAllByTestId("service-part");
    expect(screen.getByRole<HTMLButtonElement>("radio", { name: "Spec" }).disabled).toBe(true);
    const zip = screen.getByRole("button", { name: "YAML: a zip with one file per service" });
    expect(zip.textContent).toBe("YAMLzip");
    expect(zip.title).toBe("save fixture-openapi.zip, a zip with one YAML file per service");
    fireEvent.click(zip);
    await waitFor(() => {
      expect(archives).toEqual([["yaml", null]]);
    });
    fireEvent.change(screen.getByTestId("service-filter"), { target: { value: "cart" } });
    await screen.findAllByTestId("operation-group");
    expect(window.location.hash).toBe("#/explorer?service=cart");
    expect(screen.getByTestId("explorer-summary").textContent).toContain("3 operations generated");
    fireEvent.click(screen.getByRole("button", { name: "JSON" }));
    await waitFor(() => {
      expect(texts).toEqual(["cart json"]);
    });
    expect(downloadName("shop", "json", services.services[0])).toBe("shop-cart-openapi.json");
    expect(downloadName("shop", "yaml", services.services[2])).toBe("shop-legacy.folder-openapi.yaml");
  });

  it("opens the one folder's document for Service not known, and says when a service has no route", async () => {
    window.history.replaceState(null, "", "#/explorer?service=folder%3A*");
    const page = render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    expect((await screen.findByTestId("conflicts")).textContent).toContain("legacy/server.js:5");
    expect(screen.getByTestId("explorer-summary").textContent).toContain("the service of the routes in legacy/ is not known");
    page.unmount();
    window.history.replaceState(null, "", "#/explorer?service=pay");
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    expect((await screen.findByTestId("service-without-routes")).textContent).toBe("No route belongs to pay.");
  });

  it("opens a linked route in its service, also from another chosen one", async () => {
    window.history.replaceState(null, "", `#/explorer?route=${encodeURIComponent("route:user/server.js#POST%20%2Flogin")}&service=cart`);
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    await screen.findAllByTestId("service-part");
    const row = within(part("user"))
      .getAllByTestId("operation")
      .find((r) => r.dataset.op === "POST /login");
    expect(row?.querySelector("button")?.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("service-filter-box").dataset.on).toBe("false");
  });

  it("names the destination, sends with the route only and confirms by service", async () => {
    const server = new Server();
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    const row = openOp(part("user"), "POST /login");
    fireEvent.click(await within(row).findByRole("button", { name: /Try it out/ }));
    expect((await within(row).findByTestId("tryit-env")).textContent).toContain("to user in local compose http://localhost:8002");
    expect(within(row).getByTestId("tryit-destination").textContent).toBe("POST http://localhost:8002/login");
    const send = within(row).getByTestId("tryit-send");
    expect(send.textContent).toBe("Send POST to user…");
    fireEvent.click(send);
    const confirm = await within(row).findByTestId("tryit-confirm");
    expect(confirm.textContent).toContain("Send POST to user in localcompose?");
    expect(confirm.textContent).toContain("Don't ask again for user in compose until I switch");
    expect(within(confirm).getByTestId("confirm-send").textContent).toBe("Send POST to user");
    const p = server.calls.find((c) => c.name === "prepare");
    expect(p?.service).toBe("user");
    expect(p?.body).not.toHaveProperty("service");
  });

  it("asks each time at one address for all services", async () => {
    const server = new Server();
    server.shared = "http://localhost:9000";
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    await waitFor(() => {
      expect(screen.getByTestId("environment-trigger").textContent).toContain("http://localhost:9000, one address for all services");
    });
    const row = openOp(part("user"), "POST /login");
    fireEvent.click(await within(row).findByRole("button", { name: /Try it out/ }));
    expect((await within(row).findByTestId("tryit-env")).textContent).toContain("one address for all services");
    fireEvent.click(within(row).getByTestId("tryit-send"));
    const confirm = await within(row).findByTestId("tryit-confirm");
    expect(within(confirm).queryByTestId("confirm-remember")).toBeNull();
    expect(within(confirm).getByTestId("confirm-reasons").textContent).toContain("one address for all services: it asks each time");
  });

  it("adds an address for one service to the selected environment, and every block reads it", async () => {
    const server = new Server();
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    const row = openOp(part("folder:legacy"), "GET /legacy");
    fireEvent.click(await within(row).findByRole("button", { name: /Try it out/ }));
    const none = await within(row).findByTestId("tryit-unavailable");
    expect(none.textContent).toBe("No address is set for legacy/: nothing can be sent to it yet.Set the Try it address of legacy/…");
    fireEvent.click(within(none).getByRole("button"));
    const dialog = await screen.findByTestId("add-environment");
    expect(dialog.textContent).toContain("Set the Try it address of legacy/");
    expect(within(dialog).getByTestId("add-existing").textContent).toContain("Added to the environment local compose");
    fireEvent.change(within(dialog).getByTestId("add-url"), { target: { value: "http://localhost:8003" } });
    fireEvent.click(within(dialog).getByTestId("add-preview"));
    fireEvent.click(await within(dialog).findByTestId("add-apply"));
    await waitFor(() => {
      expect(within(part("folder:legacy")).getByTestId("part-address").textContent).toBe("http://localhost:8003");
    });
    const edits = server.calls.filter((c) => c.name === "edit");
    expect(edits.map((e) => e.service)).toEqual(["folder:legacy", "folder:legacy"]);
    expect((edits[0]?.body as AddEnvironment).environment).toEqual({ name: "compose", base_url: "http://localhost:8003" });
    await waitFor(() => {
      expect(screen.getByTestId("environment-trigger").textContent).toContain("an address for 3 of 3 services and folders");
    });
  });

  it("says where a service has an address while no environment is selected", async () => {
    const server = new Server();
    server.selected = false;
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    await waitFor(() => {
      expect(within(part("cart")).getByTestId("part-address").textContent).toBe("address in compose: select an environment");
    });
    expect(within(part("cart")).queryByRole("button", { name: /address/ })).toBeNull();
    expect(within(part("folder:legacy")).getByRole("button", { name: "Set the Try it address of legacy/" })).toBeTruthy();
  });

  it("points to the environment also for an address that waits for confirmation", async () => {
    const server = new Server();
    server.selected = false;
    server.old = { service: "", id: "billing@legacy", label: "billing", baseUrl: "http://localhost:8003", listed: false, auth: null, mayBeFor: ["folder:legacy"] };
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    await waitFor(() => {
      expect(within(part("folder:legacy")).getByTestId("part-address").textContent).toBe("address in compose: select an environment");
    });
  });

  it("offers an address no service uses now, and moves its login only when told", async () => {
    const server = new Server();
    server.old = { service: "", id: "billing@legacy", label: "billing", baseUrl: "http://localhost:8003", listed: false, auth: { header: "X-Old", env: "OLD_KEY" }, mayBeFor: ["folder:legacy"] };
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    fireEvent.click(await within(part("folder:legacy")).findByRole("button", { name: "Confirm the address of legacy/" }));
    const dialog = await screen.findByTestId("add-environment");
    expect(dialog.textContent).toContain("Use localhost:8003 for legacy/?");
    expect(dialog.textContent).toContain("You gave this address for billing, which no longer exists. Use it for legacy/ only if legacy/ runs there.");
    expect(dialog.textContent).toContain("Graphvein sends requests only to this address, and only after you save it.");
    expect(dialog.textContent).not.toContain("billing@legacy");
    expect(within(dialog).getByTestId<HTMLInputElement>("add-url").readOnly).toBe(true);
    const login = within(dialog).getByRole("group", { name: "Login" });
    const radios = within(login).getAllByRole<HTMLInputElement>("radio");
    expect(radios.map((r) => r.closest("label")?.textContent)).toEqual([
      "Don't send a loginThe login saved for billing is removed from graphvein.yaml.",
      "Move the saved login from billing to legacy/Header X-Old, value from the environment variable OLD_KEY.",
      "Use another login",
    ]);
    expect(radios.map((r) => r.checked)).toEqual([true, false, false]);
    expect(dialog.textContent.split("graphvein.yaml stores the variable's name, never the password.")).toHaveLength(2);
    const environment = async (n: number) => {
      fireEvent.click(await within(dialog).findByTestId("add-preview"));
      await waitFor(() => {
        expect(server.calls.filter((c) => c.name === "edit")).toHaveLength(n);
      });
      return (server.calls.at(-1)?.body as AddEnvironment).environment;
    };
    expect(await environment(1)).toEqual({ name: "compose", base_url: "http://localhost:8003", from: "billing@legacy" });
    fireEvent.click(radios[1] ?? dialog);
    expect(await environment(2)).toMatchObject({ from: "billing@legacy", keep_auth: true });
    fireEvent.click(radios[2] ?? dialog);
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Login variable" }), { target: { value: "NEW_KEY" } });
    const third = await environment(3);
    expect(third).toMatchObject({ from: "billing@legacy", auth: { header: "Authorization", env: "NEW_KEY" } });
    expect(third).not.toHaveProperty("keep_auth");
  });

  it("asks for the login when the address of a service changes", async () => {
    const server = new Server();
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    fireEvent.change(screen.getByRole("combobox", { name: /^Service/ }), { target: { value: "cart" } });
    fireEvent.click(await screen.findByTestId("environment-trigger"));
    const url = await screen.findByTestId("picker-url");
    fireEvent.change(url, { target: { value: "http://localhost:9001" } });
    fireEvent.submit(url.closest("form") ?? url);
    const dialog = await screen.findByTestId("add-environment");
    expect(within(dialog).queryByTestId("login-choice")).toBeNull();
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Environment name" }), { target: { value: "compose" } });
    const login = within(dialog).getByRole("group", { name: "Login" });
    expect(login.textContent).toContain("Don't send a loginThe login saved for cart is removed from graphvein.yaml.");
    fireEvent.click(within(login).getByRole("radio", { name: /^Keep the saved login for the new address/ }));
    fireEvent.click(within(dialog).getByTestId("add-preview"));
    await waitFor(() => {
      expect(server.calls.at(-1)).toMatchObject({ name: "edit", service: "cart", body: { environment: { name: "compose", base_url: "http://localhost:9001", keep_auth: true } } });
    });
  });

  it("says at the top that nothing was sent when the refused operation moved to another service", async () => {
    const server = new Server();
    let after = false;
    const c = explorer();
    const before = c.services ?? (() => Promise.reject(new Error("no services")));
    c.services = (o) => before(o).then((s) => (after ? { ...s, services: s.services.filter((x) => x.key !== "cart") } : s));
    render(<ExplorerSection status={ok()} client={c} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    const row = openOp(part("cart"), "GET /health");
    fireEvent.click(within(row).getByTestId("try-it-slot"));
    const send = await within(row).findByTestId("tryit-send");
    after = true;
    server.refuse = true;
    fireEvent.click(send);
    const notice = await screen.findByTestId("destination-notice");
    expect(notice.textContent).toBe("GET /health wasn't sent because its service or address has changed. Open it again and check the address.Dismiss");
    expect(screen.getAllByTestId("service-part").map((p) => p.dataset.service)).toEqual(["user", "folder:legacy"]);
    expect(server.calls.map((x) => x.name)).toEqual(["prepare"]);
    fireEvent.click(within(notice).getByRole("button", { name: "Dismiss" }));
    expect(screen.queryByTestId("destination-notice")).toBeNull();
  });

  it("reads every document in one answer where the server gives one", async () => {
    const one = explorer();
    let asked = 0;
    one.forService = () => {
      throw new Error("one request per service");
    };
    one.documents = (only) => {
      asked++;
      expect(only).toBeNull();
      return Promise.resolve(new Map(["cart", "user", "folder:legacy"].map((k) => [k, docOf(k)])));
    };
    render(<ExplorerSection status={ok()} client={one} tryItClient={new Server().client()} />);
    expect(await screen.findAllByTestId("service-part")).toHaveLength(3);
    expect(asked).toBe(1);
  });

  it("says that a service is gone, and shows all of them again", async () => {
    window.history.replaceState(null, "", "#/explorer?service=gone");
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />);
    const notice = await screen.findByTestId("service-gone");
    expect(notice.textContent).toBe("There is no service gone any more.Show all services");
    fireEvent.click(within(notice).getByRole("button"));
    expect(await screen.findAllByTestId("service-part")).toHaveLength(3);
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("combobox", { name: /^Service/ }));
    });
  });

  it("lists every address in the production warning", async () => {
    const server = new Server();
    server.production = true;
    server.selected = false;
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    fireEvent.click(await screen.findByTestId("environment-trigger"));
    expect((await screen.findByTestId("suggestions-per-service")).textContent).toContain("one service's own files");
    fireEvent.click(await screen.findByTestId("environment-option"));
    const list = (await screen.findByTestId("production-services")).textContent;
    expect(list).toContain("cart http://localhost:8001");
    expect(list).toContain("user http://localhost:8002");
    expect(server.calls.some((c) => c.name === "suggestions")).toBe(false);
    // The acknowledgement names the addresses the warning shows; when the
    // server has others by now it is refused, and nothing is selected.
    server.refuseSelect = true;
    fireEvent.click(screen.getByTestId("production-confirm"));
    expect(await screen.findByText("Not sent: the address or login for this request has changed. Check them, then press Send again.")).toBeTruthy();
    expect(server.calls.at(-1)).toMatchObject({ name: "select", body: { acknowledge_production: true, listed: [{ id: "compose:cart@cart", base_url: "http://localhost:8001" }, { id: "compose:user@user", base_url: "http://localhost:8002" }] } });
    expect(server.selected).toBe(false);
  });

  it("trusts a certificate for the address of the service", async () => {
    const server = new Server();
    server.untrusted = true;
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    const row = openOp(part("cart"), "GET /health");
    fireEvent.click(within(row).getByTestId("try-it-slot"));
    fireEvent.click(await within(row).findByTestId("tryit-send"));
    fireEvent.click(await screen.findByTestId("certificate-trust"));
    fireEvent.click(await screen.findByTestId("settings-preview"));
    await waitFor(() => {
      expect(server.calls.at(-1)).toMatchObject({ name: "edit", body: { options: { name: "compose", tls: { pins: [{ origin: "https://localhost:8001", sha256: "ab" }] } } } });
    });
  });

  it("says that the code behind a service changed when it kept its name", async () => {
    const server = new Server();
    delete server.addresses.cart;
    server.old = { service: "", id: "compose:cart@cart!cart/sub", label: "cart", baseUrl: "http://localhost:8001", listed: false, auth: null, mayBeFor: ["cart"] };
    render(<ExplorerSection status={ok()} client={explorer()} tryItClient={server.client()} />);
    await screen.findAllByTestId("service-part");
    fireEvent.click(await within(part("cart")).findByRole("button", { name: "Confirm the address of cart" }));
    expect((await screen.findByTestId("add-environment")).textContent).toContain("The code behind cart has changed since you gave this address. Use it only if cart still runs there. Graphvein sends requests only to this address, and only after you save it.");
  });

  it("shows Member, then Service, in project mode", async () => {
    render(<ProjectProvider initial={project()}>{() => <ExplorerSection status={ok()} client={explorer()} tryItClient={new Server().client()} />}</ProjectProvider>);
    await screen.findAllByTestId("service-part");
    const member = screen.getByTestId("member-select");
    expect(member.compareDocumentPosition(screen.getByTestId("service-filter-box")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await waitFor(() => {
      expect(member.textContent).toContain("9 operations");
    });
  });

  it("adds the counts of the shown documents", () => {
    expect(sumCounts([docOf("cart"), docOf("folder:legacy")])).toMatchObject({ operations: 5, conflicts: 1 });
    expect(sumCounts([])).toBeNull();
  });
});
