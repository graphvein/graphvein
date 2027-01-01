import { env } from "./env.mjs";

test("another region", () => {
  (env as any).NEXT_PUBLIC_API_URL = "https://eu.example.com";
});
