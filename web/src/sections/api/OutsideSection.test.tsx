// The line "Calls 2 outside systems" on the page of a route: nothing when none
// was seen, the systems without encryption named at rest, each call once open.

import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import type { IdeStatus, RouteOutside } from "@/api/endpoints";
import { OutsideSection } from "@/sections/api/OutsideSection";

const ide: IdeStatus = { available: false, error: null, label: null, editor: null, source: null };
const call = (host: string, encryption: string, why: string | null = null): RouteOutside => ({ host, encryption, why, file: "src/a.ts", line: 4, method: "GET", path: "/x", id: null, ide: null });

beforeEach(() => {
  window.localStorage.clear();
});

describe("outside systems of a route", () => {
  it("is absent without a call", () => {
    const { container } = render(<OutsideSection list={[]} ide={ide} />);
    expect(container.textContent).toBe("");
  });

  it("names the systems on its closed line and lists the calls once open", () => {
    render(<OutsideSection list={[call("a.shop.com", "not_encrypted"), call("b.shop.com", "encrypted", "The address is a value."), call("b.shop.com", "encrypted")]} ide={ide} />);
    const line = screen.getByTestId("outside-line");
    expect(line.textContent).toBe("Calls 2 outside systemsa.shop.com, not encrypted · b.shop.com");
    expect(line.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(line);
    expect(screen.getAllByTestId("outside-call").map((c) => c.textContent)).toEqual(["GET a.shop.com/xNot encryptedsrc/a.ts:4!", "GET b.shop.com/xEncryptedsrc/a.ts:4!", "GET b.shop.com/xEncryptedsrc/a.ts:4!"]);
    expect(screen.getAllByRole("img", { name: "The address is a value." })).toHaveLength(1);
  });
});
