import { Command } from "commander";
import { state } from "./mark";

function runA(): void {
  console.log("ran runA");
}

function runB(): void {
  console.log("ran runB");
}

const mode = state.mode;

export function addCommands(program: Command): void {
  if (mode === "early") {
    program.command("a").action(runA);
  } else {
    program.command("b").action(runB);
  }
}
