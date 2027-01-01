import { execFile } from "node:child_process";

export const speed = () => execFile("scripts/speed-test.sh");
