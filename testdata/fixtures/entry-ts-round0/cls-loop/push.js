#!/usr/bin/env node
import { serveStdio } from "@modelcontextprotocol/server/stdio";
import "./extra.js";
import { createServer } from "./server.js";
serveStdio(() => createServer({ client: 1 }));
