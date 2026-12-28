import { load } from "@/api";
import { format } from "@/format";
import { local } from "./local";

export function start(): string {
  return format(load(local()));
}
