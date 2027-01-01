import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { bannerText, ServerBanner } from "@/shell/ServerBanner";

// Only a request that could not connect says that the server may be down.
describe("ServerBanner", () => {
  const origin = "http://127.0.0.1:7420";

  it("says the server may not be running only when the request could not connect", () => {
    expect(bannerText(new ApiError("network", "Failed to fetch"), origin)).toBe(
      `Cannot reach the Graphvein server at ${origin}. Is graphvein serve still running?`,
    );
  });

  it("is an alert with Retry", () => {
    const onRetry = vi.fn();
    render(<ServerBanner error={new ApiError("network", "Failed to fetch")} checking={false} onRetry={onRetry} />);
    expect(screen.getByRole("alert").textContent).toContain("Is graphvein serve still running?");
    screen.getByRole("button", { name: "Retry" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
