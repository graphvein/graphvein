import { load } from "@/api";

export function page(): string {
  return load("page");
}
