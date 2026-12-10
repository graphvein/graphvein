import { Command } from "commander";

export function runA(): void {
  console.log("ran runA");
}

export function addA(program: Command): void {
  program.command("a").action(runA);
}
