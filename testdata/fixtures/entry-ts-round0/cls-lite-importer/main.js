import { parseArguments } from "./config.js";
import { report } from "./report.js";
export async function main() {
  const argv = await parseArguments(process.argv);
  report(argv);
}
