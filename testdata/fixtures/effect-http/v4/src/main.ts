#!/usr/bin/env node
// The program: what it loads runs in Node.js.
import { Effect } from "effect";
import { FetchHttpClient } from "effect/http";
import { sendMail, sendModels } from "./requests";
import { sendBilling, sendCharge } from "./settings";

export const program = Effect.all([sendModels, sendMail, sendBilling, sendCharge]).pipe(Effect.provide(FetchHttpClient.layer));
