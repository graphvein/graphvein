import { expect, it } from "vitest";
import { GET } from "./route";

it("answers", async () => {
  expect((await GET()).status).toBe(200);
});
