import { readFile } from "node:fs/promises";

// The file decides.
export async function settings(): Promise<{ allowed: boolean }> {
  return JSON.parse(await readFile("settings.json", "utf8"));
}

export async function userOf(token: string | null) {
  const users = JSON.parse(await readFile("users.json", "utf8"));
  return users[token ?? "nobody"];
}
