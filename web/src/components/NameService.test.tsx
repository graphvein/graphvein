import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useRef, useState } from "react";
import { describe, expect, it } from "vitest";

import { parseNameOptions, parseNamePreview, type NamePreview, type ServiceNamesClient } from "@/api/serviceNames";
import type { ServiceOwner } from "@/api/services";
import { NamedServicePanel, NamePanel, nameSummary, PendingLinks, ServiceContradiction, ServiceNaming, useNamedFocus, usePendingLinks, type NamingState } from "@/components/NameService";
import { useServicesVersion } from "@/shell/service";

const folder: ServiceOwner = { key: "folder:legacy", label: "legacy/", known: false, folder: "legacy", file: "", line: 0, assumption: null };
const options = (dir: string) =>
  parseNameOptions({
    folder: dir,
    choices: dir === "legacy" ? [{ folder: ".", routes: 15 }, { folder: "legacy/admin", routes: 2 }] : [],
    routes: dir === "legacy" ? 4 : dir === "." ? 15 : 2,
    owner: { key: "folder:legacy", label: "legacy/", known: false, folder: "legacy" },
    current: null,
    presets: [
      { value: "compose:db", label: "Compose service db (image postgres)", file: "compose.yaml", line: 18 },
      { value: "legacy", label: "legacy (from package.json)", file: "legacy/package.json", line: 2 },
    ],
    hint: "Letters and digits.",
    example: "billing",
    editable: true,
    reason: null,
  });
const preview = (over: Record<string, unknown> = {}): NamePreview =>
  parseNamePreview({
    folder: "legacy",
    service: "billing",
    refused: null,
    label: "billing",
    moves: 4,
    from: [{ key: "folder:legacy", label: "legacy/", known: false, routes: 4 }],
    to: [{ key: "billing", label: "billing", known: true, routes: 4 }],
    kept: [],
    notices: [],
    file: "graphvein.yaml",
    base_hash: "absent",
    text: "version: 1\n",
    diff: "+services:",
    ...over,
  });

function client(calls: unknown[], p: NamePreview = preview()): ServiceNamesClient {
  return {
    options: (dir) => {
      calls.push(["options", dir]);
      return Promise.resolve(options(dir));
    },
    preview: (body) => {
      calls.push(["preview", body]);
      return Promise.resolve(p);
    },
    checkAddress: (body) => {
      calls.push(["check", body]);
      const host = body.address.replace(/^.*@/, "").replace(/\/.*$/, "");
      return Promise.resolve({
        address: host,
        refused: host === "cart:8080" ? "cart:8080 already belongs to cart (compose.yaml:2)." : null,
        note: host === body.address ? null : `Only ${host} is kept. The user name, password and path are left out.`,
        calls: [],
      });
    },
    folderOf: (address) => (address === "billing:8080" ? Promise.resolve("legacy") : Promise.reject(new Error("no service in graphvein.yaml has this address"))),
    save: (x) => {
      calls.push(["save", x.text]);
      return Promise.resolve();
    },
  };
}

function Page({ c, removing = false }: { c: ServiceNamesClient; removing?: boolean }) {
  const [open, setOpen] = useState(true);
  return (
    <>
      <output data-testid="version">{useServicesVersion()}</output>
      {open && <NamePanel folder="legacy" removing={removing} client={c} onClose={() => { setOpen(false); }} />}
    </>
  );
}

describe("Name this service (ADR 0116)", () => {
  it("offers names without choosing one, previews and saves on an explicit step", async () => {
    const calls: unknown[] = [];
    render(<Page c={client(calls)} />);
    const presets = await screen.findAllByTestId("name-preset");
    expect(presets.map((p) => p.textContent)).toEqual(["Compose service db (image postgres)compose.yaml:18", "legacy (from package.json)legacy/package.json:2"]);
    for (const r of screen.getAllByRole<HTMLInputElement>("radio")) expect(r.checked).toBe(false);
    expect(screen.getByTestId<HTMLButtonElement>("name-preview").disabled).toBe(true);
    fireEvent.change(screen.getByRole("textbox", { name: "Other name" }), { target: { value: " billing " } });
    fireEvent.click(screen.getByTestId("name-preview"));
    expect((await screen.findByTestId("name-effect")).textContent).toContain("4 routes move to billing.");
    expect(calls.at(-1)).toEqual(["preview", { folder: "legacy", service: "billing" }]);
    // The replaced controls hand the focus on.
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByTestId("name-save"));
    });
    const version = screen.getByTestId("version").textContent;
    fireEvent.click(screen.getByRole("button", { name: "Save to graphvein.yaml" }));
    await waitFor(() => {
      expect(screen.queryByTestId("name-service")).toBeNull();
    });
    expect(calls.at(-1)).toEqual(["save", "version: 1\n"]);
    // Every view of the services reads them again.
    expect(screen.getByTestId("version").textContent).not.toBe(version);
  });

  it("changes the folder in place, with the counts, and only on request", async () => {
    const calls: unknown[] = [];
    render(<Page c={client(calls)} />);
    await screen.findAllByTestId("name-preset");
    const panel = screen.getByTestId("name-service");
    expect(panel.textContent).toContain("Which service runs the code in this folder?Folderlegacy/· 4 routesChange");
    expect(screen.queryByTestId("name-folders")).toBeNull();
    const change = screen.getByRole("button", { name: "Change the folder" });
    expect(change.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(change);
    const folders = screen.getByTestId("name-folders");
    expect(folders.textContent).toContain("Pick a smaller folder if this one holds more than one service.");
    const radios = within(folders).getAllByRole<HTMLInputElement>("radio");
    expect(radios.map((r) => r.closest("label")?.textContent)).toEqual(["the repository root · 15 routes", "legacy/ · 4 routes", "legacy/admin/ · 2 routes"]);
    expect(radios.map((r) => r.checked)).toEqual([false, true, false]);
    const smaller = radios[2] ?? change;
    smaller.focus();
    fireEvent.click(smaller);
    await waitFor(() => {
      expect(screen.getByTestId("name-folder").parentElement?.textContent).toBe("Folderlegacy/admin/· 2 routesChange");
    });
    // The list stays as it was, and so does the focus.
    expect(within(folders).getAllByRole("radio")).toHaveLength(3);
    expect(document.activeElement).toBe(smaller);
    await screen.findAllByTestId("name-preset");
    fireEvent.change(screen.getByRole("textbox", { name: "Other name" }), { target: { value: "admin" } });
    fireEvent.click(screen.getByTestId("name-preview"));
    await waitFor(() => {
      expect(calls).toEqual([["options", "legacy"], ["options", "legacy/admin"], ["preview", { folder: "legacy/admin", service: "admin" }]]);
    });
  });

  it("offers no other folder where there is none", async () => {
    const c = client([]);
    render(<Page c={{ ...c, options: (dir, o) => c.options(dir, o).then((x) => ({ ...x, choices: [] })) }} />);
    await screen.findAllByTestId("name-preset");
    expect(screen.queryByTestId("name-folder-change")).toBeNull();
  });

  it("previews a removal at once and says where the routes go", async () => {
    const calls: unknown[] = [];
    render(<Page removing c={client(calls, preview({ service: "", moves: 1, from: [{ key: "billing", label: "billing", known: true, routes: 1 }], to: [{ key: "folder:legacy", label: "legacy/", known: false, routes: 1 }] }))} />);
    expect((await screen.findByTestId("name-effect")).textContent).toContain("1 route goes back to legacy/ (service not known).");
    expect(calls).toEqual([["preview", { folder: "legacy", action: "remove" }]]);
    expect(screen.getByRole("button", { name: "Remove from graphvein.yaml" })).toBeTruthy();
  });

  it("shows notices and refusals, and offers no save for a refusal", async () => {
    render(<Page c={client([], preview({ refused: 'service "a b" may contain only letters', text: null }))} />);
    fireEvent.click(within((await screen.findAllByTestId("name-preset"))[0] ?? document.body).getByRole("radio"));
    fireEvent.click(screen.getByTestId("name-preview"));
    expect((await screen.findByTestId("name-refused")).textContent).toBe('Not accepted: service "a b" may contain only letters');
    expect(screen.queryByTestId("name-save")).toBeNull();
    expect(nameSummary(preview({ moves: 0 }), false)).toBe("No route changes its service.");
  });

  it("stands quiet beside an unknown folder, and says declared by you with change and remove", () => {
    const opened: (NamingState | null)[] = [];
    const page = render(<ServiceNaming owner={folder} open={null} onOpen={(s) => opened.push(s)} />);
    fireEvent.click(screen.getByRole("button", { name: "Name the service of legacy/" }));
    page.rerender(<ServiceNaming owner={{ ...folder, key: "cart", label: "cart", known: true }} open={null} onOpen={() => undefined} />);
    expect(page.container.textContent).toBe("");
    page.rerender(<ServiceNaming owner={{ ...folder, key: "billing", label: "billing", known: true, declared: [{ folder: "legacy", service: "billing", line: 4 }] }} open={null} onOpen={(s) => opened.push(s)} />);
    expect(screen.getByTestId("declared-by-you").textContent).toBe("declared by youChangeRemove");
    fireEvent.click(screen.getByTestId("name-remove"));
    expect(opened).toEqual([{ folder: "legacy", removing: false }, { folder: "legacy", removing: true }]);
  });

  it("gives the focus back: to the link on Cancel, to the named service on Save", async () => {
    function Owner({ c }: { c: ServiceNamesClient }) {
      const [open, setOpen] = useState<NamingState | null>(null);
      const [owner, setOwner] = useState(folder);
      const heading = useRef<HTMLButtonElement>(null);
      useNamedFocus(owner, heading);
      return (
        <>
          <button ref={heading}>{owner.label}</button>
          <ServiceNaming owner={owner} open={open} onOpen={setOpen} />
          {open !== null && (
            <NamePanel
              folder={open.folder}
              client={c}
              onClose={() => {
                setOpen(null);
              }}
            />
          )}
          <button
            onClick={() => {
              setOwner({ ...folder, key: "billing", label: "billing", known: true, declared: [{ folder: "legacy", service: "billing", line: 4 }] });
            }}
          >
            read again
          </button>
        </>
      );
    }
    render(<Owner c={client([])} />);
    const link = screen.getByTestId("name-link");
    link.focus();
    fireEvent.click(link);
    fireEvent.click(await screen.findByTestId("name-cancel"));
    expect(document.activeElement).toBe(link);
    fireEvent.click(link);
    fireEvent.click(within((await screen.findAllByTestId("name-preset"))[0] ?? document.body).getByRole("radio"));
    fireEvent.click(screen.getByTestId("name-preview"));
    fireEvent.click(await screen.findByTestId("name-save"));
    await waitFor(() => {
      expect(screen.queryByTestId("name-service")).toBeNull();
    });
    fireEvent.click(screen.getByRole("button", { name: "read again" }));
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: "billing" }));
    });
  });

  it("states both names of a contradiction", () => {
    render(<ServiceContradiction owner={{ ...folder, declared: [{ folder: "cart", service: "basket", line: 4 }], conflict: [{ name: "cart", file: "compose.yaml", line: 2 }] }} />);
    expect(screen.getByTestId("service-contradiction").textContent).toBe("You named this folder basket (graphvein.yaml:4); Compose names it cart (compose.yaml:2). Its routes have no service until one of them is changed.");
  });
});

const at = (line: number) => ({ name: `GET /invoices/${String(line)}`, file: "cart/checkout.js", line });
const links = (over: Record<string, unknown> = {}) => ({ service: "billing", added: [], removed: [], unlinked: [], answered: [], addresses: [], confidence: 0.3, ...over });

/** linking is a client whose folder has calls to link: two addresses no
 * service is known for, and one the picked Compose service states. */
function linking(calls: unknown[], over: Record<string, unknown> = {}, p: NamePreview = preview()): ServiceNamesClient {
  return {
    ...client(calls, p),
    options: () =>
      Promise.resolve(
        parseNameOptions({
          folder: "legacy",
          choices: [],
          routes: 4,
          owner: { key: "folder:legacy", label: "legacy/", known: false, folder: "legacy" },
          current: null,
          presets: [
            { value: "compose:mail", label: "Compose service mail", file: "compose.yaml", line: 18, addresses: [{ address: "mail:8025", calls: [at(9)], file: "compose.yaml", line: 18 }] },
            { value: "legacy", label: "legacy (from package.json)", file: "legacy/package.json", line: 2, addresses: [] },
          ],
          addresses: [
            { address: "billing:8080", calls: [at(4), at(8)], file: null, line: null },
            { address: "mail:8025", calls: [at(9)], file: null, line: null },
          ],
          listed: [],
          answered: [{ base: "BILLING_URL", address: "billing:8080", calls: 1 }],
          links: null,
          hint: "",
          example: "billing",
          editable: true,
          reason: null,
          ...over,
        }),
      ),
  };
}

const boxes = () => screen.getAllByTestId("address-preset").map((l) => `${l.textContent} ${String(within(l).getByRole<HTMLInputElement>("checkbox").checked)}`);

describe("Link calls to a named service (ADR 0121)", () => {
  it("says which calls to localhost are left out, and why", async () => {
    const left = [
      { address: "localhost:3000", reason: "container", calls: [at(4), at(8)] },
      { address: "localhost:3000", reason: "own_port", calls: [at(9)] },
    ];
    render(<NamePanel folder="legacy" client={linking([], {}, preview({ links: links({ left_out: left }) }))} onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole("radio", { name: /legacy \(from/ }));
    fireEvent.click(screen.getByTestId("name-preview"));
    await screen.findByTestId("link-effect");
    expect(screen.getAllByTestId("address-left-out").map((e) => e.querySelector("p")?.textContent)).toEqual([
      "2 calls to localhost:3000 stay without a link: their code runs in a container, where localhost is the container itself.",
      "1 call to localhost:3000 stays without a link: its own service listens on port 3000.",
    ]);
  });

  it("stays one line until opened, ticks nothing, and previews what is ticked", async () => {
    const calls: unknown[] = [];
    render(<NamePanel folder="legacy" client={linking(calls, {}, preview({ links: links({ added: [at(4), at(8)], unlinked: [at(12)], answered: [{ base: "BILLING_URL", address: "billing:8080", calls: 1 }] }) }))} onClose={() => undefined} />);
    expect((await screen.findByTestId("link-calls")).textContent).toBe("Link calls to this service· 3 calls go to no known service");
    fireEvent.click(screen.getByRole("radio", { name: /legacy \(from/ }));
    const toggle = screen.getByRole("button", { name: "Link calls to legacy" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(screen.getByTestId("link-calls").textContent).toContain("Tick the addresses that reach legacy.");
    expect(boxes()).toEqual(["billing:80802 callscart/checkout.js:4 and 1 more false", "mail:80251 callcart/checkout.js:9 false"]);
    expect(screen.queryByTestId("address-answered")).toBeNull();
    fireEvent.click(screen.getByRole("checkbox", { name: /billing:8080/ }));
    expect(screen.getByTestId("address-answered").textContent).toBe("1 call to billing:8080 keeps your answer for BILLING_URL in Help Graphvein read more.");
    fireEvent.click(screen.getByTestId("name-preview"));
    const effect = await screen.findByTestId("link-effect");
    expect(calls.at(-1)).toEqual(["preview", { folder: "legacy", service: "legacy", addresses: ["billing:8080"] }]);
    expect(effect.textContent).toContain("2 calls link to billing, as you declared.");
    expect(effect.textContent).toContain("1 call stays without a link: no matching route found in billing.");
    expect(effect.textContent).toContain("Takes effect at the next index run.");
    // The marker, and no rule name or number (the approved preview).
    expect(within(effect).getByTestId("declared-mark").textContent).toContain("declared by you");
    expect(effect.textContent).not.toMatch(/path match|0\.\d/);
  });

  it("ticks a picked service's own address, and only while it is picked", async () => {
    render(<NamePanel folder="legacy" client={linking([])} onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole("radio", { name: /Compose service mail/ }));
    expect(boxes()).toEqual(["mail:80251 calladdress from compose.yaml:18 true", "billing:80802 callscart/checkout.js:4 and 1 more false"]);
    fireEvent.click(screen.getByRole("radio", { name: /legacy \(from/ }));
    expect(boxes()).toEqual(["billing:80802 callscart/checkout.js:4 and 1 more false", "mail:80251 callcart/checkout.js:9 false"]);
  });

  it("reads typed text on Add and on Preview, and keeps a refused one in the field", async () => {
    const calls: unknown[] = [];
    render(<NamePanel folder="legacy" client={linking(calls)} onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole("radio", { name: /legacy \(from/ }));
    fireEvent.click(screen.getByTestId("link-toggle"));
    const field = screen.getByRole<HTMLInputElement>("textbox", { name: "Other" });
    fireEvent.change(field, { target: { value: "http://shop:pw@users:8080/api" } });
    fireEvent.click(screen.getByTestId("address-add"));
    expect((await screen.findByTestId("address-message")).textContent).toBe("Only users:8080 is kept. The user name, password and path are left out.");
    expect(field.value).toBe("");
    expect(boxes().at(-1)).toBe("users:8080no calls true");
    expect(document.body.innerHTML).not.toContain("shop:pw");

    fireEvent.change(field, { target: { value: "cart:8080" } });
    fireEvent.click(screen.getByTestId("name-preview"));
    const message = await screen.findByRole("alert");
    expect(message.textContent).toBe("cart:8080 already belongs to cart (compose.yaml:2).");
    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(field.getAttribute("aria-describedby")).toBe(message.id);
    expect(calls.some((c) => (c as unknown[])[0] === "preview")).toBe(false);

    fireEvent.change(field, { target: { value: "http://shop:pw@other:9000/api" } });
    fireEvent.click(screen.getByTestId("name-preview"));
    await screen.findByTestId("name-effect");
    expect(screen.getByTestId("preview-note").textContent).toBe("Only other:9000 is kept. The user name, password and path are left out.");
    expect(calls.at(-1)).toEqual(["preview", { folder: "legacy", service: "legacy", addresses: ["users:8080", "other:9000"] }]);
  });

  it("opens a named service with its answer, and removes it from there", async () => {
    const calls: unknown[] = [];
    const named = { current: { folder: "legacy", service: "billing", line: 4 }, listed: ["billing:8080"] };
    render(<NamePanel folder="legacy" client={linking(calls, named, preview({ service: "", moves: 0, to: [], links: links({ removed: [at(4)] }) }))} onClose={() => undefined} />);
    expect((await screen.findByRole<HTMLInputElement>("textbox", { name: "Other name" })).value).toBe("billing");
    expect(boxes()[0]).toContain("billing:8080");
    expect(boxes()[0]).toContain("true");
    // Unticking the last address says so: an empty list, not "keep".
    fireEvent.click(screen.getByRole("checkbox", { name: /billing:8080/ }));
    fireEvent.click(screen.getByTestId("name-preview"));
    await screen.findByTestId("name-effect");
    expect(calls.at(-1)).toEqual(["preview", { folder: "legacy", service: "billing", addresses: [] }]);
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    fireEvent.click(await screen.findByTestId("name-remove-here"));
    expect((await screen.findByTestId("link-effect")).textContent).toContain("1 link is removed.");
    expect(calls.at(-1)).toEqual(["preview", { folder: "legacy", action: "remove" }]);
    expect(screen.getByTestId("name-save").textContent).toBe("Remove from graphvein.yaml");
  });

  it("opens the panel an address belongs to from the hash, and says when none does", async () => {
    window.location.hash = "#/explorer?named=billing%3A8080&q=x";
    const { unmount } = render(<NamedServicePanel client={linking([])} />);
    await screen.findByTestId("name-preset", undefined).catch(() => screen.findAllByTestId("name-preset"));
    fireEvent.click(screen.getByTestId("name-cancel"));
    expect(window.location.hash).toBe("#/explorer?q=x");
    unmount();
    window.location.hash = "#/explorer?named=gone%3A80";
    render(<NamedServicePanel client={linking([])} />);
    expect((await screen.findByRole("alert")).textContent).toContain("The service of gone:80 can't be shown: no service in graphvein.yaml has this address");
    window.location.hash = "";
  });

  it("says which links the next index run changes", async () => {
    const owner: ServiceOwner = { key: "billing", label: "billing", known: true, folder: "legacy", file: "graphvein.yaml", line: 4, assumption: null, declared: [{ folder: "legacy", service: "billing", line: 4, addresses: ["billing:8080"] }] };
    const waiting = linking([], { links: links({ added: [at(4), at(8)], removed: [at(9)] }) });
    function Row({ c, o }: { c: ServiceNamesClient; o: ServiceOwner }) {
      const pending = usePendingLinks(o, c);
      return pending === null ? <p>none</p> : <PendingLinks links={pending} />;
    }
    const { rerender } = render(<Row c={waiting} o={owner} />);
    expect((await screen.findByTestId("links-pending")).textContent).toBe("2 calls link to billing and 1 call loses its link at the next index run.");
    rerender(<Row c={linking([])} o={owner} />);
    expect(await screen.findByText("none")).toBeTruthy();
    render(<ServiceNaming owner={owner} open={null} onOpen={() => undefined} />);
    expect(screen.getByTestId("declared-by-you").textContent).toBe("declared by you· billing:8080ChangeRemove");
  });
});
