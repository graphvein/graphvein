#!/usr/bin/env -S npx tsx
import yargs from "yargs";
import { y } from "./inst";
y.command("x", "x", {}, () => console.log("ran x-body"));
import "./late";
y.parse();
