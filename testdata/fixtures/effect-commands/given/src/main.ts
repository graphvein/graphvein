import { runProgram } from "./run";

// What this gives is not followed.
const loaded = async () => (await import("./root")).rootFor(process.argv.length > 2);
export const main = async () => runProgram(await loaded());
