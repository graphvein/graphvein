import { login } from "./testkit/login";

it("answers", async () => {
  await login();
  await fetch("http://localhost:3030/health");
});
