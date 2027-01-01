import { createServer } from "node:http";
import { afterAll } from "@playwright/test";

const server = createServer((req, res) => res.end());
server.listen(4010);
afterAll(() => server.close());
