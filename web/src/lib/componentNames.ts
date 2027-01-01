// What a component is called, the same on the map and on the Overview.

/** last is the last part of a path. */
export const last = (path: string) => path.split("/").pop() ?? path;
/** Folder names that say nothing without the folder above them. */
const GENERIC = new Set(["android", "ios", "src", "app", "src-tauri", "rust", "rust_builder", "types", "lib", "core", "backend", "frontend", "client", "server", "web", "ui", "api"]);

/** shortNames names every component by its folder: the last part, with the
 * one above it when two components share it. The top folder takes the name of
 * the repository. */
export function shortNames(list: readonly { id: string; directory: string; repository: string | null }[], repository: string, shortRepository: (r: string) => string): Map<string, string> {
  const out = new Map<string, string>();
  const base = (c: (typeof list)[number]) => (c.directory === "." ? shortRepository(c.repository ?? repository) : last(c.directory));
  const seen = new Map<string, number>();
  for (const c of list) {
    const key = `${c.repository ?? ""}\n${base(c)}`;
    seen.set(key, (seen.get(key) ?? 0) + 1);
  }
  for (const c of list) {
    const name = base(c);
    const parts = c.directory.split("/");
    const twice = (seen.get(`${c.repository ?? ""}\n${name}`) ?? 0) > 1;
    out.set(c.id, parts.length > 1 && (twice || (GENERIC.has(name) && !["apps", "packages", "services", "crates", "libs"].includes(parts[parts.length - 2] ?? ""))) ? parts.slice(-2).join("/") : name);
  }
  return out;
}
