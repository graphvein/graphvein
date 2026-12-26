import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";

import { PathTail } from "@/components/PathTail";

it("cuts a path from the left, so the line number always shows (layout checked in a browser)", () => {
  render(<PathTail file="agents/v1.js" line={167} />);
  const tail = screen.getByTestId("path-tail");
  expect(tail.textContent).toBe("agents/v1.js:167");
  const [path, line] = [...tail.children];
  expect(path?.getAttribute("dir")).toBe("rtl");
  expect(path?.firstElementChild?.getAttribute("dir")).toBe("ltr");
  expect(line?.className).toBe("flex-none");
});
