import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { bannerText, ServerBanner } from "@/shell/ServerBanner";

// A busy server (slow first requests after indexing) is not reported as a
// server that may be down: only a request that could not connect says so.
describe("ServerBanner", () => {
  const origin = "http://127.0.0.1:7420";

  it("says the server may not be running only when the request could not connect", () => {
    expect(bannerText(new ApiError("network", "Failed to fetch"), origin)).toBe(
      `Cannot reach the Graphvein server at ${origin}. Is graphvein serve still running?`,
    );
  });

  it("says Graphvein is still working when the request timed out", () => {
    const text = bannerText(new ApiError("timeout", "the server did not answer within 15 s"), origin);
    expect(text).toBe("Graphvein is still working on this request (the server did not answer within 15 s). Retry to check again.");
    expect(text).not.toMatch(/still running|Cannot reach/);
  });

  it("shows a slow server as a status note and an unreachable one as an alert", () => {
    const onRetry = vi.fn();
    const { unmount } = render(<ServerBanner error={new ApiError("timeout", "the server did not answer within 15 s")} checking={false} onRetry={onRetry} />);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("status").textContent).toContain("Graphvein is still working on this request");
    expect(screen.getByTestId("server-banner").getAttribute("data-slow")).toBe("true");
    screen.getByRole("button", { name: "Retry" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
    unmount();

    render(<ServerBanner error={new ApiError("network", "Failed to fetch")} checking={false} onRetry={onRetry} />);
    expect(screen.getByRole("alert").textContent).toContain("Is graphvein serve still running?");
    expect(screen.getByTestId("server-banner").getAttribute("data-slow")).toBeNull();
  });
});
