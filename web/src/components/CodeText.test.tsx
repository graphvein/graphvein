import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { CodeText } from "@/components/CodeText";
import { codeParts, plainText } from "@/lib/words";

const TEXT = "the environment variable `USER_HOST` is unset where `payment` runs";

describe("CodeText", () => {
  it("shows quoted names as code and never as HTML", () => {
    const { container } = render(<CodeText text={`${TEXT}: \`<b>x</b>\``} />);
    expect([...container.querySelectorAll("code")].map((c) => c.textContent)).toEqual(["USER_HOST", "payment", "<b>x</b>"]);
    expect(container.querySelector("b")).toBeNull();
    expect(container.textContent).toBe("the environment variable USER_HOST is unset where payment runs: <b>x</b>");
  });

  it("leaves a text with an odd number of backticks as it is", () => {
    expect(codeParts("a ` alone")).toEqual([{ text: "a ` alone", code: false }]);
    expect(plainText("a ` alone")).toBe("a ` alone");
  });

  it("gives tooltips the text without markup", () => {
    expect(plainText(TEXT)).toBe("the environment variable USER_HOST is unset where payment runs");
  });
});
